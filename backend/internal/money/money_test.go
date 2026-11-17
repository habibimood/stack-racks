package money_test

import (
	"errors"
	"testing"

	"personalfinance/backend/internal/money"
)

func TestParseCents(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"0", 0, false},
		{"0.00", 0, false},
		{"-0", 0, false},
		{"12.34", 1234, false},
		{"-12.34", -1234, false},
		{"12.3", 1230, false},
		{"12", 1200, false},
		{"0.01", 1, false},
		{"-0.01", -1, false},
		{"0.5", 50, false},
		{"1000000.99", 100000099, false},
		{"999999999999999.99", 99999999999999999, false},
		// Rounding beyond two decimals, half away from zero.
		{"0.30000000000000004", 30, false},
		{"1.004", 100, false},
		{"1.005", 101, false},
		{"-1.005", -101, false},
		{"2.675", 268, false}, // a classic float trap: float64(2.675)*100 rounds to 267
		{"0.995", 100, false},
		{"0.0049999", 0, false},
		// Rejected forms.
		{"", 0, true},
		{"-", 0, true},
		{".5", 0, true},
		{"5.", 0, true},
		{"1e3", 0, true},
		{"+5", 0, true},
		{"1,000.00", 0, true},
		{"$5", 0, true},
		{"--5", 0, true},
		{"1.2.3", 0, true},
		{" 5", 0, true},
		{"1000000000000000", 0, true}, // 16 integer digits
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := money.ParseCents(tt.in)
			if tt.wantErr {
				if !errors.Is(err, money.ErrInvalidAmount) {
					t.Fatalf("ParseCents(%q) = %d, %v; want ErrInvalidAmount", tt.in, got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("ParseCents(%q) = %d, %v; want %d", tt.in, got, err, tt.want)
			}
		})
	}
}
