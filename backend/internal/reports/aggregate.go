// Package reports computes monthly reports from transactions and their flows.
//
// Report values are positive amounts in cents: "spent 123456" means $1,234.56
// went out. (Transactions themselves keep the stored sign: negative = money
// out.) How each transaction counts is decided by its flow (package
// transfers):
//
//   - spending:          counts toward spending; refunds (positive amounts)
//     reduce it, so a category can net negative in a month. Includes money
//     sent to an unlinked card, a person, or another bank.
//   - income:            counts as income
//   - transfer_external: money received from people (always money in now, so
//     SentToPeopleCents stays 0)
//   - payback:           money received that pays back a purchase or a tag;
//     only what doesn't fit (its counted amount) is received from people
//   - transfer_internal, excluded: not counted
//
// Net savings = income - spending. Net cash flow = net savings + received from
// people - sent to people. Pending transactions count.
//
// Amounts are added up with Transaction.CountedCents: a purchase counts less
// what was paid back, and tag paybacks come as their own parts (see
// transactions.ForReports).
package reports

import (
	"sort"
	"strings"

	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

type Totals struct {
	IncomeCents             int64
	SpendingCents           int64
	SentToPeopleCents       int64
	ReceivedFromPeopleCents int64
}

func (t Totals) NetSavingsCents() int64 { return t.IncomeCents - t.SpendingCents }

func (t Totals) NetCashFlowCents() int64 {
	return t.NetSavingsCents() + t.ReceivedFromPeopleCents - t.SentToPeopleCents
}

// Summarize totals transactions by flow.
func Summarize(txns []transactions.Transaction) Totals {
	var t Totals
	for _, x := range txns {
		switch x.Flow {
		case transfers.FlowSpending:
			t.SpendingCents -= x.CountedCents()
		case transfers.FlowIncome:
			t.IncomeCents += x.CountedCents()
		case transfers.FlowTransferExternal, transfers.FlowPayback:
			if c := x.CountedCents(); c < 0 {
				t.SentToPeopleCents -= c
			} else {
				t.ReceivedFromPeopleCents += c
			}
		}
	}
	return t
}

// CategoryTotal is net spending (or income) in one category. Category is nil
// for transactions without one.
type CategoryTotal struct {
	Category         *transactions.Category
	AmountCents      int64
	TransactionCount int
}

// SpendingByCategory returns net spending per category, largest first.
func SpendingByCategory(txns []transactions.Transaction) []CategoryTotal {
	return byCategory(txns, transfers.FlowSpending, -1)
}

// IncomeByCategory returns income per category, largest first.
func IncomeByCategory(txns []transactions.Transaction) []CategoryTotal {
	return byCategory(txns, transfers.FlowIncome, 1)
}

func byCategory(txns []transactions.Transaction, flow string, sign int64) []CategoryTotal {
	idx := map[int64]int{} // category id (0 = none) -> position in out
	var out []CategoryTotal
	for _, x := range txns {
		if x.Flow != flow {
			continue
		}
		var id int64
		if x.Category != nil {
			id = x.Category.ID
		}
		i, ok := idx[id]
		if !ok {
			i = len(out)
			idx[id] = i
			out = append(out, CategoryTotal{Category: x.Category})
		}
		out[i].AmountCents += sign * x.CountedCents()
		out[i].TransactionCount++
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AmountCents != out[j].AmountCents {
			return out[i].AmountCents > out[j].AmountCents
		}
		return categoryName(out[i].Category) < categoryName(out[j].Category)
	})
	return out
}

func categoryName(c *transactions.Category) string {
	if c == nil {
		return "￿" // uncategorized sorts last among ties
	}
	return strings.ToLower(c.Name)
}

// AccountTotal is spending and income booked on one account. Card purchases
// count on the card.
type AccountTotal struct {
	AccountID     int64
	SpendingCents int64
	IncomeCents   int64
}

// ByAccount returns totals for accounts with any spending or income, by
// spending (largest first), then income, then id.
func ByAccount(txns []transactions.Transaction) []AccountTotal {
	idx := map[int64]int{}
	var out []AccountTotal
	for _, x := range txns {
		if x.Flow != transfers.FlowSpending && x.Flow != transfers.FlowIncome {
			continue
		}
		i, ok := idx[x.AccountID]
		if !ok {
			i = len(out)
			idx[x.AccountID] = i
			out = append(out, AccountTotal{AccountID: x.AccountID})
		}
		if x.Flow == transfers.FlowSpending {
			out[i].SpendingCents -= x.CountedCents()
		} else {
			out[i].IncomeCents += x.CountedCents()
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.SpendingCents != b.SpendingCents {
			return a.SpendingCents > b.SpendingCents
		}
		if a.IncomeCents != b.IncomeCents {
			return a.IncomeCents > b.IncomeCents
		}
		return a.AccountID < b.AccountID
	})
	return out
}

// MerchantTotal is net spending at one merchant. Name is the most recent
// transaction's display name.
type MerchantTotal struct {
	Name             string
	SpendingCents    int64
	TransactionCount int
}

// TopMerchants returns the n merchants with the most net spending. Merchants
// are grouped like merchant rules (same merchant name, or cleaned bank
// description); merchants with net zero or negative spending are left out.
func TopMerchants(txns []transactions.Transaction, n int) []MerchantTotal {
	type acc struct {
		MerchantTotal
		latest string // date of the transaction Name came from
	}
	idx := map[string]int{}
	var all []acc
	for _, x := range txns {
		if x.Flow != transfers.FlowSpending {
			continue
		}
		key := x.MerchantKey
		if key == "" {
			key = "name:" + strings.ToLower(x.Name)
		}
		i, ok := idx[key]
		if !ok {
			i = len(all)
			idx[key] = i
			all = append(all, acc{})
		}
		a := &all[i]
		a.SpendingCents -= x.CountedCents()
		a.TransactionCount++
		if x.Date >= a.latest {
			a.Name, a.latest = x.Name, x.Date
		}
	}
	out := make([]MerchantTotal, 0, len(all))
	for _, a := range all {
		if a.SpendingCents > 0 {
			out = append(out, a.MerchantTotal)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SpendingCents != out[j].SpendingCents {
			return out[i].SpendingCents > out[j].SpendingCents
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}
