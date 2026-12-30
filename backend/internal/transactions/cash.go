package transactions

// Cash entries (owner decisions, 2026-11-25 and 2026-12-30, issue #62). A
// cash entry is cash spending typed in by hand, and belongs to either:
//
//   - a tag: it counts only in that tag's report (its "Cash" slice), never in
//     budgets or monthly reports;
//   - a withdrawal (a cash line): money taken out of checking or savings as
//     cash, or sent out as a Transfer Out. The line counts in reports in its
//     own category, in the withdrawal's month, and that much of the
//     withdrawal stops counting in the withdrawal's category, so the month's
//     total still matches what left the bank. A line needs a category and
//     follows the withdrawal's tag. Lines can't add up to more than the
//     withdrawal (less what was paid back); if the bank later lowers the
//     withdrawal, the lines fill it oldest first and the rest doesn't count.
//
// Like paybacks, nothing about what counts is stored: it is worked out when
// transactions are read, so lines on a withdrawal that is hidden, removed or
// no longer counts as spending simply stop counting.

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
	"personalfinance/backend/internal/transfers"
)

const maxCashDescLen = 100

// plaidCashWithdrawal is Plaid's detailed category for a cash withdrawal.
const plaidCashWithdrawal = "TRANSFER_OUT_WITHDRAWAL"

var ErrCashEntryNotFound = errors.New("cash entry not found")

