package accounts_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/dbtest"
)

func ptr[T any](v T) *T { return &v }

func newService(t *testing.T) (*accounts.Service, *time.Time) {
	t.Helper()
	svc := accounts.NewService(dbtest.New(t))
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	svc.SetNow(func() time.Time { return now })
	return svc, &now
}

func TestCreateValidation(t *testing.T) {
	tests := []struct {
		name      string
		in        accounts.CreateInput
		wantField string // empty = success
	}{
		{"minimal checking", accounts.CreateInput{Name: "Everyday", Type: accounts.Checking}, ""},
		{"zero balance, no date", accounts.CreateInput{Name: "Cash jar", Type: accounts.Cash, OpeningBalanceCents: 0}, ""},
		{"positive asset balance", accounts.CreateInput{Name: "Savings", Type: accounts.Savings, OpeningBalanceCents: 1_000_00, OpeningBalanceDate: ptr("2026-01-01")}, ""},
		{"negative asset balance (overdrawn)", accounts.CreateInput{Name: "Checking", Type: accounts.Checking, OpeningBalanceCents: -1, OpeningBalanceDate: ptr("2026-01-01")}, ""},
		{"negative credit card", accounts.CreateInput{Name: "Visa", Type: accounts.CreditCard, OpeningBalanceCents: -500_00, OpeningBalanceDate: ptr("2026-01-01")}, ""},
		{"zero credit card", accounts.CreateInput{Name: "Visa", Type: accounts.CreditCard}, ""},
		{"positive credit card rejected", accounts.CreateInput{Name: "Visa", Type: accounts.CreditCard, OpeningBalanceCents: 500_00, OpeningBalanceDate: ptr("2026-01-01")}, "opening_balance_cents"},
		{"positive loan rejected", accounts.CreateInput{Name: "Car", Type: accounts.Loan, OpeningBalanceCents: 1, OpeningBalanceDate: ptr("2026-01-01")}, "opening_balance_cents"},
		{"large balance", accounts.CreateInput{Name: "Big", Type: accounts.Investment, OpeningBalanceCents: 9_000_000_000_000_00, OpeningBalanceDate: ptr("2026-01-01")}, ""},
		{"empty name", accounts.CreateInput{Name: "", Type: accounts.Checking}, "name"},
		{"whitespace name", accounts.CreateInput{Name: "   ", Type: accounts.Checking}, "name"},
		{"name too long", accounts.CreateInput{Name: strings.Repeat("x", 101), Type: accounts.Checking}, "name"},
		{"name 100 multibyte runes ok", accounts.CreateInput{Name: strings.Repeat("é", 100), Type: accounts.Checking}, ""},
		{"bad type", accounts.CreateInput{Name: "A", Type: "crypto"}, "type"},
		{"empty type", accounts.CreateInput{Name: "A"}, "type"},
		{"balance without date", accounts.CreateInput{Name: "A", Type: accounts.Checking, OpeningBalanceCents: 100}, "opening_balance_date"},
		{"impossible date", accounts.CreateInput{Name: "A", Type: accounts.Checking, OpeningBalanceCents: 100, OpeningBalanceDate: ptr("2026-02-30")}, "opening_balance_date"},
		{"wrong date format", accounts.CreateInput{Name: "A", Type: accounts.Checking, OpeningBalanceCents: 100, OpeningBalanceDate: ptr("01/02/2026")}, "opening_balance_date"},
		{"timestamp instead of date", accounts.CreateInput{Name: "A", Type: accounts.Checking, OpeningBalanceDate: ptr("2026-01-01T00:00:00Z")}, "opening_balance_date"},
		{"institution too long", accounts.CreateInput{Name: "A", Type: accounts.Checking, Institution: ptr(strings.Repeat("x", 101))}, "institution"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newService(t)
			got, err := svc.Create(context.Background(), tt.in)
			if tt.wantField == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got.ID == 0 || got.OpeningBalanceCents != tt.in.OpeningBalanceCents {
					t.Fatalf("bad result: %+v", got)
				}
				return
			}
			var ve *accounts.ValidationError
			if !errors.As(err, &ve) || ve.Field != tt.wantField {
				t.Fatalf("err = %v, want validation error on %q", err, tt.wantField)
			}
		})
	}
}

