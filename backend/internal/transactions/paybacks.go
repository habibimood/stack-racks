package transactions

// Paybacks (owner decisions, 2026-12-30, issue #62). Money received from a
// person (flow transfer_external, e.g. a Zelle) can be marked as paying back:
//
//   - one purchase (payback_for_id): it lowers that purchase's spending, in the
//     purchase's own month and category. Several paybacks can go to one
//     purchase; they fill it oldest first, and whatever doesn't fit stays
//     received money.
//   - its own tag (payback_tag): it lowers the tag's spending, split over the
//     tag's categories in proportion to what was spent in each, in the
//     payback's own month. It can't take the tag below zero; the rest stays
//     received money.
//
// Nothing about the result is stored: it is worked out every time
// transactions are read, so a payback whose purchase is later hidden or
// removed (or whose money is recategorized) simply stops applying.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/bits"
	"sort"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/transfers"
)

// Payback describes money received that the owner marked as a payback.
type Payback struct {
	// For is the purchase it pays back; nil for a tag payback.
	For *PaybackTarget
	// Tag: it pays back the transaction's tag.
	Tag bool
	// AppliedCents is how much of the money pays something back (positive);
	// the rest of the amount still counts as received from people. 0 when the
	// payback doesn't apply (e.g. the purchase was hidden).
	AppliedCents int64
	// Parts splits a tag payback's AppliedCents over the tag's categories.
	Parts []PaybackPart
}

type PaybackTarget struct {
	ID          int64
	Name        string
	Date        string
	AmountCents int64
}

type PaybackPart struct {
	Category *Category // nil for uncategorized spending
	Cents    int64     // positive
}

type paybackState struct {
	paid    map[int64]int64      // purchase id -> paid back (positive)
	byMoney map[int64]*Payback   // id of the money received -> its payback
	cash    map[int64][]CashLine // withdrawal id -> its cash lines that count (cash.go)
}

// canPayBack: only money received from people can be a payback.
func canPayBack(t Transaction) bool {
	return t.Flow == transfers.FlowTransferExternal && t.AmountCents > 0
}

// canBePaidBack: only spending (money out) can be paid back.
func canBePaidBack(t Transaction) bool {
	return t.Flow == transfers.FlowSpending && t.AmountCents < 0
}

func loadPaybacks(ctx context.Context, q *db.Queries) (paybackState, error) {
	st := paybackState{paid: map[int64]int64{}, byMoney: map[int64]*Payback{}, cash: map[int64][]CashLine{}}
	rows, err := q.ListPaybacks(ctx)
	if err != nil {
		return st, fmt.Errorf("list paybacks: %w", err)
	}
	if len(rows) == 0 {
		return st, st.loadCash(ctx, q)
	}
	money, err := baseRows(ctx, q, rows) // oldest first
	if err != nil {
		return st, err
	}

	var targetIDs []int64
	for _, m := range money {
		if m.paybackForID != nil {
			targetIDs = append(targetIDs, *m.paybackForID)
		}
	}
	targets := map[int64]Transaction{}
	if len(targetIDs) > 0 {
		tr, err := q.ListTransactionsByIDs(ctx, targetIDs)
		if err != nil {
			return st, fmt.Errorf("list payback purchases: %w", err)
		}
		list, err := baseRows(ctx, q, tr)
		if err != nil {
			return st, err
		}
		for _, t := range list {
			targets[t.ID] = t
		}
	}

	// Purchases first: a tag's spending is counted after its purchases'
	// paybacks.
	var tagOrder []int64
	byTag := map[int64][]*Payback{}
	byTagMoney := map[int64][]Transaction{}
	for _, m := range money {
		pb := &Payback{}
		st.byMoney[m.ID] = pb
		switch {
		case m.paybackForID != nil:
			p, ok := targets[*m.paybackForID]
			if !ok {
				continue
			}
			pb.For = &PaybackTarget{ID: p.ID, Name: p.Name, Date: p.Date, AmountCents: p.AmountCents}
			if !canPayBack(m) || !canBePaidBack(p) {
				continue
			}
			if a := min(m.AmountCents, -p.AmountCents-st.paid[p.ID]); a > 0 {
				st.paid[p.ID] += a
				pb.AppliedCents = a
			}
		case m.paybackTag:
			pb.Tag = true
			if m.Tag == nil || !canPayBack(m) {
				continue
			}
			id := m.Tag.ID
			if _, ok := byTag[id]; !ok {
				tagOrder = append(tagOrder, id)
			}
			byTag[id] = append(byTag[id], pb)
			byTagMoney[id] = append(byTagMoney[id], m)
		}
	}

	// Cash lines fill what purchase paybacks leave of a withdrawal, and a
	// tag's spending is split over the lines' categories.
	if err := st.loadCash(ctx, q); err != nil {
		return st, err
	}
	for _, tagID := range tagOrder {
		tr, err := q.ListTagTransactions(ctx, sql.NullInt64{Int64: tagID, Valid: true})
		if err != nil {
			return st, fmt.Errorf("list tag transactions: %w", err)
		}
		list, err := baseRows(ctx, q, tr)
		if err != nil {
			return st, err
		}
		weights, total := tagSpending(list, st)
		remaining := max(total, 0)
		for i, pb := range byTag[tagID] {
			a := min(byTagMoney[tagID][i].AmountCents, remaining)
			if a <= 0 {
				continue
			}
			remaining -= a
			pb.AppliedCents = a
			pb.Parts = splitCents(a, weights)
		}
	}
	return st, nil
}

