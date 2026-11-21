// Package accounts holds the business rules for financial accounts.
package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
)

type Type string

const (
	Checking   Type = "checking"
	Savings    Type = "savings"
	CreditCard Type = "credit_card"
	Cash       Type = "cash"
	Investment Type = "investment"
	Loan       Type = "loan"
	Other      Type = "other"
)

func (t Type) Valid() bool {
	switch t {
	case Checking, Savings, CreditCard, Cash, Investment, Loan, Other:
		return true
	}
	return false
}

// IsLiability reports whether balances for this type are amounts owed,
// which are stored as negative cents.
func (t Type) IsLiability() bool { return t == CreditCard || t == Loan }

const maxTextLen = 100

var ErrNotFound = errors.New("account not found")

// ValidationError is returned for bad input. Its message is safe to show to
// the client: it never echoes the submitted values.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

type Account struct {
	ID                  int64
	Name                string
	Type                Type
	Institution         *string
	OpeningBalanceCents int64
	OpeningBalanceDate  *string // YYYY-MM-DD
	Color               string  // #rrggbb: chosen, or the palette default
	ArchivedAt          *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time

	// Set only for accounts linked through Plaid.
	PlaidItemID *int64
	Mask        *string
	Balance     *Balance
}

// Balance is the latest balance reported by the bank, in signed cents
// (amounts owed on credit and loan accounts are negative).
type Balance struct {
	CurrentCents   *int64
	AvailableCents *int64
	LimitCents     *int64
	AsOf           time.Time
}

// Linked reports whether the account is currently linked to a Plaid Item.
func (a Account) Linked() bool { return a.PlaidItemID != nil }

type CreateInput struct {
	Name                string
	Type                Type
	Institution         *string
	OpeningBalanceCents int64
	OpeningBalanceDate  *string
}

// UpdateInput is a partial update. Nil pointers mean "leave unchanged".
// Institution and OpeningBalanceDate are nullable, so they carry an explicit
// Set flag to distinguish "clear it" from "leave it".
type UpdateInput struct {
	Name                  *string
	Type                  *Type
	SetInstitution        bool
	Institution           *string
	OpeningBalanceCents   *int64
	SetOpeningBalanceDate bool
	OpeningBalanceDate    *string
	Archived              *bool
	Color                 *string // #rrggbb
}

type Service struct {
	db  *sql.DB
	q   *db.Queries
	now func() time.Time
}

func NewService(conn *sql.DB) *Service {
	return &Service{db: conn, q: db.New(conn), now: time.Now}
}

// SetNow overrides the clock (tests only).
func (s *Service) SetNow(now func() time.Time) { s.now = now }

func (s *Service) Create(ctx context.Context, in CreateInput) (Account, error) {
	f := fields{
		Name:                in.Name,
		Type:                in.Type,
		Institution:         in.Institution,
		OpeningBalanceCents: in.OpeningBalanceCents,
		OpeningBalanceDate:  in.OpeningBalanceDate,
	}
	if err := f.normalizeAndValidate(); err != nil {
		return Account{}, err
	}

	row, err := s.q.CreateAccount(ctx, db.CreateAccountParams{
		Name:                f.Name,
		Type:                string(f.Type),
		Institution:         nullString(f.Institution),
		OpeningBalanceCents: f.OpeningBalanceCents,
		OpeningBalanceDate:  nullString(f.OpeningBalanceDate),
		Now:                 database.FormatTimestamp(s.now()),
	})
	if err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	return fromRow(row)
}

func (s *Service) Get(ctx context.Context, id int64) (Account, error) {
	row, err := s.q.GetAccount(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("get account: %w", err)
	}
	return fromRow(row)
}

