// Package banksync links Plaid Items and keeps their accounts (and, later,
// transactions) in sync. All Plaid access tokens are encrypted at rest.
package banksync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/money"
	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/secretbox"
)

// DaysRequested is the Transactions history pulled when an Item is created.
// 730 is Plaid's maximum; it cannot be changed after the Item exists.
const DaysRequested = 730

// DefaultSandboxInstitution is "First Platypus Bank" in Plaid Sandbox.
const DefaultSandboxInstitution = "ins_109508"

var (
	ErrSandboxOnly   = errors.New("this operation is only available in the Plaid sandbox")
	ErrAlreadyLinked = errors.New("this institution is already linked")
	ErrItemNotFound  = errors.New("linked institution not found")
)

type Service struct {
	db     *sql.DB
	q      *db.Queries
	plaid  *plaid.Client
	box    *secretbox.Box
	logger *slog.Logger
	now    func() time.Time

	syncMu sync.Mutex // one sync at a time (scheduler and manual sync)
	linkMu sync.Mutex // one link completion at a time (public tokens are single-use)
}

func NewService(conn *sql.DB, client *plaid.Client, box *secretbox.Box, logger *slog.Logger) *Service {
	return &Service{db: conn, q: db.New(conn), plaid: client, box: box, logger: logger, now: time.Now}
}

// SetNow overrides the clock (tests only).
func (s *Service) SetNow(now func() time.Time) { s.now = now }

// Item is the API view of a linked institution. It never includes the token.
type Item struct {
	ID              int64
	InstitutionID   *string
	InstitutionName *string
	Status          string
	LastErrorCode   *string
	LastSyncedAt    *time.Time
	CreatedAt       time.Time
	AccountCount    int64
}

// LinkSandboxItem creates a Sandbox Item for institutionID without Plaid Link,
// stores it, and imports its accounts. Real institutions go through Hosted
// Link (StartLink / CompleteLink).
func (s *Service) LinkSandboxItem(ctx context.Context, institutionID string) (Item, error) {
	if s.plaid.Env() != plaid.EnvSandbox {
		return Item{}, ErrSandboxOnly
	}
	if institutionID == "" {
		institutionID = DefaultSandboxInstitution
	}
	if _, err := s.q.GetPlaidItemByInstitution(ctx, nullStr(institutionID)); err == nil {
		return Item{}, ErrAlreadyLinked
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Item{}, fmt.Errorf("check existing item: %w", err)
	}

	publicToken, err := s.plaid.SandboxPublicTokenCreate(ctx, institutionID, DaysRequested)
	if err != nil {
		return Item{}, err
	}
	return s.completeLink(ctx, publicToken, institutionID)
}

