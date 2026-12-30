package transactions

import (
	"math"
	"testing"
)

func TestSplitCents(t *testing.T) {
	cat := func(id int64) *Category { return &Category{ID: id} }
	for _, c := range []struct {
		name    string
		amount  int64
		weights []int64
		want    []int64
	}{
		{"proportional", 20000, []int64{30000, 10000}, []int64{15000, 5000}},
		{"whole amount", 400, []int64{300, 100}, []int64{300, 100}},
		{"thirds round to the largest remainders", 100, []int64{1, 1, 1}, []int64{34, 33, 33}},
		{"leftover cent goes to the bigger remainder", 10, []int64{1, 2}, []int64{3, 7}},
		{"a share rounding to zero is left out", 1, []int64{1, 1000}, []int64{1}},
		{"no overflow on huge amounts", math.MaxInt64 / 2, []int64{math.MaxInt64 / 2, math.MaxInt64 / 4}, []int64{3074457345618258602, 1537228672809129301}},
	} {
		var w []PaybackPart
		for i, x := range c.weights {
			w = append(w, PaybackPart{Category: cat(int64(i + 1)), Cents: x})
		}
		got := splitCents(c.amount, w)
		var sum int64
		var cents []int64
		for _, p := range got {
			sum += p.Cents
			cents = append(cents, p.Cents)
		}
		if sum != c.amount || len(cents) != len(c.want) {
			t.Errorf("%s: %v (sum %d), want %v", c.name, cents, sum, c.want)
			continue
		}
		for i := range cents {
			if cents[i] != c.want[i] {
				t.Errorf("%s: %v, want %v", c.name, cents, c.want)
				break
			}
		}
	}
}

func TestCountedCents(t *testing.T) {
	for _, c := range []struct {
		name string
		t    Transaction
		want int64
	}{
		{"plain", Transaction{AmountCents: -900}, -900},
		{"paid back purchase", Transaction{AmountCents: -900, PaidBackCents: 600}, -300},
		{"payback with extra", Transaction{AmountCents: 400, Payback: &Payback{AppliedCents: 250}}, 150},
		{"tag payback part", Transaction{AmountCents: 400, PaybackPart: true, PartCents: 150, Payback: &Payback{AppliedCents: 400}}, 150},
	} {
		if got := c.t.CountedCents(); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