// tagSpending is a tag's net spending per category (after purchase paybacks,
// with cash lines in their own categories), in order of first appearance,
// keeping the categories with positive net spending, plus the net total over
// every category.
func tagSpending(list []Transaction, st paybackState) ([]PaybackPart, int64) {
	idx := map[int64]int{}
	var all []PaybackPart
	var total int64
	add := func(c *Category, spent int64) {
		var key int64
		if c != nil {
			key = c.ID
		}
		i, ok := idx[key]
		if !ok {
			i = len(all)
			idx[key] = i
			all = append(all, PaybackPart{Category: c})
		}
		all[i].Cents += spent
		total += spent
	}
	for _, t := range list {
		if t.Flow != transfers.FlowSpending {
			continue
		}
		spent := -(t.AmountCents + st.paid[t.ID])
		for _, l := range st.cash[t.ID] {
			add(l.Category, l.Cents)
			spent -= l.Cents
		}
		add(t.Category, spent)
	}
	weights := all[:0]
	for _, w := range all {
		if w.Cents > 0 {
			weights = append(weights, w)
		}
	}
	return weights, total
}

// splitCents splits amount (0 < amount <= the weights' sum) in proportion to
// the weights. Each share is rounded down, then the cents left over go to the
// largest remainders (earlier weights win ties), so the shares add up exactly.
func splitCents(amount int64, weights []PaybackPart) []PaybackPart {
	var sum uint64
	for _, w := range weights {
		sum += uint64(w.Cents)
	}
	out := make([]PaybackPart, len(weights))
	rems := make([]uint64, len(weights))
	var given int64
	for i, w := range weights {
		// amount*w/sum without overflow: amount <= sum, so the quotient fits.
		hi, lo := bits.Mul64(uint64(amount), uint64(w.Cents))
		q, r := bits.Div64(hi, lo, sum)
		out[i] = PaybackPart{Category: w.Category, Cents: int64(q)}
		rems[i] = r
		given += int64(q)
	}
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return rems[order[a]] > rems[order[b]] })
	for k := 0; given < amount; k++ {
		out[order[k%len(order)]].Cents++
		given++
	}
	kept := out[:0]
	for _, p := range out {
		if p.Cents > 0 {
			kept = append(kept, p)
		}
	}
	return kept
}

func (st paybackState) apply(txns []Transaction) {
	for i := range txns {
		t := &txns[i]
		if paid := st.paid[t.ID]; paid > 0 && canBePaidBack(*t) {
			t.PaidBackCents = paid
		}
		if lines := st.cash[t.ID]; len(lines) > 0 && t.CashWithdrawal {
			t.CashLines = lines
			for _, l := range lines {
				t.CashLinesCents += l.Cents
			}
		}
		pb, ok := st.byMoney[t.ID]
		if !ok || (pb.For == nil && !(pb.Tag && t.Tag != nil)) {
			continue
		}
		c := *pb
		t.Payback = &c
		if c.AppliedCents > 0 {
			t.Flow = transfers.FlowPayback
		}
	}
}

// ForReports returns txns with every tag payback followed by one copy per
// category it lowers (PaybackPart, flow spending, the part's category and
// share), and every withdrawal with cash lines followed by one copy per line
// (CashLine, the line's category, description and amount), so report code can
// add up spending by category without knowing about paybacks or cash. Use
// CountedCents, not AmountCents, when adding up.
func ForReports(txns []Transaction) []Transaction {
	out := make([]Transaction, 0, len(txns))
	for _, t := range txns {
		out = append(out, t)
		if t.Flow == transfers.FlowSpending {
			for _, l := range t.CashLines {
				c := t
				c.Category = l.Category
				c.Name = l.Description
				c.CashLine = &l
				c.PartCents = -l.Cents
				c.CashLines, c.CashLinesCents, c.PaidBackCents = nil, 0, 0
				out = append(out, c)
			}
		}
		if t.Payback == nil || t.Flow != transfers.FlowPayback {
			continue
		}
		for _, p := range t.Payback.Parts {
			c := t
			c.Flow = transfers.FlowSpending
			c.Category = p.Category
			c.PaybackPart = true
			c.PartCents = p.Cents
			out = append(out, c)
		}
	}
	return out
}

// Counted is Range ready for reports: paybacks applied and tag paybacks split
// into their categories (see ForReports).
func (s *Service) Counted(ctx context.Context, from, to string) ([]Transaction, error) {
	txns, err := s.Range(ctx, from, to)
	if err != nil {
		return nil, err
	}
	return ForReports(txns), nil
}

