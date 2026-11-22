// Package recurring finds money that repeats: transactions from the same
// merchant at a steady cadence (weekly, every two weeks, or monthly). The
// budget builder uses it for recurring deposits (paychecks); recurring
// payments will use it for bills. It is our own detection, not Plaid's
// recurring-transactions product.
package recurring

import (
	"sort"
	"time"

	"personalfinance/backend/internal/transactions"
)

// Cadences a series can have.
const (
	Weekly   = "weekly"
	Biweekly = "biweekly" // also catches twice-a-month pay (15th and last day)
	Monthly  = "monthly"
)

// MinOccurrences is how many separate days a merchant must appear on before it
// can count as recurring.
const MinOccurrences = 3

// Series is one recurring stream of money.
type Series struct {
	// Key groups the transactions (the merchant key from package rules).
	Key string
	// Name is the latest transaction's display name.
	Name    string
	Cadence string
	// Occurrences counts days with a transaction (same-day ones are combined).
	Occurrences int
	// TypicalCents is the median amount per occurrence, always positive.
	TypicalCents int64
	// MonthlyCents is TypicalCents at the cadence's pace per month, e.g. a
	// biweekly $2,000 paycheck is $4,333.33 a month.
	MonthlyCents int64
	FirstDate    string
	LastDate     string
}

type cadence struct {
	name     string
	min, max int   // days between occurrences
	perYear  int64 // occurrences a year
}

var cadences = []cadence{
	{Weekly, 5, 9, 52},
	{Biweekly, 12, 17, 26},
	{Monthly, 26, 35, 12},
}

type occurrence struct {
	date  time.Time
	cents int64
	name  string
}

// Detect returns the recurring series among txns that count as flow
// (transfers.Flow*) and move money in the given direction (in: positive
// amounts, else negative), largest monthly amount first. A series must still
// be going: its last occurrence is no more than one and a half intervals (plus
// a week of slack) before today.
func Detect(txns []transactions.Transaction, flow string, in bool, today time.Time) []Series {
	byKey := map[string][]occurrence{}
	for _, t := range txns {
		if t.Flow != flow || t.MerchantKey == "" || (t.AmountCents > 0) != in || t.AmountCents == 0 {
			continue
		}
		d, err := time.Parse("2006-01-02", t.Date)
		if err != nil {
			continue
		}
		cents := t.AmountCents
		if cents < 0 {
			cents = -cents
		}
		byKey[t.MerchantKey] = append(byKey[t.MerchantKey], occurrence{d, cents, t.Name})
	}

	var out []Series
	for key, occ := range byKey {
		if s, ok := series(key, occ, today); ok {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MonthlyCents != out[j].MonthlyCents {
			return out[i].MonthlyCents > out[j].MonthlyCents
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func series(key string, occ []occurrence, today time.Time) (Series, bool) {
	sort.Slice(occ, func(i, j int) bool { return occ[i].date.Before(occ[j].date) })
	// Combine same-day transactions (a paycheck split across two deposits).
	days := occ[:0:0]
	for _, o := range occ {
		if n := len(days); n > 0 && days[n-1].date.Equal(o.date) {
			days[n-1].cents += o.cents
			days[n-1].name = o.name
			continue
		}
		days = append(days, o)
	}
	if len(days) < MinOccurrences {
		return Series{}, false
	}

	gaps := make([]int, 0, len(days)-1)
	for i := 1; i < len(days); i++ {
		gaps = append(gaps, int(days[i].date.Sub(days[i-1].date).Hours()/24))
	}
	c, ok := cadenceOf(gaps)
	if !ok {
		return Series{}, false
	}
	last := days[len(days)-1]
	typicalGap := (c.min + c.max) / 2
	if int(today.Sub(last.date).Hours()/24) > typicalGap*3/2+7 {
		return Series{}, false // stopped
	}

	amounts := make([]int64, len(days))
	for i, d := range days {
		amounts[i] = d.cents
	}
	typical := median(amounts)
	return Series{
		Key:          key,
		Name:         last.name,
		Cadence:      c.name,
		Occurrences:  len(days),
		TypicalCents: typical,
		MonthlyCents: (typical*c.perYear + 6) / 12, // rounded to the nearest cent
		FirstDate:    days[0].date.Format("2006-01-02"),
		LastDate:     last.date.Format("2006-01-02"),
	}, true
}

// cadenceOf is the cadence the median gap falls in, provided at least half of
// all gaps fall in it too (so one or two odd dates don't break a series, but a
// scattered merchant isn't called recurring).
func cadenceOf(gaps []int) (cadence, bool) {
	sorted := append([]int(nil), gaps...)
	sort.Ints(sorted)
	mid := sorted[len(sorted)/2]
	for _, c := range cadences {
		if mid < c.min || mid > c.max {
			continue
		}
		in := 0
		for _, g := range gaps {
			if g >= c.min && g <= c.max {
				in++
			}
		}
		return c, in*2 >= len(gaps)
	}
	return cadence{}, false
}

func median(v []int64) int64 {
	s := append([]int64(nil), v...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
