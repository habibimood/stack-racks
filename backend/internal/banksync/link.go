package banksync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/plaid"
)

// LinkURLLifetime is how long a Hosted Link URL can be opened.
const LinkURLLifetime = 30 * time.Minute

// sessionResultRetention is how long Plaid keeps a finished session's result.
const sessionResultRetention = 6 * time.Hour

// Link session modes and statuses.
const (
	LinkModeAdd    = "add"
	LinkModeUpdate = "update"

	LinkPending   = "pending"
	LinkCompleted = "completed"
	LinkFailed    = "failed"
	LinkExpired   = "expired"
)

var ErrLinkSessionNotFound = errors.New("link session not found")

// LinkSession is the API view of a Hosted Link session. The link token
// itself is never returned; the URL is what the user opens.
type LinkSession struct {
	ID        int64
	Mode      string
	Status    string
	URL       string
	ExpiresAt time.Time
	ErrorCode *string
	Item      *Item // set once completed (and for update mode)
}

// StartLink creates a Hosted Link session for linking a new institution.
func (s *Service) StartLink(ctx context.Context) (LinkSession, error) {
	return s.startLink(ctx, LinkModeAdd, nil)
}

// StartRelink creates an update-mode session so the user can log in again to
// an existing Item (ITEM_LOGIN_REQUIRED, expired consent). The Item and its
// access token stay the same, so this adds no new billing.
func (s *Service) StartRelink(ctx context.Context, itemID int64) (LinkSession, error) {
	return s.startLink(ctx, LinkModeUpdate, &itemID)
}

func (s *Service) startLink(ctx context.Context, mode string, itemID *int64) (LinkSession, error) {
	req := plaid.LinkTokenRequest{DaysRequested: DaysRequested, URLLifetime: LinkURLLifetime}
	var itemRef sql.NullInt64
	if itemID != nil {
		row, err := s.q.GetPlaidItem(ctx, *itemID)
		if errors.Is(err, sql.ErrNoRows) {
			return LinkSession{}, ErrItemNotFound
		}
		if err != nil {
			return LinkSession{}, fmt.Errorf("load item: %w", err)
		}
		if req.AccessToken, err = s.accessToken(row); err != nil {
			return LinkSession{}, err
		}
		itemRef = sql.NullInt64{Int64: row.ID, Valid: true}
	}

	lt, err := s.plaid.LinkTokenCreate(ctx, req)
	if err != nil {
		return LinkSession{}, err
	}
	now := s.now()
	expires := now.Add(LinkURLLifetime)
	if lt.Expiration != nil && lt.Expiration.Before(expires) {
		expires = *lt.Expiration
	}
	row, err := s.q.CreateLinkSession(ctx, db.CreateLinkSessionParams{
		LinkToken:     lt.LinkToken,
		HostedLinkUrl: lt.HostedLinkURL,
		Mode:          mode,
		PlaidItemID:   itemRef,
		ExpiresAt:     database.FormatTimestamp(expires),
		Now:           database.FormatTimestamp(now),
	})
	if err != nil {
		return LinkSession{}, fmt.Errorf("store link session: %w", err)
	}
	return s.linkSessionView(ctx, row)
}

// CompleteLink asks Plaid for the result of a Hosted Link session and, if the
// user finished, stores the new Item (add) or clears the login error (update).
// It is safe to call repeatedly: it returns status "pending" until the user
// finishes, and the final result afterwards.
func (s *Service) CompleteLink(ctx context.Context, sessionID int64) (LinkSession, error) {
	s.linkMu.Lock()
	defer s.linkMu.Unlock()

	row, err := s.q.GetLinkSession(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return LinkSession{}, ErrLinkSessionNotFound
	}
	if err != nil {
		return LinkSession{}, fmt.Errorf("load link session: %w", err)
	}
	if row.Status != LinkPending {
		return s.linkSessionView(ctx, row)
	}

	sessions, err := s.plaid.LinkTokenGet(ctx, row.LinkToken)
	if err != nil {
		return LinkSession{}, err
	}

	var adds []plaid.ItemAddResult
	var finishedOK, started bool
	exitCode := ""
	for _, ls := range sessions {
		started = true
		adds = append(adds, ls.ItemAdds()...)
		if ls.FinishedAt != nil {
			if code := ls.ExitCode(); code != "" {
				exitCode = code
			} else {
				finishedOK = true
			}
		}
	}

	switch row.Mode {
	case LinkModeAdd:
		if len(adds) > 0 {
			return s.finishAdd(ctx, row, adds)
		}
	case LinkModeUpdate:
		if finishedOK || len(adds) > 0 {
			return s.finishUpdate(ctx, row)
		}
	}
	if exitCode != "" {
		return s.finishSession(ctx, row, LinkFailed, exitCode, nil)
	}

	expires, err := database.ParseTimestamp(row.ExpiresAt)
	if err != nil {
		return LinkSession{}, err
	}
	now := s.now()
	if (!started && now.After(expires)) || now.After(expires.Add(sessionResultRetention)) {
		return s.finishSession(ctx, row, LinkExpired, "", nil)
	}
	return s.linkSessionView(ctx, row)
}

