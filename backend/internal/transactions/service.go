// Package transactions reads transactions and applies the user's edits.
// Transactions are created only by package ingest; the user may change only
// the category, display name, notes, hidden flag, tag, and payback, and add
// cash entries (cash.go).
package transactions

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/rules"
	"personalfinance/backend/internal/transfers"
)

const (
	DefaultLimit      = 100
	MaxLimit          = 500
	maxDisplayNameLen = 100
	maxNotesLen       = 2000
)

var ErrNotFound = errors.New("transaction not found")

// ValidationError is safe to show to the client.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

type Category struct {
	ID            int64
	Name          string
	Kind          string // expense, income, or transfer
	PlaidPrimary  *string
	PlaidDetailed *string
	// Custom categories are created by the owner; built-in ones (Plaid
	// primaries, Credit Card Payment) can be renamed but not deleted, and
	// keep their kind.
	Custom bool
	// DefaultName is a built-in category's original name (to reset a rename);
	// nil for custom categories.
	DefaultName *string
	// Color is the chart color, lowercase #rrggbb.
	Color string
	// BudgetGroup is needs, wants, or savings (budget builder); only meaningful
	// for expense categories.
	BudgetGroup string
	// Icon is a Google Material Symbols name, e.g. "restaurant".
	Icon string
}

type Transaction struct {
	ID             int64
	AccountID      int64
	Source         string
	Date           string
	AuthorizedDate *string
	AmountCents    int64 // negative = money out
	// MerchantKey groups transactions from the same merchant (see package
	// rules). "" when there is nothing to group on. Not exposed by the API.
	MerchantKey string
	// Name is what to display: the user's display name, else the merchant,
	// else the bank's description.
	Name            string
	Description     string
	MerchantName    *string
	MerchantLogoURL *string
	DisplayName     *string
	// Category is the effective category: the manual choice, else the
	// matching rule's, else the bank's. CategorySource says which.
	Category           *Category
	CategorySource     string // CategorySource*
	BankCategory       *Category
	CategoryOverridden bool // a manual category is set
	// RuleID is the merchant rule matching this transaction, if any (it may be
	// overridden by a manual category).
	RuleID                *int64
	PlaidCategoryDetailed *string
	Notes                 *string
	Hidden                bool
	Tag                   *TagRef
	Pending               bool
	// TransferMatchID is the other side of an internal transfer, if paired.
	TransferMatchID *int64
	// Flow is how this transaction counts in reports (transfers.Flow*).
	Flow      string
	RemovedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time

	// Paybacks (see paybacks.go). PaidBackCents is, on a purchase, how much
	// money received from people pays it back (positive). Payback is set on
	// money received that the owner marked as a payback.
	PaidBackCents int64
	Payback       *Payback
	// PaybackPart marks one of the copies ForReports makes of a tag payback,
	// one per category of the tag's spending; PartCents is that category's
	// share (positive, it offsets spending like a refund).
	PaybackPart bool
	PartCents   int64

	// Cash lines (see cash.go). CashWithdrawal: cash spending can be added to
	// this transaction. CashLines are its lines that count (CashLinesCents in
	// all, positive). CashLine marks one of the copies ForReports makes, one
	// per line, in the line's category; PartCents is then the line's amount
	// (negative, it counts as spending).
	CashWithdrawal bool
	CashLines      []CashLine
	CashLinesCents int64
	CashLine       *CashLine

	paybackForID *int64
	paybackTag   bool
	accountType  string
}

// CountedCents is what the transaction adds up to in reports, with the stored
// sign (negative = money out): a purchase less what was paid back, a
// withdrawal less its cash lines, money received less what went to paybacks,
// or a tag payback part's or cash line copy's share.
func (t Transaction) CountedCents() int64 {
	if t.PaybackPart || t.CashLine != nil {
		return t.PartCents
	}
	amount := t.AmountCents + t.PaidBackCents + t.CashLinesCents
	if t.Payback != nil {
		amount -= t.Payback.AppliedCents
	}
	return amount
}