// completeLink exchanges a public token and stores the Item and its accounts.
// If anything fails after the exchange, the new Item is removed at Plaid so
// it is not left orphaned (and billed).
func (s *Service) completeLink(ctx context.Context, publicToken, institutionID string) (item Item, err error) {
	accessToken, plaidItemID, err := s.plaid.ExchangePublicToken(ctx, publicToken)
	if err != nil {
		return Item{}, err
	}
	defer func() {
		if err != nil {
			if rmErr := s.plaid.RemoveItem(context.WithoutCancel(ctx), accessToken); rmErr != nil {
				s.logger.ErrorContext(ctx, "failed to remove orphaned Plaid item after link error", "err", rmErr)
			}
		}
	}()

	plaidAccounts, plaidItem, err := s.plaid.GetAccounts(ctx, accessToken)
	if err != nil {
		return Item{}, err
	}
	if plaidItem.InstitutionID != nil && *plaidItem.InstitutionID != "" {
		institutionID = *plaidItem.InstitutionID
	}
	var institutionName *string
	if institutionID != "" {
		name, err := s.plaid.InstitutionName(ctx, institutionID)
		if err != nil {
			return Item{}, err
		}
		institutionName = &name
	}

	enc, err := s.box.Seal([]byte(accessToken), []byte(plaidItemID))
	if err != nil {
		return Item{}, fmt.Errorf("encrypt access token: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	now := database.FormatTimestamp(s.now())
	row, err := q.CreatePlaidItem(ctx, db.CreatePlaidItemParams{
		PlaidItemID:     plaidItemID,
		AccessTokenEnc:  enc,
		InstitutionID:   nullStrPtr(nonEmpty(institutionID)),
		InstitutionName: nullStrPtr(institutionName),
		PlaidEnv:        s.plaid.Env(),
		Now:             now,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Item{}, ErrAlreadyLinked
		}
		return Item{}, fmt.Errorf("store item: %w", err)
	}
	if err := s.upsertAccounts(ctx, q, row.ID, institutionName, plaidAccounts); err != nil {
		return Item{}, err
	}
	if err := tx.Commit(); err != nil {
		return Item{}, fmt.Errorf("commit: %w", err)
	}
	return s.GetItem(ctx, row.ID)
}

// upsertAccounts creates or refreshes local accounts for a Plaid Item.
// Account names are set only on creation so user renames are kept.
func (s *Service) upsertAccounts(ctx context.Context, q *db.Queries, itemRowID int64, institution *string, list []plaid.Account) error {
	now := nullStr(database.FormatTimestamp(s.now()))
	for _, pa := range list {
		if pa.Balances.ISOCurrencyCode != nil && *pa.Balances.ISOCurrencyCode != "USD" {
			// USD only (see docs/data-model.md). Log the fact, not the account.
			s.logger.WarnContext(ctx, "skipping non-USD account")
			continue
		}
		accType := MapAccountType(pa.Type, pa.Subtype)
		bal, err := convertBalances(pa.Balances, accType)
		if err != nil {
			return err
		}

		existing, err := q.GetAccountByPlaidAccountID(ctx, nullStr(pa.AccountID))
		switch {
		case errors.Is(err, sql.ErrNoRows):
			name := strings.TrimSpace(pa.Name)
			if name == "" {
				name = "Account"
			}
			if _, err := q.CreatePlaidAccount(ctx, db.CreatePlaidAccountParams{
				Name:                  truncate(name, 100),
				Type:                  string(accType),
				Institution:           nullStrPtr(institution),
				PlaidItemID:           sql.NullInt64{Int64: itemRowID, Valid: true},
				PlaidAccountID:        nullStr(pa.AccountID),
				Mask:                  nullStrPtr(pa.Mask),
				CurrentBalanceCents:   bal.current,
				AvailableBalanceCents: bal.available,
				CreditLimitCents:      bal.limit,
				Now:                   now,
			}); err != nil {
				return fmt.Errorf("create linked account: %w", err)
			}
		case err != nil:
			return fmt.Errorf("load linked account: %w", err)
		default:
			if err := q.UpdatePlaidAccountBalances(ctx, db.UpdatePlaidAccountBalancesParams{
				Mask:                  nullStrPtr(pa.Mask),
				CurrentBalanceCents:   bal.current,
				AvailableBalanceCents: bal.available,
				CreditLimitCents:      bal.limit,
				Now:                   now,
				ID:                    existing.ID,
			}); err != nil {
				return fmt.Errorf("update linked account: %w", err)
			}
		}
	}
	return nil
}

type balances struct {
	current, available, limit sql.NullInt64
}

// convertBalances turns Plaid's balances into signed cents. Plaid reports
// amounts owed on credit and loan accounts as positive; we store them negative.
// Available (remaining credit for cards) and limit are stored as reported.
func convertBalances(b plaid.Balances, t accounts.Type) (balances, error) {
	var out balances
	var err error
	if out.current, err = cents(b.Current); err != nil {
		return out, fmt.Errorf("current balance: %w", err)
	}
	if out.available, err = cents(b.Available); err != nil {
		return out, fmt.Errorf("available balance: %w", err)
	}
	if out.limit, err = cents(b.Limit); err != nil {
		return out, fmt.Errorf("credit limit: %w", err)
	}
	if t.IsLiability() && out.current.Valid {
		out.current.Int64 = -out.current.Int64
	}
	return out, nil
}

func cents(n *json.Number) (sql.NullInt64, error) {
	if n == nil {
		return sql.NullInt64{}, nil
	}
	c, err := money.ParseCents(n.String())
	if err != nil {
		return sql.NullInt64{}, err
	}
	return sql.NullInt64{Int64: c, Valid: true}, nil
}

// MapAccountType maps Plaid's account type/subtype to ours.
func MapAccountType(plaidType string, subtype *string) accounts.Type {
	sub := ""
	if subtype != nil {
		sub = *subtype
	}
	switch plaidType {
	case "depository":
		switch sub {
		case "checking", "paypal", "prepaid", "cash management", "ebt":
			return accounts.Checking
		case "savings", "money market", "cd", "hsa":
			return accounts.Savings
		}
		return accounts.Checking
	case "credit":
		return accounts.CreditCard
	case "loan":
		return accounts.Loan
	case "investment", "brokerage":
		return accounts.Investment
	}
	return accounts.Other
}

func (s *Service) GetItem(ctx context.Context, id int64) (Item, error) {
	items, err := s.ListItems(ctx)
	if err != nil {
		return Item{}, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return Item{}, ErrItemNotFound
}

func (s *Service) ListItems(ctx context.Context) ([]Item, error) {
	rows, err := s.q.ListPlaidItemsWithAccountCounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		created, err := database.ParseTimestamp(r.CreatedAt)
		if err != nil {
			return nil, err
		}
		it := Item{
			ID:              r.ID,
			InstitutionID:   strPtr(r.InstitutionID),
			InstitutionName: strPtr(r.InstitutionName),
			Status:          r.Status,
			LastErrorCode:   strPtr(r.LastErrorCode),
			CreatedAt:       created,
			AccountCount:    r.AccountCount,
		}
		if r.LastSyncedAt.Valid {
			t, err := database.ParseTimestamp(r.LastSyncedAt.String)
			if err != nil {
				return nil, err
			}
			it.LastSyncedAt = &t
		}
		out = append(out, it)
	}
	return out, nil
}

// RemoveItem revokes the Item at Plaid (which stops billing), then unlinks and
// archives its accounts locally. Accounts are kept so history is not lost.
func (s *Service) RemoveItem(ctx context.Context, id int64) error {
	row, err := s.q.GetPlaidItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrItemNotFound
	}
	if err != nil {
		return fmt.Errorf("load item: %w", err)
	}
	token, err := s.accessToken(row)
	if err != nil {
		return err
	}
	if err := s.plaid.RemoveItem(ctx, token); err != nil {
		// Already gone at Plaid: safe to clean up locally.
		switch plaid.ErrorCode(err) {
		case "ITEM_NOT_FOUND", "INVALID_ACCESS_TOKEN":
		default:
			return err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	now := database.FormatTimestamp(s.now())
	if err := q.UnlinkAndArchiveItemAccounts(ctx, db.UnlinkAndArchiveItemAccountsParams{
		Now:         now,
		PlaidItemID: sql.NullInt64{Int64: id, Valid: true},
	}); err != nil {
		return fmt.Errorf("unlink accounts: %w", err)
	}
	if err := q.DeletePlaidItem(ctx, id); err != nil {
		return fmt.Errorf("delete item: %w", err)
	}
	return tx.Commit()
}

func (s *Service) accessToken(row db.PlaidItem) (string, error) {
	pt, err := s.box.Open(row.AccessTokenEnc, []byte(row.PlaidItemID))
	if err != nil {
		return "", fmt.Errorf("decrypt access token for item %d: %w", row.ID, err)
	}
	return string(pt), nil
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func nullStrPtr(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	v := n.String
	return &v
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}
