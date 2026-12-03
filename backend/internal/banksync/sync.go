package banksync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/ingest"
	"personalfinance/backend/internal/money"
	"personalfinance/backend/internal/plaid"
)

const (
	// maxSyncAttempts bounds restarts after TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION.
	maxSyncAttempts = 3
	// maxSyncPages guards against a misbehaving has_more loop (500 per page).
	maxSyncPages = 1000
)

// ErrSyncRetriesExhausted means Plaid kept changing data mid-sync.
var ErrSyncRetriesExhausted = errors.New("bank data changed during sync too many times; try again later")

// SyncResult counts the changes from one sync. Skipped counts transactions
// for accounts that are not imported (e.g. non-USD).
type SyncResult struct {
	Added    int
	Modified int
	Removed  int
	Skipped  int
	// Posted counts newly posted transactions (see ingest.Result.Posted).
	Posted int
}

// SyncItem pulls all transaction changes for one Item since its saved cursor
// and applies them, plus fresh balances, in a single database transaction.
// The cursor only advances when everything is stored. It never calls
// /transactions/refresh (billed separately).
func (s *Service) SyncItem(ctx context.Context, id int64) (SyncResult, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	row, err := s.q.GetPlaidItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncResult{}, ErrItemNotFound
	}
	if err != nil {
		return SyncResult{}, fmt.Errorf("load item: %w", err)
	}
	token, err := s.accessToken(row)
	if err != nil {
		return SyncResult{}, err
	}

	pages, err := s.fetchChanges(ctx, token, row.TransactionsCursor.String)
	if err != nil {
		s.recordSyncError(ctx, id, err)
		return SyncResult{}, err
	}

	res, err := s.applyPages(ctx, row, pages)
	if err != nil {
		s.recordSyncError(ctx, id, err)
		return SyncResult{}, err
	}
	return res, nil
}

// fetchChanges reads every page. If Plaid reports that data changed during
// pagination, the whole read restarts from the original cursor.
func (s *Service) fetchChanges(ctx context.Context, token, start string) ([]plaid.SyncPage, error) {
	for attempt := 0; attempt < maxSyncAttempts; attempt++ {
		pages, err := s.fetchOnce(ctx, token, start)
		if plaid.ErrorCode(err) == plaid.CodeSyncMutationDuringPagination {
			continue
		}
		return pages, err
	}
	return nil, ErrSyncRetriesExhausted
}

func (s *Service) fetchOnce(ctx context.Context, token, cursor string) ([]plaid.SyncPage, error) {
	var pages []plaid.SyncPage
	for i := 0; i < maxSyncPages; i++ {
		page, err := s.plaid.TransactionsSync(ctx, token, cursor)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
		if page.NextCursor != "" {
			cursor = page.NextCursor
		}
		if !page.HasMore {
			return pages, nil
		}
	}
	return nil, errors.New("plaid /transactions/sync: too many pages")
}

