// Package recurring finds money that repeats: transactions from the same
// merchant at a steady cadence. The budget builder uses it for recurring
// deposits (paychecks, weekly to monthly); recurring payments use it for bills,
// which can also be quarterly, twice a year, or yearly. It is our own
// detection, not Plaid's recurring-transactions product.
package recurring

import (
	"sort"
	"time"

	"personalfinance/backend/internal/transactions"
	"personalfinance/backend/internal/transfers"
)

// Cadences a series can have.
const (
	Weekly     = "weekly"
	Biweekly   = "biweekly" // also catches twice-a-month pay (15th and last day)
	Monthly    = "monthly"
	Quarterly  = "quarterly"
	Semiannual = "semiannual"
	Yearly     = "yearly"
)

// MinOccurrences is how many separate days a merchant must appear on before it
// can count as recurring. Yearly series need only MinYearlyOccurrences, since
// the bank history (730 days) holds at most two or three of them.
const (
	MinOccurrences       = 3
	MinYearlyOccurrences = 2
)

// VariesPercent: a series varies when any payment is more than this far from
// the typical amount.
const VariesPercent = 10

// Payment is one day's money in a series (same-day transactions combined).
type Payment struct {
	Date  string
	Cents int64 // always positive
}

// Series is one recurring stream of money.
type Series struct {
	// Key groups the transactions (the merchant key from package rules).
	Key string
	// Name is the latest transaction's display name.
	Name string
	// Category is the latest transaction's category (nil if none).
	Category *transactions.Category
	Cadence  string
	// Occurrences counts days with a transaction (same-day ones are combined).
	Occurrences int
	// TypicalCents is the median amount per occurrence, always positive.
	TypicalCents int64
	// Varies is set when a payment is more than VariesPercent off TypicalCents.
	Varies bool
	// MonthlyCents is TypicalCents at the cadence's pace per month, e.g. a
	// biweekly $2,000 paycheck is $4,333.33 a month.
	MonthlyCents int64
	// YearlyCents is TypicalCents times occurrences a year.
	YearlyCents int64
	FirstDate   string
	LastDate    string
	// Payments are the occurrences, oldest first.
	Payments []Payment

	step cadence
	last time.Time
}

type cadence struct {
	name     string
	min, max int   // days between occurrences
	perYear  int64 // occurrences a year
	minOcc   int
	// Either days or months is the step from one occurrence to the next.
	days, months int
}

var (
	weekly     = cadence{Weekly, 5, 9, 52, MinOccurrences, 7, 0}
	biweekly   = cadence{Biweekly, 12, 17, 26, MinOccurrences, 14, 0}
	monthly    = cadence{Monthly, 26, 35, 12, MinOccurrences, 0, 1}
	quarterly  = cadence{Quarterly, 80, 100, 4, MinOccurrences, 0, 3}
	semiannual = cadence{Semiannual, 170, 195, 2, MinOccurrences, 0, 6}
	yearly     = cadence{Yearly, 350, 380, 1, MinYearlyOccurrences, 0, 12}
)

var (
	shortCadences = []cadence{weekly, biweekly, monthly}
	allCadences   = []cadence{weekly, biweekly, monthly, quarterly, semiannual, yearly}
)

type occurrence struct {
	date  time.Time
	cents int64
	name  string
	cat   *transactions.Category
}

// Detect returns the weekly-to-monthly series among txns that count as flow
// (transfers.Flow*) and move money in the given direction (in: positive
// amounts, else negative), largest monthly amount first. A series must still
// be going: its last occurrence is no more than one and a half intervals (plus
// a week of slack) before today.
func Detect(txns []transactions.Transaction, flow string, in bool, today time.Time) []Series {
	return detect(txns, flow, in, today, shortCadences)
}

// Payments returns recurring spending (bills and subscriptions) at any cadence,
// weekly to yearly, largest monthly amount first.
func Payments(txns []transactions.Transaction, today time.Time) []Series {
	return detect(txns, transfers.FlowSpending, false, today, allCadences)
}

