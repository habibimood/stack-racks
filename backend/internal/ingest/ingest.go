// Package ingest is the single write path for transactions from every source
// (Plaid sync now, CSV import later). See CLAUDE.md rule 8.
//
// Duplicate detection is by (source, external_id): re-delivering a
// transaction updates the existing row instead of adding a second one.
// Bank-side fields are refreshed; user edits (category, display name, notes,
// hidden) are never overwritten.
package ingest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/rules"
	"personalfinance/backend/internal/transfers"
)

// Sources.
const (
	SourcePlaid = "plaid"
	SourceCSV   = "csv"
)

// Txn is one transaction as reported by a source, already converted to our
// conventions: AmountCents is negative for money out.
type Txn struct {
	AccountID             int64
	ExternalID            string
	Date                  string // YYYY-MM-DD
	AuthorizedDate        *string
	AmountCents           int64
	Description           string
	MerchantName          *string
	MerchantLogoURL       *string
	Pending               bool
	PendingExternalID     *string // for a posted txn: the pending txn it replaces
	PlaidCategoryPrimary  *string
	PlaidCategoryDetailed *string
}

// Result counts what a batch changed.
type Result struct {
	Added    int
	Modified int
	Removed  int
	// Posted counts transactions that newly posted: inserted as posted, or a
	// pending one updated in place to posted. A posted transaction replacing a
	// pending one under a new id counts once, when it posts.
	Posted int
}

// Apply writes a batch from one source inside the caller's transaction (q must
// be bound to it). Upserts are applied before removals so a posted transaction
// can inherit edits from the pending one it replaces. Merchant rules and
// transfer pairs are re-checked afterwards (see packages rules and transfers).
func Apply(ctx context.Context, q *db.Queries, source, now string, upserts []Txn, removedIDs []string) (Result, error) {
	var res Result
	cats, err := loadCategoryMap(ctx, q)
	if err != nil {
		return res, err
	}

	for _, t := range upserts {
		if t.ExternalID == "" {
			return res, errors.New("ingest: transaction without external id")
		}
		bankCat := cats.bankCategory(t.PlaidCategoryPrimary, t.PlaidCategoryDetailed)
		matchKey := sql.NullString{String: rules.MatchKey(t.MerchantName, t.Description), Valid: true}

		existing, err := q.GetTransactionByExternalID(ctx, db.GetTransactionByExternalIDParams{Source: source, ExternalID: t.ExternalID})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			params := db.InsertTransactionParams{
				AccountID:             t.AccountID,
				Source:                source,
				ExternalID:            t.ExternalID,
				Date:                  t.Date,
				AuthorizedDate:        nullStr(t.AuthorizedDate),
				AmountCents:           t.AmountCents,
				Description:           t.Description,
				MerchantName:          nullStr(t.MerchantName),
				MerchantLogoUrl:       nullStr(t.MerchantLogoURL),
				Pending:               boolInt(t.Pending),
				PendingExternalID:     nullStr(t.PendingExternalID),
				PlaidCategoryPrimary:  nullStr(t.PlaidCategoryPrimary),
				PlaidCategoryDetailed: nullStr(t.PlaidCategoryDetailed),
				BankCategoryID:        bankCat,
				MatchKey:              matchKey,
				Now:                   now,
			}
			// A posted transaction replacing a pending one keeps the user's edits,
			// and takes over the paybacks pointing at the pending one.
			var pendingID int64
			if t.PendingExternalID != nil && *t.PendingExternalID != "" {
				prev, err := q.GetTransactionByExternalID(ctx, db.GetTransactionByExternalIDParams{Source: source, ExternalID: *t.PendingExternalID})
				switch {
				case err == nil:
					params.CategoryID = prev.CategoryID
					params.DisplayName = prev.DisplayName
					params.Notes = prev.Notes
					params.Hidden = prev.Hidden
					params.TagID = prev.TagID
					params.PaybackForID = prev.PaybackForID
					params.PaybackTag = prev.PaybackTag
					pendingID = prev.ID
				case !errors.Is(err, sql.ErrNoRows):
					return res, fmt.Errorf("ingest: load pending transaction: %w", err)
				}
			}
			newID, err := q.InsertTransaction(ctx, params)
			if err != nil {
				return res, fmt.Errorf("ingest: insert transaction: %w", err)
			}
			if pendingID != 0 {
				if err := q.RepointPaybacks(ctx, db.RepointPaybacksParams{NewID: sql.NullInt64{Int64: newID, Valid: true}, Now: now, OldID: sql.NullInt64{Int64: pendingID, Valid: true}}); err != nil {
					return res, fmt.Errorf("ingest: move paybacks: %w", err)
				}
				if err := q.RepointCashLines(ctx, db.RepointCashLinesParams{NewID: sql.NullInt64{Int64: newID, Valid: true}, Now: now, OldID: sql.NullInt64{Int64: pendingID, Valid: true}}); err != nil {
					return res, fmt.Errorf("ingest: move cash lines: %w", err)
				}
			}
			res.Added++
			if !t.Pending {
				res.Posted++
			}
		case err != nil:
			return res, fmt.Errorf("ingest: load transaction: %w", err)
		default:
			if err := q.UpdateTransactionFromBank(ctx, db.UpdateTransactionFromBankParams{
				AccountID:             t.AccountID,
				Date:                  t.Date,
				AuthorizedDate:        nullStr(t.AuthorizedDate),
				AmountCents:           t.AmountCents,
				Description:           t.Description,
				MerchantName:          nullStr(t.MerchantName),
				MerchantLogoUrl:       nullStr(t.MerchantLogoURL),
				Pending:               boolInt(t.Pending),
				PendingExternalID:     nullStr(t.PendingExternalID),
				PlaidCategoryPrimary:  nullStr(t.PlaidCategoryPrimary),
				PlaidCategoryDetailed: nullStr(t.PlaidCategoryDetailed),
				BankCategoryID:        bankCat,
				MatchKey:              matchKey,
				Now:                   now,
				ID:                    existing.ID,
			}); err != nil {
				return res, fmt.Errorf("ingest: update transaction: %w", err)
			}
			res.Modified++
			if existing.Pending != 0 && !t.Pending {
				res.Posted++
			}
		}
	}

	// Removed transactions are kept and flagged, never deleted.
	for _, id := range removedIDs {
		n, err := q.MarkTransactionRemoved(ctx, db.MarkTransactionRemovedParams{Now: now, Source: source, ExternalID: id})
		if err != nil {
			return res, fmt.Errorf("ingest: mark removed: %w", err)
		}
		res.Removed += int(n)
	}

	// Merchant rules first: they can put a transaction in a transfer category.
	if err := rules.Apply(ctx, q, now); err != nil {
		return res, err
	}
	if err := transfers.Reconcile(ctx, q, now); err != nil {
		return res, err
	}
	return res, nil
}