func (s *Service) applyPages(ctx context.Context, row db.PlaidItem, pages []plaid.SyncPage) (SyncResult, error) {
	var res SyncResult
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	now := database.FormatTimestamp(s.now())

	// Balances (and any new accounts) first, so transactions can be mapped.
	// Every page carries the Item's accounts; the last one is the freshest.
	if last := pages[len(pages)-1]; len(last.Accounts) > 0 {
		if err := s.upsertAccounts(ctx, q, row.ID, strPtr(row.InstitutionName), last.Accounts); err != nil {
			return res, err
		}
	}

	accountIDs := map[string]int64{}
	lookup := func(plaidAccountID string) (int64, bool, error) {
		if id, ok := accountIDs[plaidAccountID]; ok {
			return id, id != 0, nil
		}
		acc, err := q.GetAccountByPlaidAccountID(ctx, nullStr(plaidAccountID))
		switch {
		case errors.Is(err, sql.ErrNoRows):
			accountIDs[plaidAccountID] = 0
			return 0, false, nil
		case err != nil:
			return 0, false, fmt.Errorf("load linked account: %w", err)
		}
		// Only accounts currently linked to this Item receive its transactions.
		if !acc.PlaidItemID.Valid || acc.PlaidItemID.Int64 != row.ID {
			accountIDs[plaidAccountID] = 0
			return 0, false, nil
		}
		accountIDs[plaidAccountID] = acc.ID
		return acc.ID, true, nil
	}

	cursor := row.TransactionsCursor.String
	// Apply page by page, in order, so a later page's change wins.
	for _, page := range pages {
		var upserts []ingest.Txn
		for _, list := range [][]plaid.Transaction{page.Added, page.Modified} {
			for _, pt := range list {
				accountID, ok, err := lookup(pt.AccountID)
				if err != nil {
					return res, err
				}
				if !ok || (pt.ISOCurrencyCode != nil && *pt.ISOCurrencyCode != "USD") {
					res.Skipped++
					continue
				}
				t, err := toIngestTxn(pt, accountID)
				if err != nil {
					return res, err
				}
				upserts = append(upserts, t)
			}
		}
		removed := make([]string, 0, len(page.Removed))
		for _, r := range page.Removed {
			removed = append(removed, r.TransactionID)
		}
		r, err := ingest.Apply(ctx, q, ingest.SourcePlaid, now, upserts, removed)
		if err != nil {
			return res, err
		}
		res.Added += r.Added
		res.Modified += r.Modified
		res.Removed += r.Removed
		res.Posted += r.Posted
		if page.NextCursor != "" {
			cursor = page.NextCursor
		}
	}

	if err := q.SetPlaidItemSynced(ctx, db.SetPlaidItemSyncedParams{
		TransactionsCursor: sql.NullString{String: cursor, Valid: cursor != ""},
		Now:                nullStr(now),
		ID:                 row.ID,
	}); err != nil {
		return res, fmt.Errorf("save cursor: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("commit: %w", err)
	}
	return res, nil
}

// toIngestTxn converts a Plaid transaction to our conventions: amounts become
// signed cents with negative = money out (Plaid uses positive = money out).
func toIngestTxn(pt plaid.Transaction, accountID int64) (ingest.Txn, error) {
	if pt.TransactionID == "" {
		return ingest.Txn{}, errors.New("plaid transaction without id")
	}
	c, err := money.ParseCents(pt.Amount.String())
	if err != nil {
		return ingest.Txn{}, fmt.Errorf("transaction amount: %w", err)
	}
	if _, err := time.Parse(database.DateLayout, pt.Date); err != nil {
		return ingest.Txn{}, errors.New("transaction date is not YYYY-MM-DD")
	}
	auth := pt.AuthorizedDate
	if auth != nil {
		if _, err := time.Parse(database.DateLayout, *auth); err != nil {
			auth = nil
		}
	}
	t := ingest.Txn{
		AccountID:         accountID,
		ExternalID:        pt.TransactionID,
		Date:              pt.Date,
		AuthorizedDate:    auth,
		AmountCents:       -c,
		Description:       truncate(pt.Name, 500),
		MerchantName:      pt.MerchantName,
		MerchantLogoURL:   pt.LogoURL,
		Pending:           pt.Pending,
		PendingExternalID: pt.PendingTransactionID,
	}
	if pfc := pt.PersonalFinanceCategory; pfc != nil {
		t.PlaidCategoryPrimary = nonEmpty(pfc.Primary)
		t.PlaidCategoryDetailed = nonEmpty(pfc.Detailed)
	}
	return t, nil
}

// recordSyncError marks the Item so the client can show its state. Errors from
// a cancelled context (shutdown) are not recorded.
func (s *Service) recordSyncError(ctx context.Context, id int64, err error) {
	if ctx.Err() != nil {
		return
	}
	code := plaid.ErrorCode(err)
	status := "error"
	switch code {
	case plaid.CodeItemLoginRequired:
		status = "login_required"
	case plaid.CodeProductNotReady:
		return // initial pull still running at Plaid; not a failure
	}
	if dbErr := s.q.SetPlaidItemError(context.WithoutCancel(ctx), db.SetPlaidItemErrorParams{
		Status:        status,
		LastErrorCode: sql.NullString{String: code, Valid: code != ""},
		Now:           database.FormatTimestamp(s.now()),
		ID:            id,
	}); dbErr != nil {
		s.logger.ErrorContext(ctx, "failed to record sync error", "item_id", id, "err", dbErr)
	}
}

// SyncDue syncs every Item not synced within interval, skipping Items that
// need the user to log in again.
func (s *Service) SyncDue(ctx context.Context, interval time.Duration) {
	ids, err := s.q.ListPlaidItemsDueForSync(ctx, nullStr(database.FormatTimestamp(s.now().Add(-interval))))
	if err != nil {
		s.logger.ErrorContext(ctx, "list items due for sync", "err", err)
		return
	}
	banks, posted := 0, 0
	defer func() { s.recordSyncRun(ctx, false, banks, posted) }()
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		res, err := s.SyncItem(ctx, id)
		if err != nil {
			// Plaid errors carry only type, code, and request id.
			s.logger.WarnContext(ctx, "plaid sync failed", "item_id", id, "err", err)
			continue
		}
		banks++
		posted += res.Posted
		s.logger.InfoContext(ctx, "plaid sync complete", "item_id", id,
			"added", res.Added, "modified", res.Modified, "removed", res.Removed, "skipped", res.Skipped)
	}
}