func (s *Service) finishAdd(ctx context.Context, row db.PlaidLinkSession, adds []plaid.ItemAddResult) (LinkSession, error) {
	if len(adds) > 1 {
		// Multi-Item Link is not enabled, so this should not happen. Only the
		// first is stored; log the fact (no identifiers).
		s.logger.WarnContext(ctx, "link session returned more than one item; using the first", "count", len(adds))
	}
	add := adds[0]
	institutionID := ""
	if add.Institution != nil {
		institutionID = add.Institution.InstitutionID
	}
	item, err := s.completeLink(ctx, add.PublicToken, institutionID)
	if err != nil {
		code := plaid.ErrorCode(err)
		switch {
		case errors.Is(err, ErrAlreadyLinked):
			code = "ALREADY_LINKED"
		case code == "":
			code = "INTERNAL_ERROR"
		}
		if _, ferr := s.finishSession(context.WithoutCancel(ctx), row, LinkFailed, code, nil); ferr != nil {
			s.logger.ErrorContext(ctx, "failed to record link failure", "err", ferr)
		}
		return LinkSession{}, err
	}
	s.firstSync(ctx, item.ID)
	return s.finishSession(ctx, row, LinkCompleted, "", &item.ID)
}

func (s *Service) finishUpdate(ctx context.Context, row db.PlaidLinkSession) (LinkSession, error) {
	if !row.PlaidItemID.Valid {
		return s.finishSession(ctx, row, LinkFailed, "ITEM_NOT_FOUND", nil)
	}
	item, err := s.q.GetPlaidItem(ctx, row.PlaidItemID.Int64)
	if errors.Is(err, sql.ErrNoRows) {
		return s.finishSession(ctx, row, LinkFailed, "ITEM_NOT_FOUND", nil)
	}
	if err != nil {
		return LinkSession{}, fmt.Errorf("load item: %w", err)
	}
	token, err := s.accessToken(item)
	if err != nil {
		return LinkSession{}, err
	}
	// Plaid documents no server-side success signal for update mode, so
	// confirm with a free call that the Item works again.
	if _, _, err := s.plaid.GetAccounts(ctx, token); err != nil {
		if plaid.ErrorCode(err) == plaid.CodeItemLoginRequired {
			return s.finishSession(ctx, row, LinkFailed, plaid.CodeItemLoginRequired, nil)
		}
		return LinkSession{}, err
	}
	if err := s.q.SetPlaidItemError(ctx, db.SetPlaidItemErrorParams{
		Status: "ok",
		Now:    database.FormatTimestamp(s.now()),
		ID:     item.ID,
	}); err != nil {
		return LinkSession{}, fmt.Errorf("clear item error: %w", err)
	}
	s.firstSync(ctx, item.ID)
	return s.finishSession(ctx, row, LinkCompleted, "", nil)
}

// firstSync pulls transactions right after linking. Failures are not fatal:
// Plaid may still be fetching history (PRODUCT_NOT_READY), and the scheduler
// or a manual sync will catch up.
func (s *Service) firstSync(ctx context.Context, itemID int64) {
	res, err := s.SyncItem(ctx, itemID)
	if err != nil {
		s.logger.WarnContext(ctx, "initial sync after link failed", "item_id", itemID, "err", err)
		return
	}
	s.logger.InfoContext(ctx, "initial sync after link complete", "item_id", itemID,
		"added", res.Added, "modified", res.Modified, "removed", res.Removed, "skipped", res.Skipped)
}

func (s *Service) finishSession(ctx context.Context, row db.PlaidLinkSession, status, code string, itemID *int64) (LinkSession, error) {
	p := db.FinishLinkSessionParams{
		Status:    status,
		ErrorCode: sql.NullString{String: code, Valid: code != ""},
		Now:       database.FormatTimestamp(s.now()),
		ID:        row.ID,
	}
	if itemID != nil {
		p.PlaidItemID = sql.NullInt64{Int64: *itemID, Valid: true}
	}
	if err := s.q.FinishLinkSession(ctx, p); err != nil {
		return LinkSession{}, fmt.Errorf("update link session: %w", err)
	}
	updated, err := s.q.GetLinkSession(ctx, row.ID)
	if err != nil {
		return LinkSession{}, fmt.Errorf("load link session: %w", err)
	}
	return s.linkSessionView(ctx, updated)
}

func (s *Service) linkSessionView(ctx context.Context, row db.PlaidLinkSession) (LinkSession, error) {
	expires, err := database.ParseTimestamp(row.ExpiresAt)
	if err != nil {
		return LinkSession{}, err
	}
	v := LinkSession{
		ID:        row.ID,
		Mode:      row.Mode,
		Status:    row.Status,
		URL:       row.HostedLinkUrl,
		ExpiresAt: expires,
		ErrorCode: strPtr(row.ErrorCode),
	}
	if row.PlaidItemID.Valid {
		item, err := s.GetItem(ctx, row.PlaidItemID.Int64)
		switch {
		case err == nil:
			v.Item = &item
		case !errors.Is(err, ErrItemNotFound):
			return LinkSession{}, err
		}
	}
	return v, nil
}

// CheckEnvironment refuses a database that holds Items from a different
// Plaid environment: Sandbox and Production tokens are not interchangeable,
// and test data must not mix with real data.
func (s *Service) CheckEnvironment(ctx context.Context) error {
	n, err := s.q.CountPlaidItemsOutsideEnv(ctx, s.plaid.Env())
	if err != nil {
		return fmt.Errorf("check plaid environment: %w", err)
	}
	if n > 0 {
		return fmt.Errorf("the database (PF_DB_PATH) has %d linked institution(s) from a different Plaid environment than PF_PLAID_ENV=%s; use a separate database file for each environment", n, s.plaid.Env())
	}
	return nil
}