// List returns accounts ordered by name (case-insensitive).
func (s *Service) List(ctx context.Context, includeArchived bool) ([]Account, error) {
	var rows []db.Account
	var err error
	if includeArchived {
		rows, err = s.q.ListAllAccounts(ctx)
	} else {
		rows, err = s.q.ListActiveAccounts(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	out := make([]Account, 0, len(rows))
	for _, r := range rows {
		a, err := fromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// Update applies a partial update. Validation runs on the merged result, so
// e.g. changing type to credit_card with a positive opening balance fails.
func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (Account, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	row, err := q.GetAccount(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("get account: %w", err)
	}

	// Linked accounts take their type and balance from the bank.
	if row.PlaidItemID.Valid {
		switch {
		case in.Type != nil && *in.Type != Type(row.Type):
			return Account{}, &ValidationError{"type", "cannot be changed on a bank-linked account"}
		case in.OpeningBalanceCents != nil || in.SetOpeningBalanceDate:
			return Account{}, &ValidationError{"opening_balance_cents", "cannot be set on a bank-linked account"}
		}
	}

	f := fields{
		Name:                row.Name,
		Type:                Type(row.Type),
		Institution:         ptrFromNull(row.Institution),
		OpeningBalanceCents: row.OpeningBalanceCents,
		OpeningBalanceDate:  ptrFromNull(row.OpeningBalanceDate),
	}
	if in.Name != nil {
		f.Name = *in.Name
	}
	if in.Type != nil {
		f.Type = *in.Type
	}
	if in.SetInstitution {
		f.Institution = in.Institution
	}
	if in.OpeningBalanceCents != nil {
		f.OpeningBalanceCents = *in.OpeningBalanceCents
	}
	if in.SetOpeningBalanceDate {
		f.OpeningBalanceDate = in.OpeningBalanceDate
	}
	if err := f.normalizeAndValidate(); err != nil {
		return Account{}, err
	}

	color := row.Color
	if in.Color != nil {
		c := strings.ToLower(strings.TrimSpace(*in.Color))
		if !validColor(c) {
			return Account{}, &ValidationError{"color", "must be a hex color like #3b82f6"}
		}
		color = sql.NullString{String: c, Valid: true}
	}

	now := database.FormatTimestamp(s.now())
	archivedAt := row.ArchivedAt
	if in.Archived != nil {
		switch {
		case *in.Archived && !archivedAt.Valid:
			archivedAt = sql.NullString{String: now, Valid: true}
		case !*in.Archived:
			archivedAt = sql.NullString{}
		}
	}

	updated, err := q.UpdateAccount(ctx, db.UpdateAccountParams{
		Name:                f.Name,
		Type:                string(f.Type),
		Institution:         nullString(f.Institution),
		OpeningBalanceCents: f.OpeningBalanceCents,
		OpeningBalanceDate:  nullString(f.OpeningBalanceDate),
		ArchivedAt:          archivedAt,
		Color:               color,
		UpdatedAt:           now,
		ID:                  id,
	})
	if err != nil {
		return Account{}, fmt.Errorf("update account: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Account{}, fmt.Errorf("commit: %w", err)
	}
	return fromRow(updated)
}

// fields is the editable state of an account, validated as a whole.
type fields struct {
	Name                string
	Type                Type
	Institution         *string
	OpeningBalanceCents int64
	OpeningBalanceDate  *string
}

func (f *fields) normalizeAndValidate() error {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		return &ValidationError{"name", "is required"}
	}
	if utf8.RuneCountInString(f.Name) > maxTextLen {
		return &ValidationError{"name", fmt.Sprintf("must be at most %d characters", maxTextLen)}
	}

	if !f.Type.Valid() {
		return &ValidationError{"type", "must be one of checking, savings, credit_card, cash, investment, loan, other"}
	}

	if f.Institution != nil {
		inst := strings.TrimSpace(*f.Institution)
		if inst == "" {
			f.Institution = nil
		} else if utf8.RuneCountInString(inst) > maxTextLen {
			return &ValidationError{"institution", fmt.Sprintf("must be at most %d characters", maxTextLen)}
		} else {
			f.Institution = &inst
		}
	}

	if f.OpeningBalanceDate != nil {
		d, err := time.Parse(database.DateLayout, *f.OpeningBalanceDate)
		// Round-trip check rejects lenient forms; Parse already rejects 2026-02-30.
		if err != nil || d.Format(database.DateLayout) != *f.OpeningBalanceDate {
			return &ValidationError{"opening_balance_date", "must be a valid date in YYYY-MM-DD format"}
		}
	}
	if f.OpeningBalanceCents != 0 && f.OpeningBalanceDate == nil {
		return &ValidationError{"opening_balance_date", "is required when opening_balance_cents is non-zero"}
	}

	// Liabilities carry negative balances. A positive opening balance on a
	// card or loan is almost always a sign mistake, so reject it.
	if f.Type.IsLiability() && f.OpeningBalanceCents > 0 {
		return &ValidationError{"opening_balance_cents", "must be zero or negative for credit_card and loan accounts (amount owed is negative)"}
	}
	return nil
}

func fromRow(r db.Account) (Account, error) {
	created, err := database.ParseTimestamp(r.CreatedAt)
	if err != nil {
		return Account{}, err
	}
	updated, err := database.ParseTimestamp(r.UpdatedAt)
	if err != nil {
		return Account{}, err
	}
	a := Account{
		ID:                  r.ID,
		Name:                r.Name,
		Type:                Type(r.Type),
		Institution:         ptrFromNull(r.Institution),
		OpeningBalanceCents: r.OpeningBalanceCents,
		OpeningBalanceDate:  ptrFromNull(r.OpeningBalanceDate),
		Color:               ColorOf(r.ID, r.Color),
		CreatedAt:           created,
		UpdatedAt:           updated,
	}
	if r.ArchivedAt.Valid {
		t, err := database.ParseTimestamp(r.ArchivedAt.String)
		if err != nil {
			return Account{}, err
		}
		a.ArchivedAt = &t
	}
	if r.PlaidItemID.Valid {
		id := r.PlaidItemID.Int64
		a.PlaidItemID = &id
	}
	a.Mask = ptrFromNull(r.Mask)
	if r.BalanceUpdatedAt.Valid {
		asOf, err := database.ParseTimestamp(r.BalanceUpdatedAt.String)
		if err != nil {
			return Account{}, err
		}
		a.Balance = &Balance{
			CurrentCents:   int64FromNull(r.CurrentBalanceCents),
			AvailableCents: int64FromNull(r.AvailableBalanceCents),
			LimitCents:     int64FromNull(r.CreditLimitCents),
			AsOf:           asOf,
		}
	}
	return a, nil
}

// FromRow converts a stored account row (used by other packages, e.g. plaid sync).
func FromRow(r db.Account) (Account, error) { return fromRow(r) }

func int64FromNull(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func nullString(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

func ptrFromNull(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	s := n.String
	return &s
}

// Palette is the default account colors, by account id. Blues, purples and
// neutrals: red and green mean spending and income in the apps.
var Palette = []string{"#3b82f6", "#8b5cf6", "#06b6d4", "#f59e0b", "#6366f1", "#ec4899", "#64748b", "#0ea5e9"}

// ColorOf is an account's chart color: the one chosen, else a palette color.
func ColorOf(id int64, chosen sql.NullString) string {
	if chosen.Valid {
		return chosen.String
	}
	return Palette[(id-1+int64(len(Palette)))%int64(len(Palette))]
}

func validColor(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	for _, r := range c[1:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