// SyncNow syncs one Item because the owner asked (Sync now) and records the
// run, so the phone can notify about it like a scheduled one.
func (s *Service) SyncNow(ctx context.Context, id int64) (SyncResult, error) {
	res, err := s.SyncItem(ctx, id)
	if err != nil {
		return res, err
	}
	s.recordSyncRun(ctx, true, 1, res.Posted)
	return res, nil
}

// recordSyncRun stores a finished run that synced at least one bank. The
// first sync right after linking is not recorded (it pulls up to two years of
// history). A failure here never fails the sync.
func (s *Service) recordSyncRun(ctx context.Context, manual bool, banks, posted int) {
	if banks == 0 {
		return
	}
	m := int64(0)
	if manual {
		m = 1
	}
	if err := s.q.InsertSyncRun(context.WithoutCancel(ctx), db.InsertSyncRunParams{
		SyncedAt:    database.FormatTimestamp(s.now()),
		Manual:      m,
		BankCount:   int64(banks),
		PostedCount: int64(posted),
	}); err != nil {
		s.logger.ErrorContext(ctx, "failed to record sync run", "err", err)
	}
}

// SyncRun is one finished sync, for notifications.
type SyncRun struct {
	ID          int64
	SyncedAt    time.Time
	Manual      bool
	BankCount   int
	PostedCount int
}

// SyncRunsSince lists runs at or after since, oldest first.
func (s *Service) SyncRunsSince(ctx context.Context, since time.Time) ([]SyncRun, error) {
	rows, err := s.q.ListSyncRunsSince(ctx, database.FormatTimestamp(since))
	if err != nil {
		return nil, fmt.Errorf("list sync runs: %w", err)
	}
	out := make([]SyncRun, 0, len(rows))
	for _, r := range rows {
		at, err := database.ParseTimestamp(r.SyncedAt)
		if err != nil {
			return nil, fmt.Errorf("sync run time: %w", err)
		}
		out = append(out, SyncRun{ID: r.ID, SyncedAt: at, Manual: r.Manual == 1, BankCount: int(r.BankCount), PostedCount: int(r.PostedCount)})
	}
	return out, nil
}

// RunScheduler syncs due Items at startup and then periodically until ctx is
// cancelled. It checks at least hourly so a missed run catches up quickly.
func (s *Service) RunScheduler(ctx context.Context, interval time.Duration) {
	check := time.Hour
	if interval < check {
		check = interval
	}
	s.SyncDue(ctx, interval)
	t := time.NewTicker(check)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.SyncDue(ctx, interval)
		}
	}
}
