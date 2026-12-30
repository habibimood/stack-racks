package transactions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/transfers"
)

// Tags label transactions across categories and months, like "New York Trip"
// (owner decision, 2026-11-25). A transaction has at most one tag. A tag can
// also hold cash entries: spending typed in by hand that exists only in the
// tag's report, never in budgets or monthly reports.

const (
	maxTagNameLen       = 50
	maxCashDescLen      = 100
	maxBulkTransactions = 500
)

var (
	ErrTagNotFound       = errors.New("tag not found")
	ErrCashEntryNotFound = errors.New("cash entry not found")
)

type Tag struct {
	ID               int64
	Name             string
	TransactionCount int64 // not counting transactions the bank removed
	CashEntryCount   int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// TagRef is the tag shown on a transaction.
type TagRef struct {
	ID   int64
	Name string
}

// TagChoice sets a transaction's tag. With Set false the tag is left alone.
// Otherwise ID picks an existing tag, Name picks a tag by name (ignoring case)
// and creates it if there is none, and neither clears the tag.
type TagChoice struct {
	Set  bool
	ID   *int64
	Name *string
}

func (s *Service) ListTags(ctx context.Context) ([]Tag, error) {
	rows, err := s.q.ListTags(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	out := make([]Tag, 0, len(rows))
	for _, r := range rows {
		t, err := tagFromRow(db.Tag{ID: r.ID, Name: r.Name, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
		if err != nil {
			return nil, err
		}
		t.TransactionCount, t.CashEntryCount = r.TransactionCount, r.CashEntryCount
		out = append(out, t)
	}
	return out, nil
}

func (s *Service) GetTag(ctx context.Context, id int64) (Tag, error) {
	return s.tag(ctx, s.q, id)
}

// tag reads one tag with its counts.
func (s *Service) tag(ctx context.Context, q *db.Queries, id int64) (Tag, error) {
	rows, err := q.ListTags(ctx)
	if err != nil {
		return Tag{}, fmt.Errorf("list tags: %w", err)
	}
	for _, r := range rows {
		if r.ID == id {
			t, err := tagFromRow(db.Tag{ID: r.ID, Name: r.Name, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
			t.TransactionCount, t.CashEntryCount = r.TransactionCount, r.CashEntryCount
			return t, err
		}
	}
	return Tag{}, ErrTagNotFound
}

func tagFromRow(r db.Tag) (Tag, error) {
	t := Tag{ID: r.ID, Name: r.Name}
	var err error
	if t.CreatedAt, err = database.ParseTimestamp(r.CreatedAt); err != nil {
		return Tag{}, err
	}
	if t.UpdatedAt, err = database.ParseTimestamp(r.UpdatedAt); err != nil {
		return Tag{}, err
	}
	return t, nil
}

// normalizeTagName collapses whitespace and checks the length.
func normalizeTagName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", &ValidationError{"name", "is required"}
	}
	if utf8.RuneCountInString(name) > maxTagNameLen {
		return "", &ValidationError{"name", fmt.Sprintf("must be at most %d characters", maxTagNameLen)}
	}
	return name, nil
}

func (s *Service) CreateTag(ctx context.Context, name string) (Tag, error) {
	name, err := normalizeTagName(name)
	if err != nil {
		return Tag{}, err
	}
	if err := checkTagNameFree(ctx, s.q, name, 0); err != nil {
		return Tag{}, err
	}
	id, err := s.q.InsertTag(ctx, db.InsertTagParams{Name: name, Now: database.FormatTimestamp(s.now())})
	if err != nil {
		return Tag{}, fmt.Errorf("insert tag: %w", err)
	}
	return s.tag(ctx, s.q, id)
}

func checkTagNameFree(ctx context.Context, q *db.Queries, name string, excludeID int64) error {
	taken, err := q.TagNameTaken(ctx, db.TagNameTakenParams{Name: name, ExcludeID: excludeID})
	if err != nil {
		return fmt.Errorf("check tag name: %w", err)
	}
	if taken {
		return &ConflictError{"A tag with that name already exists."}
	}
	return nil
}

func (s *Service) RenameTag(ctx context.Context, id int64, name string) (Tag, error) {
	if _, err := s.tag(ctx, s.q, id); err != nil {
		return Tag{}, err
	}
	name, err := normalizeTagName(name)
	if err != nil {
		return Tag{}, err
	}
	if err := checkTagNameFree(ctx, s.q, name, id); err != nil {
		return Tag{}, err
	}
	if err := s.q.RenameTag(ctx, db.RenameTagParams{Name: name, Now: database.FormatTimestamp(s.now()), ID: id}); err != nil {
		return Tag{}, fmt.Errorf("rename tag: %w", err)
	}
	return s.tag(ctx, s.q, id)
}

// DeleteTag removes the tag from its transactions and deletes its cash
// entries. The client confirms first.
func (s *Service) DeleteTag(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	if _, err := q.GetTag(ctx, id); errors.Is(err, sql.ErrNoRows) {
		return ErrTagNotFound
	} else if err != nil {
		return fmt.Errorf("get tag: %w", err)
	}
	now := database.FormatTimestamp(s.now())
	tagID := sql.NullInt64{Int64: id, Valid: true}
	if err := q.ClearTransactionsTag(ctx, db.ClearTransactionsTagParams{Now: now, TagID: tagID}); err != nil {
		return fmt.Errorf("untag transactions: %w", err)
	}
	if err := q.DeleteTagCashEntries(ctx, id); err != nil {
		return fmt.Errorf("delete cash entries: %w", err)
	}
	if err := q.DeleteTag(ctx, id); err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}
	return tx.Commit()
}

// resolveTag turns a choice into the tag_id to store, creating a tag picked
// by a new name. cur is the transaction's current tag.
func resolveTag(ctx context.Context, q *db.Queries, c TagChoice, cur sql.NullInt64, now string) (sql.NullInt64, error) {
	switch {
	case !c.Set:
		return cur, nil
	case c.ID != nil && c.Name != nil:
		return cur, &ValidationError{"tag_id", "send tag_id or tag_name, not both"}
	case c.ID != nil:
		if _, err := q.GetTag(ctx, *c.ID); errors.Is(err, sql.ErrNoRows) {
			return cur, &ValidationError{"tag_id", "is not a known tag; see GET /api/v1/tags"}
		} else if err != nil {
			return cur, fmt.Errorf("get tag: %w", err)
		}
		return sql.NullInt64{Int64: *c.ID, Valid: true}, nil
	case c.Name != nil:
		name, err := normalizeTagName(*c.Name)
		if err != nil {
			return cur, &ValidationError{"tag_name", strings.TrimPrefix(err.Error(), "name: ")}
		}
		t, err := q.GetTagByName(ctx, name)
		if err == nil {
			return sql.NullInt64{Int64: t.ID, Valid: true}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return cur, fmt.Errorf("get tag by name: %w", err)
		}
		id, err := q.InsertTag(ctx, db.InsertTagParams{Name: name, Now: now})
		if err != nil {
			return cur, fmt.Errorf("insert tag: %w", err)
		}
		return sql.NullInt64{Int64: id, Valid: true}, nil
	default:
		return sql.NullInt64{}, nil
	}
}

// BulkInput changes many transactions at once: any of category, tag, and
// hidden. It never creates merchant rules.
type BulkInput struct {
	IDs         []int64
	SetCategory bool
	CategoryID  *int64 // nil reverts to the rule's or bank's category
	Tag         TagChoice
	Hidden      *bool
}

// BulkUpdate applies one change to every listed transaction, all or nothing.
// It returns how many transactions it changed.
func (s *Service) BulkUpdate(ctx context.Context, in BulkInput) (int, error) {
	if !in.SetCategory && !in.Tag.Set && in.Hidden == nil {
		return 0, &ValidationError{"body", "must set at least one of category_id, tag_id, tag_name, hidden"}
	}
	ids := make([]int64, 0, len(in.IDs))
	seen := make(map[int64]bool, len(in.IDs))
	for _, id := range in.IDs {
		if id < 1 {
			return 0, &ValidationError{"transaction_ids", "must be transaction ids"}
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > maxBulkTransactions {
		return 0, &ValidationError{"transaction_ids", fmt.Sprintf("must list between 1 and %d transactions", maxBulkTransactions)}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	now := database.FormatTimestamp(s.now())

	var category sql.NullInt64
	if in.SetCategory && in.CategoryID != nil {
		if err := checkCategoryExists(ctx, q, *in.CategoryID); err != nil {
			return 0, err
		}
		category = sql.NullInt64{Int64: *in.CategoryID, Valid: true}
	}
	// Resolve the tag once, so a new name creates one tag, not one per row.
	tag, err := resolveTag(ctx, q, in.Tag, sql.NullInt64{}, now)
	if err != nil {
		return 0, err
	}

	for _, id := range ids {
		row, err := q.GetTransaction(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, &ValidationError{"transaction_ids", fmt.Sprintf("transaction %d does not exist", id)}
		}
		if err != nil {
			return 0, fmt.Errorf("get transaction: %w", err)
		}
		p := userFields(row, now)
		if in.SetCategory {
			p.CategoryID = category
		}
		if in.Tag.Set {
			p.TagID = tag
		}
		if in.Hidden != nil {
			p.Hidden = boolInt(*in.Hidden)
		}
		if err := q.UpdateTransactionUserFields(ctx, p); err != nil {
			return 0, fmt.Errorf("update transaction: %w", err)
		}
	}
	// A category change can make or break transfer pairs (see Update).
	if in.SetCategory {
		if err := transfers.Reconcile(ctx, q, now); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return len(ids), nil
}

// userFields starts an update from the row's current user-editable fields.
func userFields(row db.Transaction, now string) db.UpdateTransactionUserFieldsParams {
	return db.UpdateTransactionUserFieldsParams{
		CategoryID:   row.CategoryID,
		DisplayName:  row.DisplayName,
		Notes:        row.Notes,
		Hidden:       row.Hidden,
		TagID:        row.TagID,
		PaybackForID: row.PaybackForID,
		PaybackTag:   row.PaybackTag,
		Now:          now,
		ID:           row.ID,
	}
}

// CashEntry is cash spending typed in for a tag's report.
type CashEntry struct {
	ID          int64
	TagID       int64
	Date        string
	AmountCents int64 // spent; always positive
	Description string
	Notes       *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CashEntryInput creates a cash entry (all but Notes required) or changes one
// (nil fields stay; SetNotes with Notes nil clears the notes).
type CashEntryInput struct {
	Date        *string
	AmountCents *int64
	Description *string
	SetNotes    bool
	Notes       *string
}

func cashEntryFromRow(r db.CashEntry) (CashEntry, error) {
	e := CashEntry{
		ID: r.ID, TagID: r.TagID, Date: r.Date, AmountCents: r.AmountCents,
		Description: r.Description, Notes: strPtr(r.Notes),
	}
	var err error
	if e.CreatedAt, err = database.ParseTimestamp(r.CreatedAt); err != nil {
		return CashEntry{}, err
	}
	if e.UpdatedAt, err = database.ParseTimestamp(r.UpdatedAt); err != nil {
		return CashEntry{}, err
	}
	return e, nil
}

// applyCashInput validates in and applies it on top of cur.
func applyCashInput(cur db.CashEntry, in CashEntryInput) (db.CashEntry, error) {
	if in.Date != nil {
		if !validDate(*in.Date) {
			return cur, &ValidationError{"date", "must be a date in YYYY-MM-DD format"}
		}
		cur.Date = *in.Date
	}
	if in.AmountCents != nil {
		if *in.AmountCents <= 0 {
			return cur, &ValidationError{"amount_cents", "must be a positive amount in cents (the amount spent)"}
		}
		cur.AmountCents = *in.AmountCents
	}
	if in.Description != nil {
		d := strings.Join(strings.Fields(*in.Description), " ")
		if d == "" {
			return cur, &ValidationError{"description", "is required"}
		}
		if utf8.RuneCountInString(d) > maxCashDescLen {
			return cur, &ValidationError{"description", fmt.Sprintf("must be at most %d characters", maxCashDescLen)}
		}
		cur.Description = d
	}
	if in.SetNotes {
		cur.Notes = sql.NullString{}
		if in.Notes != nil {
			if utf8.RuneCountInString(*in.Notes) > maxNotesLen {
				return cur, &ValidationError{"notes", fmt.Sprintf("must be at most %d characters", maxNotesLen)}
			}
			cur.Notes = sql.NullString{String: *in.Notes, Valid: strings.TrimSpace(*in.Notes) != ""}
		}
	}
	return cur, nil
}

func (s *Service) CreateCashEntry(ctx context.Context, tagID int64, in CashEntryInput) (CashEntry, error) {
	if _, err := s.q.GetTag(ctx, tagID); errors.Is(err, sql.ErrNoRows) {
		return CashEntry{}, ErrTagNotFound
	} else if err != nil {
		return CashEntry{}, fmt.Errorf("get tag: %w", err)
	}
	for field, missing := range map[string]bool{
		"date": in.Date == nil, "amount_cents": in.AmountCents == nil, "description": in.Description == nil,
	} {
		if missing {
			return CashEntry{}, &ValidationError{field, "is required"}
		}
	}
	e, err := applyCashInput(db.CashEntry{}, in)
	if err != nil {
		return CashEntry{}, err
	}
	id, err := s.q.InsertCashEntry(ctx, db.InsertCashEntryParams{
		TagID: tagID, Date: e.Date, AmountCents: e.AmountCents, Description: e.Description, Notes: e.Notes,
		Now: database.FormatTimestamp(s.now()),
	})
	if err != nil {
		return CashEntry{}, fmt.Errorf("insert cash entry: %w", err)
	}
	return s.cashEntry(ctx, id)
}

func (s *Service) UpdateCashEntry(ctx context.Context, id int64, in CashEntryInput) (CashEntry, error) {
	cur, err := s.q.GetCashEntry(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return CashEntry{}, ErrCashEntryNotFound
	}
	if err != nil {
		return CashEntry{}, fmt.Errorf("get cash entry: %w", err)
	}
	e, err := applyCashInput(cur, in)
	if err != nil {
		return CashEntry{}, err
	}
	if err := s.q.UpdateCashEntry(ctx, db.UpdateCashEntryParams{
		Date: e.Date, AmountCents: e.AmountCents, Description: e.Description, Notes: e.Notes,
		Now: database.FormatTimestamp(s.now()), ID: id,
	}); err != nil {
		return CashEntry{}, fmt.Errorf("update cash entry: %w", err)
	}
	return s.cashEntry(ctx, id)
}

func (s *Service) DeleteCashEntry(ctx context.Context, id int64) error {
	n, err := s.q.DeleteCashEntry(ctx, id)
	if err != nil {
		return fmt.Errorf("delete cash entry: %w", err)
	}
	if n == 0 {
		return ErrCashEntryNotFound
	}
	return nil
}

func (s *Service) cashEntry(ctx context.Context, id int64) (CashEntry, error) {
	r, err := s.q.GetCashEntry(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return CashEntry{}, ErrCashEntryNotFound
	}
	if err != nil {
		return CashEntry{}, fmt.Errorf("get cash entry: %w", err)
	}
	return cashEntryFromRow(r)
}

// TagReport is everything with one tag: its bank transactions in the chosen
// accounts and, if asked for, its cash entries.
type TagReport struct {
	Tag          Tag
	Transactions []Transaction // oldest first; hidden and removed left out
	CashEntries  []CashEntry   // empty unless cash is included
	// SpendingCents counts like the monthly report: spending flows only, with
	// refunds subtracting; income and transfers between linked accounts don't
	// count. CashCents is added on top when cash is included.
	SpendingCents int64
	CashCents     int64
	TotalCents    int64
	// Categories is each category's spending, largest first (cash not
	// included). Category is nil for uncategorized spending.
	Categories []TagCategoryTotal
}

type TagCategoryTotal struct {
	Category         *Category
	SpendingCents    int64
	TransactionCount int // spending transactions counted, refunds included
}

// TagReport builds a tag's report. accountIDs limits it to those accounts
// (nil or empty = every account).
func (s *Service) TagReport(ctx context.Context, tagID int64, accountIDs []int64, includeCash bool) (TagReport, error) {
	tag, err := s.tag(ctx, s.q, tagID)
	if err != nil {
		return TagReport{}, err
	}
	rows, err := s.q.ListTagTransactions(ctx, sql.NullInt64{Int64: tagID, Valid: true})
	if err != nil {
		return TagReport{}, fmt.Errorf("list tag transactions: %w", err)
	}
	if len(accountIDs) > 0 {
		keep := make(map[int64]bool, len(accountIDs))
		for _, id := range accountIDs {
			keep[id] = true
		}
		kept := rows[:0]
		for _, r := range rows {
			if keep[r.AccountID] {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	txns, err := convertRows(ctx, s.q, rows)
	if err != nil {
		return TagReport{}, err
	}
	rep := TagReport{Tag: tag, Transactions: txns, CashEntries: []CashEntry{}}

	byCategory := map[int64]int{} // category id (0 = none) -> index
	// Purchases count less what was paid back; a tag payback lowers the
	// categories it is split over (ForReports).
	for _, t := range ForReports(txns) {
		if t.Flow != transfers.FlowSpending {
			continue
		}
		rep.SpendingCents -= t.CountedCents()
		var key int64
		if t.Category != nil {
			key = t.Category.ID
		}
		i, ok := byCategory[key]
		if !ok {
			i = len(rep.Categories)
			byCategory[key] = i
			rep.Categories = append(rep.Categories, TagCategoryTotal{Category: t.Category})
		}
		rep.Categories[i].SpendingCents -= t.CountedCents()
		rep.Categories[i].TransactionCount++
	}
	sortCategoryTotals(rep.Categories)

	if includeCash {
		cash, err := s.q.ListCashEntries(ctx, tagID)
		if err != nil {
			return TagReport{}, fmt.Errorf("list cash entries: %w", err)
		}
		for _, r := range cash {
			e, err := cashEntryFromRow(r)
			if err != nil {
				return TagReport{}, err
			}
			rep.CashEntries = append(rep.CashEntries, e)
			rep.CashCents += e.AmountCents
		}
	}
	rep.TotalCents = rep.SpendingCents + rep.CashCents
	return rep, nil
}

// sortCategoryTotals orders by spending, largest first, then by name with
// uncategorized last, so the order is stable.
func sortCategoryTotals(c []TagCategoryTotal) {
	sort.SliceStable(c, func(i, j int) bool {
		if c[i].SpendingCents != c[j].SpendingCents {
			return c[i].SpendingCents > c[j].SpendingCents
		}
		if (c[i].Category == nil) != (c[j].Category == nil) {
			return c[j].Category == nil
		}
		if c[i].Category == nil {
			return false
		}
		return c[i].Category.Name < c[j].Category.Name
	})
}