type Service struct {
	db  *sql.DB
	q   *db.Queries
	now func() time.Time
}

func NewService(conn *sql.DB) *Service {
	return &Service{db: conn, q: db.New(conn), now: time.Now}
}

func (s *Service) Categories(ctx context.Context) ([]Category, error) {
	return listCategories(ctx, s.q)
}

// listCategories reads through q, which may be bound to a transaction. The
// database has a single connection, so code inside a transaction must never
// use s.q directly (it would wait forever for the connection).
func listCategories(ctx context.Context, q *db.Queries) ([]Category, error) {
	rows, err := q.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, categoryFromRow(r))
	}
	return out, nil
}

func categoryMap(ctx context.Context, q *db.Queries) (map[int64]Category, error) {
	list, err := listCategories(ctx, q)
	if err != nil {
		return nil, err
	}
	m := make(map[int64]Category, len(list))
	for _, c := range list {
		m[c.ID] = c
	}
	return m, nil
}

// ListFilter selects transactions. Zero values mean "no filter".
type ListFilter struct {
	AccountID      *int64
	CategoryID     *int64
	TagID          *int64
	From, To       *string // YYYY-MM-DD, inclusive
	IncludeHidden  bool
	IncludeRemoved bool
	Limit          int
	Cursor         string // NextCursor from the previous page
}

type Page struct {
	Transactions []Transaction
	NextCursor   string // "" when there are no more
}

// List returns transactions newest first.
func (s *Service) List(ctx context.Context, f ListFilter) (Page, error) {
	limit := f.Limit
	switch {
	case limit == 0:
		limit = DefaultLimit
	case limit < 1 || limit > MaxLimit:
		return Page{}, &ValidationError{"limit", fmt.Sprintf("must be between 1 and %d", MaxLimit)}
	}
	for field, d := range map[string]*string{"from": f.From, "to": f.To} {
		if d != nil && !validDate(*d) {
			return Page{}, &ValidationError{field, "must be a date in YYYY-MM-DD format"}
		}
	}
	if f.From != nil && f.To != nil && *f.From > *f.To {
		return Page{}, &ValidationError{"from", "must not be after to"}
	}

	p := db.ListTransactionsParams{
		IncludeHidden:  boolInt(f.IncludeHidden),
		IncludeRemoved: boolInt(f.IncludeRemoved),
		RowLimit:       int64(limit + 1),
	}
	if f.AccountID != nil {
		p.AccountID = *f.AccountID
	}
	if f.CategoryID != nil {
		p.CategoryID = *f.CategoryID
	}
	if f.TagID != nil {
		p.TagID = *f.TagID
	}
	if f.From != nil {
		p.FromDate = *f.From
	}
	if f.To != nil {
		p.ToDate = *f.To
	}
	if f.Cursor != "" {
		date, id, ok := decodeCursor(f.Cursor)
		if !ok {
			return Page{}, &ValidationError{"cursor", "is invalid; use next_cursor from the previous page"}
		}
		p.BeforeDate = date
		p.BeforeID = sql.NullInt64{Int64: id, Valid: true}
	}

	rows, err := s.q.ListTransactions(ctx, p)
	if err != nil {
		return Page{}, fmt.Errorf("list transactions: %w", err)
	}
	var page Page
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		page.NextCursor = encodeCursor(last.Date, last.ID)
	}
	if page.Transactions, err = convertRows(ctx, s.q, rows); err != nil {
		return Page{}, err
	}
	return page, nil
}

// Range returns every transaction dated from..to (YYYY-MM-DD, inclusive),
// oldest first, with its flow. Hidden and removed ones are included; their
// flow is excluded. For reports, which need the whole range at once.
func (s *Service) Range(ctx context.Context, from, to string) ([]Transaction, error) {
	rows, err := s.q.ListTransactionsInRange(ctx, db.ListTransactionsInRangeParams{FromDate: from, ToDate: to})
	if err != nil {
		return nil, fmt.Errorf("list transactions in range: %w", err)
	}
	return convertRows(ctx, s.q, rows)
}