// CashEntry is cash spending typed in by hand, for a tag or on a withdrawal.
type CashEntry struct {
	ID           int64
	TagID        *int64 // set on a tag's entry
	WithdrawalID *int64 // set on a cash line
	Category     *Category
	Date         string
	AmountCents  int64 // spent; always positive
	Description  string
	Notes        *string
	// AppliedCents is, on a cash line, how much of it counts in reports
	// (positive; less than AmountCents only when the withdrawal can't hold it
	// all, 0 when the withdrawal doesn't count). 0 on a tag's entry.
	AppliedCents int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// CashLine is the part of a cash line that counts, on its withdrawal.
type CashLine struct {
	EntryID     int64
	Description string
	Date        string
	Category    *Category
	Cents       int64 // positive
}

// CashEntryInput creates a cash entry (date, amount and description required;
// a category too on a withdrawal) or changes one (nil fields stay; SetNotes
// with Notes nil clears the notes, SetCategory with CategoryID nil clears the
// category).
type CashEntryInput struct {
	Date        *string
	AmountCents *int64
	Description *string
	SetNotes    bool
	Notes       *string
	SetCategory bool
	CategoryID  *int64
}

// canHoldCash: cash lines go on money out of checking or savings that counts
// as spending and is a cash withdrawal (by the bank) or a Transfer Out.
func canHoldCash(t Transaction) bool {
	if t.Flow != transfers.FlowSpending || t.AmountCents >= 0 {
		return false
	}
	if t.accountType != "checking" && t.accountType != "savings" {
		return false
	}
	if t.PlaidCategoryDetailed != nil && *t.PlaidCategoryDetailed == plaidCashWithdrawal {
		return true
	}
	return t.Category != nil && t.Category.PlaidPrimary != nil && *t.Category.PlaidPrimary == "TRANSFER_OUT"
}

// loadCash works out which cash lines count, after purchase paybacks (a
// withdrawal paid back by someone holds only what is left).
func (st *paybackState) loadCash(ctx context.Context, q *db.Queries) error {
	st.cash = map[int64][]CashLine{}
	rows, err := q.ListCashLines(ctx)
	if err != nil {
		return fmt.Errorf("list cash lines: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	var ids []int64
	for i, r := range rows {
		if i == 0 || r.WithdrawalID != rows[i-1].WithdrawalID {
			ids = append(ids, r.WithdrawalID.Int64)
		}
	}
	tr, err := q.ListTransactionsByIDs(ctx, ids)
	if err != nil {
		return fmt.Errorf("list withdrawals: %w", err)
	}
	list, err := baseRows(ctx, q, tr)
	if err != nil {
		return err
	}
	withdrawals := make(map[int64]Transaction, len(list))
	for _, t := range list {
		withdrawals[t.ID] = t
	}
	cats, err := categoryMap(ctx, q)
	if err != nil {
		return err
	}
	room := map[int64]int64{}
	for _, r := range rows {
		w, ok := withdrawals[r.WithdrawalID.Int64]
		if !ok || !w.CashWithdrawal {
			continue
		}
		left, seen := room[w.ID]
		if !seen {
			left = -(w.AmountCents + st.paid[w.ID])
		}
		a := min(r.AmountCents, left)
		if a <= 0 {
			room[w.ID] = 0
			continue
		}
		room[w.ID] = left - a
		line := CashLine{EntryID: r.ID, Description: r.Description, Date: r.Date, Cents: a}
		if c, ok := cats[r.CategoryID.Int64]; ok && r.CategoryID.Valid {
			line.Category = &c
		}
		st.cash[w.ID] = append(st.cash[w.ID], line)
	}
	return nil
}

func cashEntryFromRow(r db.CashEntry, cats map[int64]Category) (CashEntry, error) {
	e := CashEntry{
		ID: r.ID, Date: r.Date, AmountCents: r.AmountCents, Description: r.Description, Notes: strPtr(r.Notes),
	}
	if r.TagID.Valid {
		id := r.TagID.Int64
		e.TagID = &id
	}
	if r.WithdrawalID.Valid {
		id := r.WithdrawalID.Int64
		e.WithdrawalID = &id
	}
	if c, ok := cats[r.CategoryID.Int64]; ok && r.CategoryID.Valid {
		e.Category = &c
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
func applyCashInput(ctx context.Context, q *db.Queries, cur db.CashEntry, in CashEntryInput) (db.CashEntry, error) {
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
	if in.SetCategory {
		cur.CategoryID = sql.NullInt64{}
		if in.CategoryID != nil {
			cats, err := categoryMap(ctx, q)
			if err != nil {
				return cur, err
			}
			c, ok := cats[*in.CategoryID]
			if !ok {
				return cur, &ValidationError{"category_id", "is not a known category; see GET /api/v1/categories"}
			}
			if c.Kind != "expense" {
				return cur, &ValidationError{"category_id", "must be a spending (expense) category"}
			}
			cur.CategoryID = sql.NullInt64{Int64: c.ID, Valid: true}
		}
	}
	if cur.WithdrawalID.Valid && !cur.CategoryID.Valid {
		return cur, &ValidationError{"category_id", "is required on cash spending from a withdrawal"}
	}
	return cur, nil
}

func requireCashFields(in CashEntryInput) error {
	for _, f := range []struct {
		name    string
		missing bool
	}{{"date", in.Date == nil}, {"amount_cents", in.AmountCents == nil}, {"description", in.Description == nil}} {
		if f.missing {
			return &ValidationError{f.name, "is required"}
		}
	}
	return nil
}

// CreateCashEntry adds cash spending to a tag's report.
func (s *Service) CreateCashEntry(ctx context.Context, tagID int64, in CashEntryInput) (CashEntry, error) {
	if _, err := s.q.GetTag(ctx, tagID); errors.Is(err, sql.ErrNoRows) {
		return CashEntry{}, ErrTagNotFound
	} else if err != nil {
		return CashEntry{}, fmt.Errorf("get tag: %w", err)
	}
	if err := requireCashFields(in); err != nil {
		return CashEntry{}, err
	}
	e, err := applyCashInput(ctx, s.q, db.CashEntry{TagID: sql.NullInt64{Int64: tagID, Valid: true}}, in)
	if err != nil {
		return CashEntry{}, err
	}
	id, err := s.q.InsertCashEntry(ctx, db.InsertCashEntryParams{
		TagID: e.TagID, CategoryID: e.CategoryID, Date: e.Date, AmountCents: e.AmountCents,
		Description: e.Description, Notes: e.Notes, Now: database.FormatTimestamp(s.now()),
	})
	if err != nil {
		return CashEntry{}, fmt.Errorf("insert cash entry: %w", err)
	}
	return s.cashEntry(ctx, id)
}

// CreateCashLine adds cash spending to a withdrawal.
func (s *Service) CreateCashLine(ctx context.Context, withdrawalID int64, in CashEntryInput) (CashEntry, error) {
	if err := requireCashFields(in); err != nil {
		return CashEntry{}, err
	}
	if !in.SetCategory || in.CategoryID == nil {
		return CashEntry{}, &ValidationError{"category_id", "is required on cash spending from a withdrawal"}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CashEntry{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	if _, err := q.GetTransaction(ctx, withdrawalID); errors.Is(err, sql.ErrNoRows) {
		return CashEntry{}, ErrNotFound
	} else if err != nil {
		return CashEntry{}, fmt.Errorf("get transaction: %w", err)
	}
	e, err := applyCashInput(ctx, q, db.CashEntry{WithdrawalID: sql.NullInt64{Int64: withdrawalID, Valid: true}}, in)
	if err != nil {
		return CashEntry{}, err
	}
	id, err := q.InsertCashEntry(ctx, db.InsertCashEntryParams{
		WithdrawalID: e.WithdrawalID, CategoryID: e.CategoryID, Date: e.Date, AmountCents: e.AmountCents,
		Description: e.Description, Notes: e.Notes, Now: database.FormatTimestamp(s.now()),
	})
	if err != nil {
		return CashEntry{}, fmt.Errorf("insert cash entry: %w", err)
	}
	if err := checkCashLines(ctx, q, withdrawalID); err != nil {
		return CashEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return CashEntry{}, fmt.Errorf("commit: %w", err)
	}
	return s.cashEntry(ctx, id)
}

// checkCashLines checks a withdrawal's cash lines as saved inside the current
// database transaction: the withdrawal must be able to hold cash, and the
// lines must fit in it.
func checkCashLines(ctx context.Context, q *db.Queries, withdrawalID int64) error {
	row, err := q.GetTransaction(ctx, withdrawalID)
	if err != nil {
		return fmt.Errorf("get transaction: %w", err)
	}
	list, err := convertRows(ctx, q, []db.Transaction{row})
	if err != nil {
		return err
	}
	w := list[0]
	if !w.CashWithdrawal {
		return &ValidationError{"transaction", "cash spending can only be added to a cash withdrawal or a Transfer Out from checking or savings that counts as spending"}
	}
	lines, err := q.ListWithdrawalCashEntries(ctx, sql.NullInt64{Int64: withdrawalID, Valid: true})
	if err != nil {
		return fmt.Errorf("list cash lines: %w", err)
	}
	var total int64
	for _, l := range lines {
		total += l.AmountCents
	}
	if total > -(w.AmountCents + w.PaidBackCents) {
		return &ValidationError{"amount_cents", "cash spending can't add up to more than the withdrawal (less what was paid back)"}
	}
	return nil
}

// WithdrawalCash lists a withdrawal's cash lines, in the order they fill it,
// with how much of each counts.
func (s *Service) WithdrawalCash(ctx context.Context, withdrawalID int64) ([]CashEntry, error) {
	w, err := s.Get(ctx, withdrawalID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListWithdrawalCashEntries(ctx, sql.NullInt64{Int64: withdrawalID, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("list cash lines: %w", err)
	}
	cats, err := categoryMap(ctx, s.q)
	if err != nil {
		return nil, err
	}
	applied := make(map[int64]int64, len(w.CashLines))
	for _, l := range w.CashLines {
		applied[l.EntryID] = l.Cents
	}
	out := make([]CashEntry, 0, len(rows))
	for _, r := range rows {
		e, err := cashEntryFromRow(r, cats)
		if err != nil {
			return nil, err
		}
		e.AppliedCents = applied[e.ID]
		out = append(out, e)
	}
	return out, nil
}

func (s *Service) UpdateCashEntry(ctx context.Context, id int64, in CashEntryInput) (CashEntry, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CashEntry{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)

	cur, err := q.GetCashEntry(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return CashEntry{}, ErrCashEntryNotFound
	}
	if err != nil {
		return CashEntry{}, fmt.Errorf("get cash entry: %w", err)
	}
	e, err := applyCashInput(ctx, q, cur, in)
	if err != nil {
		return CashEntry{}, err
	}
	if err := q.UpdateCashEntry(ctx, db.UpdateCashEntryParams{
		Date: e.Date, AmountCents: e.AmountCents, Description: e.Description, Notes: e.Notes,
		CategoryID: e.CategoryID, Now: database.FormatTimestamp(s.now()), ID: id,
	}); err != nil {
		return CashEntry{}, fmt.Errorf("update cash entry: %w", err)
	}
	// Only a bigger amount can stop the lines fitting.
	if e.WithdrawalID.Valid && e.AmountCents > cur.AmountCents {
		if err := checkCashLines(ctx, q, e.WithdrawalID.Int64); err != nil {
			return CashEntry{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return CashEntry{}, fmt.Errorf("commit: %w", err)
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

// cashEntry reads one entry; on a cash line, with how much of it counts.
func (s *Service) cashEntry(ctx context.Context, id int64) (CashEntry, error) {
	r, err := s.q.GetCashEntry(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return CashEntry{}, ErrCashEntryNotFound
	}
	if err != nil {
		return CashEntry{}, fmt.Errorf("get cash entry: %w", err)
	}
	if r.WithdrawalID.Valid {
		lines, err := s.WithdrawalCash(ctx, r.WithdrawalID.Int64)
		if err != nil {
			return CashEntry{}, err
		}
		for _, l := range lines {
			if l.ID == id {
				return l, nil
			}
		}
	}
	cats, err := categoryMap(ctx, s.q)
	if err != nil {
		return CashEntry{}, err
	}
	return cashEntryFromRow(r, cats)
}