type categoryMap struct {
	byPrimary  map[string]int64
	byDetailed map[string]int64
}

func loadCategoryMap(ctx context.Context, q *db.Queries) (categoryMap, error) {
	rows, err := q.ListCategories(ctx)
	if err != nil {
		return categoryMap{}, fmt.Errorf("ingest: load categories: %w", err)
	}
	m := categoryMap{byPrimary: map[string]int64{}, byDetailed: map[string]int64{}}
	for _, c := range rows {
		if c.PlaidPrimary.Valid {
			m.byPrimary[c.PlaidPrimary.String] = c.ID
		}
		if c.PlaidDetailed.Valid {
			m.byDetailed[c.PlaidDetailed.String] = c.ID
		}
	}
	return m, nil
}

// bankCategory maps Plaid's category to ours: a detailed-category mapping
// (e.g. credit-card payments) wins, then the primary. Unknown primaries fall
// back to Other so every bank transaction has a category.
func (m categoryMap) bankCategory(primary, detailed *string) sql.NullInt64 {
	if detailed != nil {
		if id, ok := m.byDetailed[*detailed]; ok {
			return sql.NullInt64{Int64: id, Valid: true}
		}
	}
	if primary == nil || *primary == "" {
		return sql.NullInt64{}
	}
	if id, ok := m.byPrimary[*primary]; ok {
		return sql.NullInt64{Int64: id, Valid: true}
	}
	if id, ok := m.byPrimary["OTHER"]; ok {
		return sql.NullInt64{Int64: id, Valid: true}
	}
	return sql.NullInt64{}
}

func nullStr(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