func (s *Service) Get(ctx context.Context, id int64) (Transaction, error) {
	row, err := s.q.GetTransaction(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("get transaction: %w", err)
	}
	out, err := convertRows(ctx, s.q, []db.Transaction{row})
	if err != nil {
		return Transaction{}, err
	}
	return out[0], nil
}

// UpdateInput is a partial update. Set* flags distinguish "clear" (nil) from
// "leave unchanged"; clearing the category reverts to the matching rule's
// category, else the bank's.
type UpdateInput struct {
	SetCategory bool
	CategoryID  *int64
	// CreateRule turns the category choice into a merchant rule: every
	// transaction from the same merchant, past and future, gets CategoryID
	// unless it has a manual category. This transaction then follows the rule
	// (no manual category), so later rule changes apply to it too.
	CreateRule     bool
	SetDisplayName bool
	DisplayName    *string
	SetNotes       bool
	Notes          *string
	Hidden         *bool
	Tag            TagChoice
	// Payback marks money received from a person as paying back a purchase
	// or the transaction's tag (see paybacks.go).
	Payback PaybackChoice
}

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (Transaction, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Transaction{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	row, err := q.GetTransaction(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("get transaction: %w", err)
	}

	p := userFields(row, database.FormatTimestamp(s.now()))
	if in.CreateRule && (!in.SetCategory || in.CategoryID == nil) {
		return Transaction{}, &ValidationError{"create_rule", "requires a category_id"}
	}
	if in.SetCategory {
		p.CategoryID = sql.NullInt64{}
		if in.CategoryID != nil {
			if err := checkCategoryExists(ctx, q, *in.CategoryID); err != nil {
				return Transaction{}, err
			}
			p.CategoryID = sql.NullInt64{Int64: *in.CategoryID, Valid: true}
		}
	}
	if in.CreateRule {
		key := rules.MatchKey(strPtr(row.MerchantName), row.Description)
		if key == "" {
			return Transaction{}, &ValidationError{"create_rule", "this transaction has no merchant or description to match other transactions on"}
		}
		if _, err := q.UpsertRule(ctx, db.UpsertRuleParams{
			MatchKey:   key,
			Label:      rules.Label(strPtr(row.MerchantName), row.Description),
			CategoryID: *in.CategoryID,
			Now:        p.Now,
		}); err != nil {
			return Transaction{}, fmt.Errorf("upsert rule: %w", err)
		}
		p.CategoryID = sql.NullInt64{} // follow the rule
	}
	if in.SetDisplayName {
		p.DisplayName = sql.NullString{}
		if in.DisplayName != nil {
			name := strings.TrimSpace(*in.DisplayName)
			if utf8.RuneCountInString(name) > maxDisplayNameLen {
				return Transaction{}, &ValidationError{"display_name", fmt.Sprintf("must be at most %d characters", maxDisplayNameLen)}
			}
			p.DisplayName = sql.NullString{String: name, Valid: name != ""}
		}
	}
	if in.SetNotes {
		p.Notes = sql.NullString{}
		if in.Notes != nil {
			if utf8.RuneCountInString(*in.Notes) > maxNotesLen {
				return Transaction{}, &ValidationError{"notes", fmt.Sprintf("must be at most %d characters", maxNotesLen)}
			}
			p.Notes = sql.NullString{String: *in.Notes, Valid: strings.TrimSpace(*in.Notes) != ""}
		}
	}
	if in.Hidden != nil {
		p.Hidden = boolInt(*in.Hidden)
	}
	if p.TagID, err = resolveTag(ctx, q, in.Tag, row.TagID, p.Now); err != nil {
		return Transaction{}, err
	}
	if p.PaybackForID, p.PaybackTag, err = resolvePayback(row, in.Payback); err != nil {
		return Transaction{}, err
	}
	if in.Payback.For != nil {
		if _, err := q.GetTransaction(ctx, *in.Payback.For); errors.Is(err, sql.ErrNoRows) {
			return Transaction{}, &ValidationError{"payback_for_id", "no such transaction"}
		} else if err != nil {
			return Transaction{}, fmt.Errorf("get payback purchase: %w", err)
		}
	}
	if in.Payback.Tag != nil && *in.Payback.Tag && !p.TagID.Valid {
		return Transaction{}, &ValidationError{"payback_tag", "requires a tag on the transaction"}
	}
	if !p.TagID.Valid {
		p.PaybackTag = 0 // removing the tag ends a tag payback
	}

	if err := q.UpdateTransactionUserFields(ctx, p); err != nil {
		return Transaction{}, fmt.Errorf("update transaction: %w", err)
	}
	// A category change can make or break a transfer pair: moving one side
	// out of a transfer category is how the user says "this is real spending".
	if in.CreateRule {
		if err := rules.Apply(ctx, q, p.Now); err != nil {
			return Transaction{}, err
		}
	}
	if in.SetCategory {
		if err := transfers.Reconcile(ctx, q, p.Now); err != nil {
			return Transaction{}, err
		}
	}
	if in.Payback.SetFor || in.Payback.Tag != nil {
		if err := checkPayback(ctx, q, id); err != nil {
			return Transaction{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Transaction{}, fmt.Errorf("commit: %w", err)
	}
	return s.Get(ctx, id)
}

// convertRows converts rows with their flows, paybacks and cash lines applied.
func convertRows(ctx context.Context, q *db.Queries, rows []db.Transaction) ([]Transaction, error) {
	out, err := baseRows(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	st, err := loadPaybacks(ctx, q)
	if err != nil {
		return nil, err
	}
	st.apply(out)
	return out, nil
}

// baseRows loads what fromRow needs (categories, account types, the
// accounts of transfer partners) once for the whole batch. Flows are the
// bank's view, before paybacks and cash lines.
func baseRows(ctx context.Context, q *db.Queries, rows []db.Transaction) ([]Transaction, error) {
	cats, err := categoryMap(ctx, q)
	if err != nil {
		return nil, err
	}
	typeRows, err := q.ListAccountTypes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list account types: %w", err)
	}
	accountTypes := make(map[int64]string, len(typeRows))
	for _, a := range typeRows {
		accountTypes[a.ID] = a.Type
	}
	var partnerIDs []int64
	for _, r := range rows {
		if r.TransferMatchID.Valid {
			partnerIDs = append(partnerIDs, r.TransferMatchID.Int64)
		}
	}
	tagRows, err := q.ListTagNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	tags := make(map[int64]TagRef, len(tagRows))
	for _, t := range tagRows {
		tags[t.ID] = TagRef{ID: t.ID, Name: t.Name}
	}
	ruleRows, err := q.ListRuleIDsByMatchKey(ctx)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	ruleByKey := make(map[string]int64, len(ruleRows))
	for _, r := range ruleRows {
		ruleByKey[r.MatchKey] = r.ID
	}
	partnerAccount := map[int64]int64{}
	if len(partnerIDs) > 0 {
		pr, err := q.ListTransactionAccounts(ctx, partnerIDs)
		if err != nil {
			return nil, fmt.Errorf("list transfer partners: %w", err)
		}
		for _, p := range pr {
			partnerAccount[p.ID] = p.AccountID
		}
	}

	out := make([]Transaction, 0, len(rows))
	for _, r := range rows {
		t, err := fromRow(r, cats)
		if err != nil {
			return nil, err
		}
		if tag, ok := tags[r.TagID.Int64]; ok && r.TagID.Valid {
			t.Tag = &tag
		}
		if id, ok := ruleByKey[r.MatchKey.String]; ok && r.MatchKey.String != "" {
			t.RuleID = &id
		}
		in := transfers.FlowInput{
			AmountCents: r.AmountCents,
			Hidden:      t.Hidden,
			Removed:     r.RemovedAt.Valid,
			Matched:     r.TransferMatchID.Valid,
			AccountType: accountTypes[r.AccountID],
		}
		if t.Category != nil {
			in.CategoryKind = t.Category.Kind
			if t.Category.PlaidDetailed != nil {
				in.CategoryPlaidDetailed = *t.Category.PlaidDetailed
			}
		}
		if r.TransferMatchID.Valid {
			in.MatchAccountType = accountTypes[partnerAccount[r.TransferMatchID.Int64]]
		}
		t.Flow = transfers.Flow(in)
		t.accountType = accountTypes[r.AccountID]
		t.CashWithdrawal = canHoldCash(t)
		out = append(out, t)
	}
	return out, nil
}

func fromRow(r db.Transaction, cats map[int64]Category) (Transaction, error) {
	t := Transaction{
		ID:                    r.ID,
		AccountID:             r.AccountID,
		Source:                r.Source,
		Date:                  r.Date,
		AuthorizedDate:        strPtr(r.AuthorizedDate),
		AmountCents:           r.AmountCents,
		Description:           r.Description,
		MerchantName:          strPtr(r.MerchantName),
		MerchantLogoURL:       strPtr(r.MerchantLogoUrl),
		DisplayName:           strPtr(r.DisplayName),
		PlaidCategoryDetailed: strPtr(r.PlaidCategoryDetailed),
		MerchantKey:           r.MatchKey.String,
		Notes:                 strPtr(r.Notes),
		Hidden:                r.Hidden == 1,
		Pending:               r.Pending == 1,
		CategoryOverridden:    r.CategoryID.Valid,
		paybackTag:            r.PaybackTag == 1,
	}
	if r.PaybackForID.Valid {
		id := r.PaybackForID.Int64
		t.paybackForID = &id
	}
	if r.TransferMatchID.Valid {
		id := r.TransferMatchID.Int64
		t.TransferMatchID = &id
	}
	switch {
	case t.DisplayName != nil:
		t.Name = *t.DisplayName
	case t.MerchantName != nil && *t.MerchantName != "":
		t.Name = *t.MerchantName
	default:
		t.Name = t.Description
	}
	if r.BankCategoryID.Valid {
		if c, ok := cats[r.BankCategoryID.Int64]; ok {
			t.BankCategory = &c
		}
	}
	// Precedence: manual > rule > bank. Must match the COALESCE in the SQL.
	t.Category, t.CategorySource = t.BankCategory, CategorySourceBank
	for _, layer := range []struct {
		id     sql.NullInt64
		source string
	}{{r.RuleCategoryID, CategorySourceRule}, {r.CategoryID, CategorySourceManual}} {
		if !layer.id.Valid {
			continue
		}
		if c, ok := cats[layer.id.Int64]; ok {
			t.Category, t.CategorySource = &c, layer.source
		}
	}
	if t.Category == nil {
		t.CategorySource = ""
	}
	var err error
	if t.CreatedAt, err = database.ParseTimestamp(r.CreatedAt); err != nil {
		return Transaction{}, err
	}
	if t.UpdatedAt, err = database.ParseTimestamp(r.UpdatedAt); err != nil {
		return Transaction{}, err
	}
	if r.RemovedAt.Valid {
		ts, err := database.ParseTimestamp(r.RemovedAt.String)
		if err != nil {
			return Transaction{}, err
		}
		t.RemovedAt = &ts
	}
	return t, nil
}

// Cursors are opaque to clients: base64url("YYYY-MM-DD|id").
func encodeCursor(date string, id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(date + "|" + strconv.FormatInt(id, 10)))
}

func decodeCursor(c string) (string, int64, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return "", 0, false
	}
	date, idStr, ok := strings.Cut(string(raw), "|")
	if !ok || !validDate(date) {
		return "", 0, false
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 1 {
		return "", 0, false
	}
	return date, id, true
}

func validDate(s string) bool {
	_, err := time.Parse(database.DateLayout, s)
	return err == nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	v := n.String
	return &v
}