func TestCreateNormalizesText(t *testing.T) {
	svc, now := newService(t)
	a, err := svc.Create(context.Background(), accounts.CreateInput{
		Name: "  Everyday  ", Type: accounts.Checking, Institution: ptr("  Big Bank "),
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Everyday" || a.Institution == nil || *a.Institution != "Big Bank" {
		t.Fatalf("not trimmed: name=%q institution=%v", a.Name, a.Institution)
	}
	if !a.CreatedAt.Equal(*now) || !a.UpdatedAt.Equal(*now) || a.ArchivedAt != nil {
		t.Fatalf("timestamps wrong: %+v", a)
	}

	b, err := svc.Create(context.Background(), accounts.CreateInput{Name: "B", Type: accounts.Cash, Institution: ptr("   ")})
	if err != nil {
		t.Fatal(err)
	}
	if b.Institution != nil {
		t.Fatalf("blank institution should become null, got %q", *b.Institution)
	}
}

func TestGetNotFound(t *testing.T) {
	svc, _ := newService(t)
	if _, err := svc.Get(context.Background(), 999); !errors.Is(err, accounts.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestListOrderingAndArchiveFilter(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	for _, n := range []string{"zeta", "Alpha", "beta"} {
		if _, err := svc.Create(ctx, accounts.CreateInput{Name: n, Type: accounts.Checking}); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := svc.List(ctx, false)
	if got := names(all); got != "Alpha,beta,zeta" {
		t.Fatalf("order = %s, want case-insensitive by name", got)
	}

	if _, err := svc.Update(ctx, all[1].ID, accounts.UpdateInput{Archived: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	active, _ := svc.List(ctx, false)
	if got := names(active); got != "Alpha,zeta" {
		t.Fatalf("active = %s", got)
	}
	withArchived, _ := svc.List(ctx, true)
	if got := names(withArchived); got != "Alpha,beta,zeta" {
		t.Fatalf("include_archived = %s", got)
	}

	empty, _ := newService(t)
	list, err := empty.List(ctx, false)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty list = %v (nil=%v), err %v; want non-nil empty slice", list, list == nil, err)
	}
}

func TestUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("partial update leaves other fields", func(t *testing.T) {
		svc, now := newService(t)
		a, _ := svc.Create(ctx, accounts.CreateInput{Name: "Old", Type: accounts.Checking, Institution: ptr("Bank"), OpeningBalanceCents: 250_00, OpeningBalanceDate: ptr("2026-01-01")})
		*now = now.Add(time.Hour)

		u, err := svc.Update(ctx, a.ID, accounts.UpdateInput{Name: ptr("New")})
		if err != nil {
			t.Fatal(err)
		}
		if u.Name != "New" || u.Type != accounts.Checking || *u.Institution != "Bank" || u.OpeningBalanceCents != 250_00 || *u.OpeningBalanceDate != "2026-01-01" {
			t.Fatalf("unexpected: %+v", u)
		}
		if !u.UpdatedAt.Equal(*now) || !u.CreatedAt.Equal(a.CreatedAt) {
			t.Fatalf("timestamps: created %v updated %v", u.CreatedAt, u.UpdatedAt)
		}
	})

	t.Run("clear institution", func(t *testing.T) {
		svc, _ := newService(t)
		a, _ := svc.Create(ctx, accounts.CreateInput{Name: "A", Type: accounts.Checking, Institution: ptr("Bank")})
		u, err := svc.Update(ctx, a.ID, accounts.UpdateInput{SetInstitution: true, Institution: nil})
		if err != nil || u.Institution != nil {
			t.Fatalf("institution = %v, err %v", u.Institution, err)
		}
	})

	t.Run("archive then unarchive", func(t *testing.T) {
		svc, now := newService(t)
		a, _ := svc.Create(ctx, accounts.CreateInput{Name: "A", Type: accounts.Checking})
		u, err := svc.Update(ctx, a.ID, accounts.UpdateInput{Archived: ptr(true)})
		if err != nil || u.ArchivedAt == nil || !u.ArchivedAt.Equal(*now) {
			t.Fatalf("archive: %+v, err %v", u, err)
		}
		// Archiving again keeps the original archived_at.
		*now = now.Add(time.Hour)
		again, _ := svc.Update(ctx, a.ID, accounts.UpdateInput{Archived: ptr(true)})
		if !again.ArchivedAt.Equal(*u.ArchivedAt) {
			t.Fatalf("re-archive changed archived_at: %v -> %v", u.ArchivedAt, again.ArchivedAt)
		}
		un, err := svc.Update(ctx, a.ID, accounts.UpdateInput{Archived: ptr(false)})
		if err != nil || un.ArchivedAt != nil {
			t.Fatalf("unarchive: %+v, err %v", un, err)
		}
	})

	t.Run("validation runs on merged state", func(t *testing.T) {
		svc, _ := newService(t)
		a, _ := svc.Create(ctx, accounts.CreateInput{Name: "A", Type: accounts.Checking, OpeningBalanceCents: 100_00, OpeningBalanceDate: ptr("2026-01-01")})

		_, err := svc.Update(ctx, a.ID, accounts.UpdateInput{Type: ptr(accounts.CreditCard)})
		var ve *accounts.ValidationError
		if !errors.As(err, &ve) || ve.Field != "opening_balance_cents" {
			t.Fatalf("type->credit_card with positive balance: err = %v", err)
		}

		_, err = svc.Update(ctx, a.ID, accounts.UpdateInput{SetOpeningBalanceDate: true})
		if !errors.As(err, &ve) || ve.Field != "opening_balance_date" {
			t.Fatalf("clearing date with non-zero balance: err = %v", err)
		}

		// Unchanged after failed updates.
		got, _ := svc.Get(ctx, a.ID)
		if got.Type != accounts.Checking || got.OpeningBalanceDate == nil {
			t.Fatalf("failed update modified the account: %+v", got)
		}

		// Flipping sign and type together is valid.
		u, err := svc.Update(ctx, a.ID, accounts.UpdateInput{Type: ptr(accounts.CreditCard), OpeningBalanceCents: ptr(int64(-100_00))})
		if err != nil || u.Type != accounts.CreditCard || u.OpeningBalanceCents != -100_00 {
			t.Fatalf("sign+type change: %+v, err %v", u, err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		svc, _ := newService(t)
		if _, err := svc.Update(ctx, 42, accounts.UpdateInput{Name: ptr("x")}); !errors.Is(err, accounts.ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
}

func names(as []accounts.Account) string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.Name
	}
	return strings.Join(out, ",")
}
