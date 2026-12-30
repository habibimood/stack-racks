// Package transfers keeps money moving between the owner's own linked
// accounts out of spending and income (CLAUDE.md rule 7). Money that leaves for
// an account that is not linked (a card payment to an unlinked card, a Zelle
// to a person) is spending, so spending matches what left the bank.
//
// Reconcile pairs the two sides of an internal transfer (checking -$500 and
// credit card +$500, a few days apart). Flow then decides how any single
// transaction counts in reports. Both live in Go so every client and every
// report agree.
package transfers

import (
	"context"
	"fmt"
	"sort"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
)

// MatchWindowDays is how far apart the two sides of a transfer may be dated.
const MatchWindowDays = 5

// Category kinds (categories.kind).
const (
	KindExpense  = "expense"
	KindIncome   = "income"
	KindTransfer = "transfer"
)

// loanPaymentsPrimary is the one expense category that can still be paired:
// a car or mortgage payment from checking is spending, but the matching
// credit on the loan account must not count again (as a refund).
const loanPaymentsPrimary = "LOAN_PAYMENTS"

// creditCardPaymentDetailed identifies the Credit Card Payment category.
const creditCardPaymentDetailed = "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT"

type candidate struct {
	id, accountID int64
	date          time.Time
	amount        int64
	liability     bool
	transfer      bool // category kind is transfer (else a loan payment)
	eligible      bool // posted, not removed, transfer or loan-payment category
	match         int64
}

// Reconcile re-checks every existing pair, unpairs any that no longer qualify
// (removed, recategorized, amount or date changed), and pairs new transfers.
// q must be bound to the caller's database transaction. Matching is
// deterministic: oldest outflow first, closest-dated inflow, lowest id.
func Reconcile(ctx context.Context, q *db.Queries, now string) error {
	rows, err := q.ListTransferCandidates(ctx)
	if err != nil {
		return fmt.Errorf("transfers: list candidates: %w", err)
	}
	byID := make(map[int64]*candidate, len(rows))
	list := make([]*candidate, 0, len(rows))
	for _, r := range rows {
		d, err := time.Parse(database.DateLayout, r.Date)
		if err != nil {
			return fmt.Errorf("transfers: transaction %d has a bad date", r.ID)
		}
		c := &candidate{
			id:        r.ID,
			accountID: r.AccountID,
			date:      d,
			amount:    r.AmountCents,
			liability: isLiability(r.AccountType),
			transfer:  r.CategoryKind.String == KindTransfer,
			eligible: !r.RemovedAt.Valid && r.Pending == 0 &&
				(r.CategoryKind.String == KindTransfer || r.CategoryPlaidPrimary.String == loanPaymentsPrimary),
		}
		if r.TransferMatchID.Valid {
			c.match = r.TransferMatchID.Int64
		}
		byID[c.id] = c
		list = append(list, c)
	}

	set := func(id, match int64) error {
		p := db.SetTransferMatchParams{Now: now, ID: id}
		if match != 0 {
			p.TransferMatchID.Int64, p.TransferMatchID.Valid = match, true
		}
		if err := q.SetTransferMatch(ctx, p); err != nil {
			return fmt.Errorf("transfers: set match: %w", err)
		}
		return nil
	}

	// 1. Drop pairs that no longer qualify.
	for _, c := range list {
		if c.match == 0 {
			continue
		}
		other := byID[c.match]
		if other != nil && other.match == c.id && pairable(c, other) {
			continue
		}
		c.match = 0
		if err := set(c.id, 0); err != nil {
			return err
		}
		if other != nil && other.match == c.id {
			other.match = 0
			if err := set(other.id, 0); err != nil {
				return err
			}
		}
	}

	// 2. Pair what is left.
	var outs, ins []*candidate
	for _, c := range list {
		if c.match != 0 || !c.eligible {
			continue
		}
		if c.amount < 0 {
			outs = append(outs, c)
		} else if c.amount > 0 {
			ins = append(ins, c)
		}
	}
	sort.SliceStable(outs, func(i, j int) bool {
		if !outs[i].date.Equal(outs[j].date) {
			return outs[i].date.Before(outs[j].date)
		}
		return outs[i].id < outs[j].id
	})
	for _, out := range outs {
		var best *candidate
		var bestGap time.Duration
		for _, in := range ins {
			if in.match != 0 || !pairable(out, in) {
				continue
			}
			gap := absDur(in.date.Sub(out.date))
			if best == nil || gap < bestGap || (gap == bestGap && in.id < best.id) {
				best, bestGap = in, gap
			}
		}
		if best == nil {
			continue
		}
		out.match, best.match = best.id, out.id
		if err := set(out.id, best.id); err != nil {
			return err
		}
		if err := set(best.id, out.id); err != nil {
			return err
		}
	}
	return nil
}