// PaybackChoice is a payback edit: Set with For = nil and Tag false clears it.
type PaybackChoice struct {
	SetFor bool
	For    *int64
	Tag    *bool
}

// resolvePayback returns the new payback fields for row.
func resolvePayback(row db.Transaction, in PaybackChoice) (sql.NullInt64, int64, error) {
	forID, tag := row.PaybackForID, row.PaybackTag
	if in.SetFor && in.For != nil && in.Tag != nil && *in.Tag {
		return forID, tag, &ValidationError{"payback_for_id", "cannot be set together with payback_tag true; a payback is for a purchase or for the tag"}
	}
	if in.SetFor {
		forID = sql.NullInt64{}
		if in.For != nil {
			if *in.For == row.ID {
				return forID, tag, &ValidationError{"payback_for_id", "cannot be the transaction itself"}
			}
			forID = sql.NullInt64{Int64: *in.For, Valid: true}
			tag = 0
		}
	}
	if in.Tag != nil {
		tag = boolInt(*in.Tag)
		if *in.Tag {
			forID = sql.NullInt64{}
		}
	}
	return forID, tag, nil
}

// checkPayback validates the payback fields of transaction id as saved inside
// the current database transaction (so a category or tag changed in the same
// edit is taken into account).
func checkPayback(ctx context.Context, q *db.Queries, id int64) error {
	row, err := q.GetTransaction(ctx, id)
	if err != nil {
		return fmt.Errorf("get transaction: %w", err)
	}
	if !row.PaybackForID.Valid && row.PaybackTag == 0 {
		return nil
	}
	list, err := baseRows(ctx, q, []db.Transaction{row})
	if err != nil {
		return err
	}
	field := "payback_for_id"
	if row.PaybackTag == 1 {
		field = "payback_tag"
	}
	if !canPayBack(list[0]) {
		return &ValidationError{field, "only money received from people (an unpaired transfer in, e.g. a Zelle) can be a payback"}
	}
	if row.PaybackTag == 1 {
		if !row.TagID.Valid {
			return &ValidationError{"payback_tag", "requires a tag on the transaction"}
		}
		return nil
	}
	target, err := q.GetTransaction(ctx, row.PaybackForID.Int64)
	if errors.Is(err, sql.ErrNoRows) {
		return &ValidationError{"payback_for_id", "no such transaction"}
	}
	if err != nil {
		return fmt.Errorf("get payback purchase: %w", err)
	}
	tl, err := baseRows(ctx, q, []db.Transaction{target})
	if err != nil {
		return err
	}
	if !canBePaidBack(tl[0]) {
		return &ValidationError{"payback_for_id", "must be a purchase that counts as spending"}
	}
	return nil
}

// Payback targets offered for money received: purchases from a year before it
// to 60 days after, newest first.
const (
	PaybackTargetDaysBefore = 365
	PaybackTargetDaysAfter  = 60
	MaxPaybackTargets       = 300
)

// PaybackTargetOption is a purchase a payback can be for. RemainingCents is
// what isn't paid back yet by other paybacks (positive).
type PaybackTargetOption struct {
	Transaction    Transaction
	RemainingCents int64
}

// PaybackTargets lists the purchases the money received in transaction id can
// pay back, newest first.
func (s *Service) PaybackTargets(ctx context.Context, id int64) ([]PaybackTargetOption, error) {
	money, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !canPayBack(money) && money.Flow != transfers.FlowPayback {
		return nil, &ValidationError{"transaction", "only money received from people (an unpaired transfer in, e.g. a Zelle) can be a payback"}
	}
	d, err := time.Parse(database.DateLayout, money.Date)
	if err != nil {
		return nil, fmt.Errorf("parse date: %w", err)
	}
	rows, err := s.q.ListPaybackTargetCandidates(ctx, db.ListPaybackTargetCandidatesParams{
		FromDate: d.AddDate(0, 0, -PaybackTargetDaysBefore).Format(database.DateLayout),
		ToDate:   d.AddDate(0, 0, PaybackTargetDaysAfter).Format(database.DateLayout),
		RowLimit: 4 * MaxPaybackTargets,
	})
	if err != nil {
		return nil, fmt.Errorf("list payback purchases: %w", err)
	}
	list, err := convertRows(ctx, s.q, rows)
	if err != nil {
		return nil, err
	}
	// This money's own share doesn't count against what's left.
	var own int64
	var ownFor int64
	if money.Payback != nil && money.Payback.For != nil {
		own, ownFor = money.Payback.AppliedCents, money.Payback.For.ID
	}
	out := []PaybackTargetOption{}
	for _, t := range list {
		if t.Flow != transfers.FlowSpending || t.AmountCents >= 0 {
			continue
		}
		rem := -t.AmountCents - t.PaidBackCents
		if t.ID == ownFor {
			rem += own
		}
		out = append(out, PaybackTargetOption{Transaction: t, RemainingCents: rem})
		if len(out) == MaxPaybackTargets {
			break
		}
	}
	return out, nil
}