func detect(txns []transactions.Transaction, flow string, in bool, today time.Time, cads []cadence) []Series {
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
		byKey[t.MerchantKey] = append(byKey[t.MerchantKey], occurrence{d, cents, t.Name, t.Category})
	}

	var out []Series
	for key, occ := range byKey {
		if s, ok := series(key, occ, today, cads); ok {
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

func series(key string, occ []occurrence, today time.Time, cads []cadence) (Series, bool) {
	sort.SliceStable(occ, func(i, j int) bool { return occ[i].date.Before(occ[j].date) })
	// Combine same-day transactions (a paycheck split across two deposits).
	days := occ[:0:0]
	for _, o := range occ {
		if n := len(days); n > 0 && days[n-1].date.Equal(o.date) {
			days[n-1].cents += o.cents
			days[n-1].name = o.name
			days[n-1].cat = o.cat
			continue
		}
		days = append(days, o)
	}
	if len(days) < 2 {
		return Series{}, false
	}

	gaps := make([]int, 0, len(days)-1)
	for i := 1; i < len(days); i++ {
		gaps = append(gaps, int(days[i].date.Sub(days[i-1].date).Hours()/24))
	}
	c, ok := cadenceOf(gaps, cads)
	if !ok || len(days) < c.minOcc {
		return Series{}, false
	}
	last := days[len(days)-1]
	typicalGap := (c.min + c.max) / 2
	if int(today.Sub(last.date).Hours()/24) > typicalGap*3/2+7 {
		return Series{}, false // stopped
	}

	amounts := make([]int64, len(days))
	payments := make([]Payment, len(days))
	for i, d := range days {
		amounts[i] = d.cents
		payments[i] = Payment{d.date.Format("2006-01-02"), d.cents}
	}
	typical := median(amounts)
	varies := false
	for _, a := range amounts {
		diff := a - typical
		if diff < 0 {
			diff = -diff
		}
		if diff*100 > typical*VariesPercent {
			varies = true
		}
	}
	return Series{
		Key:          key,
		Name:         last.name,
		Category:     last.cat,
		Cadence:      c.name,
		Occurrences:  len(days),
		TypicalCents: typical,
		Varies:       varies,
		MonthlyCents: (typical*c.perYear + 6) / 12, // rounded to the nearest cent
		YearlyCents:  typical * c.perYear,
		FirstDate:    payments[0].Date,
		LastDate:     payments[len(payments)-1].Date,
		Payments:     payments,
		step:         c,
		last:         last.date,
	}, true
}

// Expected returns the dates after the last payment, up to and including to,
// when the series should come again (YYYY-MM-DD, oldest first). Monthly-based
// cadences keep the last payment's day of month, or the month's last day when
// it is shorter (a bill on the 31st is due Feb 28).
func (s Series) Expected(to time.Time) []string {
	var out []string
	for k := 1; ; k++ {
		var d time.Time
		if s.step.months > 0 {
			d = addMonths(s.last, k*s.step.months)
		} else if s.step.days > 0 {
			d = s.last.AddDate(0, 0, k*s.step.days)
		} else {
			return out
		}
		if d.After(to) {
			return out
		}
		out = append(out, d.Format("2006-01-02"))
	}
}

// Next is the first expected date after the last payment.
func (s Series) Next() string {
	if s.step.months > 0 {
		return addMonths(s.last, s.step.months).Format("2006-01-02")
	}
	return s.last.AddDate(0, 0, s.step.days).Format("2006-01-02")
}

// addMonths moves t forward n months, clamping the day to the month's length.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	lastDay := first.AddDate(0, 1, -1).Day()
	day := t.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, t.Location())
}

// cadenceOf is the cadence the median gap falls in, provided at least half of
// all gaps fall in it too (so one or two odd dates don't break a series, but a
// scattered merchant isn't called recurring).
func cadenceOf(gaps []int, cads []cadence) (cadence, bool) {
	sorted := append([]int(nil), gaps...)
	sort.Ints(sorted)
	mid := sorted[len(sorted)/2]
	for _, c := range cads {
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