// pairable reports whether a and b can be the two sides of one transfer.
func pairable(a, b *candidate) bool {
	if !a.eligible || !b.eligible || a.accountID == b.accountID || a.amount == 0 || a.amount != -b.amount {
		return false
	}
	if absDur(a.date.Sub(b.date)) > MatchWindowDays*24*time.Hour {
		return false
	}
	if a.transfer && b.transfer {
		return true
	}
	// A loan payment pairs only with the credit landing on a loan or card
	// account, so an unrelated incoming transfer is never swallowed.
	in := a
	if b.amount > 0 {
		in = b
	}
	return in.liability
}

// Flows: how a transaction counts in reports.
const (
	// FlowSpending counts toward spending. Positive amounts (refunds) offset it.
	FlowSpending = "spending"
	// FlowIncome counts as income.
	FlowIncome = "income"
	// FlowTransferInternal is money between the owner's own linked accounts
	// (including paired credit-card payments). Not counted anywhere.
	FlowTransferInternal = "transfer_internal"
	// FlowTransferExternal is money received from other people or unlinked
	// accounts (e.g. an incoming Zelle). Not income, but counted in net cash
	// flow. Money sent out the same way is spending (owner decision,
	// 2026-11-20), so this flow is only ever money in.
	FlowTransferExternal = "transfer_external"
	// FlowPayback is money received from a person that pays back a purchase
	// or a tag (package transactions, paybacks.go). The part that pays
	// something back lowers that spending instead; any rest still counts as
	// received from people. Never returned by Flow: paybacks are applied
	// afterwards, on top of FlowTransferExternal.
	FlowPayback = "payback"
	// FlowExcluded is hidden by the user or removed by the bank.
	FlowExcluded = "excluded"
)

// FlowInput is what Flow needs to know about one transaction.
type FlowInput struct {
	AmountCents int64 // negative = money out
	Hidden      bool
	Removed     bool
	Matched     bool // has a transfer_match_id
	// MatchAccountType is the account type of the other side when Matched.
	MatchAccountType string
	// CategoryKind is the effective category's kind; "" when uncategorized
	// (treated as expense).
	CategoryKind string
	// CategoryPlaidDetailed is the effective category's plaid_detailed value.
	CategoryPlaidDetailed string
	AccountType           string
}

// Flow classifies one transaction for reporting.
func Flow(in FlowInput) string {
	liability := isLiability(in.AccountType)
	switch {
	case in.Removed || in.Hidden:
		return FlowExcluded
	case in.Matched:
		// The paying side of a loan payment (car, mortgage) is spending, by
		// owner decision; the credit on the loan account and both sides of a
		// plain transfer or card payment are not.
		if in.AmountCents < 0 && (in.CategoryKind != KindTransfer || in.MatchAccountType == "loan") {
			return FlowSpending
		}
		return FlowTransferInternal
	}
	switch in.CategoryKind {
	case KindTransfer:
		// Unpaired: the other side is in an account that is not linked.
		switch {
		case liability:
			// Money into or out of a card or loan is the owner's own; the
			// card's purchases are the spending.
			return FlowTransferInternal
		case in.AmountCents < 0:
			// Left for an unlinked card, a person, or another bank: spending,
			// as the bank app shows it. Linking the other account pairs the
			// two sides and turns this back into an internal transfer.
			return FlowSpending
		case in.CategoryPlaidDetailed == creditCardPaymentDetailed:
			return FlowTransferInternal
		}
		return FlowTransferExternal
	case KindIncome:
		if liability {
			return FlowTransferInternal // money into a card or loan is never income
		}
		return FlowIncome
	default:
		// A credit on a loan account is a payment, not a refund.
		if in.AmountCents > 0 && in.AccountType == "loan" {
			return FlowTransferInternal
		}
		return FlowSpending
	}
}

func isLiability(accountType string) bool {
	return accountType == "credit_card" || accountType == "loan"
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
