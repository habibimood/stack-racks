package banksync

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/dbtest"
	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/plaid/plaidtest"
	"personalfinance/backend/internal/secretbox"
)

const fakeAccessToken = plaidtest.AccessToken

type harness struct {
	svc      *Service
	conn     *sql.DB
	accounts *accounts.Service
	fake     *plaidtest.Fake
	logs     *bytes.Buffer
	ctx      context.Context
}

func newHarness(t *testing.T, env string) *harness {
	t.Helper()
	fake, client := plaidtest.New(t, env)

	conn := dbtest.New(t)
	box, err := secretbox.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	svc := NewService(conn, client, box, slog.New(slog.NewJSONHandler(logs, nil)))
	svc.SetNow(func() time.Time { return time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC) })
	return &harness{svc: svc, conn: conn, accounts: accounts.NewService(conn), fake: fake, logs: logs, ctx: context.Background()}
}

func TestLinkSandboxItemImportsAccounts(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)

	item, err := h.svc.LinkSandboxItem(h.ctx, "")
	if err != nil {
		t.Fatalf("link: %v", err)
	}
	if item.InstitutionName == nil || *item.InstitutionName != "First Platypus Bank" || item.AccountCount != 4 || item.Status != "ok" {
		t.Fatalf("item = %+v", item)
	}

	// Request details: max history, credentials in headers, pinned version.
	opts := h.fake.Bodies["/sandbox/public_token/create"]["options"].(map[string]any)
	if days := opts["transactions"].(map[string]any)["days_requested"]; days != float64(730) {
		t.Errorf("days_requested = %v, want 730", days)
	}
	if h.fake.Headers.Get("PLAID-CLIENT-ID") == "" || h.fake.Headers.Get("PLAID-SECRET") == "" || h.fake.Headers.Get("Plaid-Version") != "2020-09-14" {
		t.Errorf("missing auth/version headers")
	}

	list, err := h.accounts.List(h.ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]accounts.Account{}
	for _, a := range list {
		got[a.Name] = a
	}
	tests := []struct {
		name      string
		typ       accounts.Type
		current   int64
		available *int64
		limit     *int64
		mask      string
	}{
		{"Plaid Checking", accounts.Checking, 110_00, i64(100_00), nil, "0000"},
		{"Plaid Saving", accounts.Savings, 210_45, i64(200_00), nil, "1111"},
		{"Plaid Credit Card", accounts.CreditCard, -410_12, i64(1589_88), i64(2000_00), "3333"},
		{"Plaid Mortgage", accounts.Loan, -56302_06, nil, nil, "8888"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, ok := got[tt.name]
			if !ok {
				t.Fatal("account missing")
			}
			if a.Type != tt.typ || !a.Linked() || a.Mask == nil || *a.Mask != tt.mask {
				t.Fatalf("account = %+v", a)
			}
			if a.Institution == nil || *a.Institution != "First Platypus Bank" {
				t.Fatalf("institution = %v", a.Institution)
			}
			if a.Balance == nil || *a.Balance.CurrentCents != tt.current {
				t.Fatalf("current = %+v, want %d", a.Balance, tt.current)
			}
			if !eqPtr(a.Balance.AvailableCents, tt.available) || !eqPtr(a.Balance.LimitCents, tt.limit) {
				t.Fatalf("available/limit = %v/%v", deref(a.Balance.AvailableCents), deref(a.Balance.LimitCents))
			}
		})
	}
	if _, ok := got["Foreign"]; ok {
		t.Error("non-USD account should be skipped")
	}
}

func TestAccessTokenEncryptedAtRest(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	item, err := h.svc.LinkSandboxItem(h.ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	row, err := h.svc.q.GetPlaidItem(h.ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(row.AccessTokenEnc, []byte(fakeAccessToken)) {
		t.Fatal("access token stored in plaintext")
	}
	tok, err := h.svc.accessToken(row)
	if err != nil || tok != fakeAccessToken {
		t.Fatalf("decrypt = %q, %v", tok, err)
	}
	if strings.Contains(h.logs.String(), fakeAccessToken) {
		t.Fatal("access token found in logs")
	}
}

func TestLinkSameInstitutionTwiceIsRejected(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	if _, err := h.svc.LinkSandboxItem(h.ctx, "ins_109508"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.LinkSandboxItem(h.ctx, "ins_109508"); !errors.Is(err, ErrAlreadyLinked) {
		t.Fatalf("err = %v, want ErrAlreadyLinked", err)
	}
	if n := h.fake.Called("/sandbox/public_token/create"); n != 1 {
		t.Fatalf("second link should not create a new (billed) Item; public_token/create called %d times", n)
	}
}

func TestLinkFailureAfterExchangeRemovesItemAtPlaid(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	h.fake.Fail["/institutions/get_by_id"] = "INTERNAL_SERVER_ERROR"

	if _, err := h.svc.LinkSandboxItem(h.ctx, ""); plaid.ErrorCode(err) != "INTERNAL_SERVER_ERROR" {
		t.Fatalf("err = %v", err)
	}
	if !h.fake.RemovedOK {
		t.Fatal("orphaned Item was not removed at Plaid")
	}
	items, _ := h.svc.ListItems(h.ctx)
	accts, _ := h.accounts.List(h.ctx, true)
	if len(items) != 0 || len(accts) != 0 {
		t.Fatalf("nothing should be stored: %d items, %d accounts", len(items), len(accts))
	}
}

func TestLinkRequiresSandbox(t *testing.T) {
	h := newHarness(t, plaid.EnvProduction)
	if _, err := h.svc.LinkSandboxItem(h.ctx, ""); !errors.Is(err, ErrSandboxOnly) {
		t.Fatalf("err = %v", err)
	}
	if len(h.fake.Calls) != 0 {
		t.Fatalf("no Plaid calls expected, got %v", h.fake.Calls)
	}
}

func TestRelinkRefreshKeepsUserRename(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	item, err := h.svc.LinkSandboxItem(h.ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	list, _ := h.accounts.List(h.ctx, false)
	var cc accounts.Account
	for _, a := range list {
		if a.Type == accounts.CreditCard {
			cc = a
		}
	}
	if _, err := h.accounts.Update(h.ctx, cc.ID, accounts.UpdateInput{Name: strp("Amex Gold")}); err != nil {
		t.Fatal(err)
	}

	// Bank reports a new balance; refresh through the same upsert path.
	h.fake.Accounts = strings.Replace(h.fake.Accounts, `"current":410.12`, `"current":0.07`, 1)
	plaidAccounts, _, err := h.svc.plaid.GetAccounts(h.ctx, fakeAccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.svc.upsertAccounts(h.ctx, h.svc.q, item.ID, nil, plaidAccounts); err != nil {
		t.Fatal(err)
	}
	got, _ := h.accounts.Get(h.ctx, cc.ID)
	if got.Name != "Amex Gold" || *got.Balance.CurrentCents != -7 {
		t.Fatalf("after refresh: name=%q current=%d", got.Name, *got.Balance.CurrentCents)
	}
	all, _ := h.accounts.List(h.ctx, true)
	if len(all) != 4 {
		t.Fatalf("refresh must not duplicate accounts: %d", len(all))
	}
}

func TestLinkedAccountRestrictions(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	if _, err := h.svc.LinkSandboxItem(h.ctx, ""); err != nil {
		t.Fatal(err)
	}
	list, _ := h.accounts.List(h.ctx, false)
	id := list[0].ID
	var ve *accounts.ValidationError
	if _, err := h.accounts.Update(h.ctx, id, accounts.UpdateInput{Type: ptrType(accounts.Other)}); !errors.As(err, &ve) {
		t.Fatalf("type change on linked account: err = %v", err)
	}
	if _, err := h.accounts.Update(h.ctx, id, accounts.UpdateInput{OpeningBalanceCents: i64(5)}); !errors.As(err, &ve) {
		t.Fatalf("opening balance on linked account: err = %v", err)
	}
	if _, err := h.accounts.Update(h.ctx, id, accounts.UpdateInput{Name: strp("Renamed"), Archived: boolp(true)}); err != nil {
		t.Fatalf("rename/archive linked account should work: %v", err)
	}
}

func TestRemoveItem(t *testing.T) {
	for _, plaidCode := range []string{"", "ITEM_NOT_FOUND"} {
		t.Run("plaid response "+plaidCode, func(t *testing.T) {
			h := newHarness(t, plaid.EnvSandbox)
			item, err := h.svc.LinkSandboxItem(h.ctx, "")
			if err != nil {
				t.Fatal(err)
			}
			if plaidCode != "" {
				h.fake.Fail["/item/remove"] = plaidCode
			}
			if err := h.svc.RemoveItem(h.ctx, item.ID); err != nil {
				t.Fatalf("remove: %v", err)
			}
			if plaidCode == "" && !h.fake.RemovedOK {
				t.Fatal("Plaid /item/remove not called with the decrypted token")
			}
			items, _ := h.svc.ListItems(h.ctx)
			active, _ := h.accounts.List(h.ctx, false)
			all, _ := h.accounts.List(h.ctx, true)
			if len(items) != 0 || len(active) != 0 || len(all) != 4 {
				t.Fatalf("items=%d active=%d all=%d; want 0/0/4 (accounts kept, archived)", len(items), len(active), len(all))
			}
			for _, a := range all {
				if a.Linked() {
					t.Fatal("account still linked after removal")
				}
			}
			if err := h.svc.RemoveItem(h.ctx, item.ID); !errors.Is(err, ErrItemNotFound) {
				t.Fatalf("second remove: err = %v", err)
			}
		})
	}

	t.Run("other Plaid error keeps item", func(t *testing.T) {
		h := newHarness(t, plaid.EnvSandbox)
		item, _ := h.svc.LinkSandboxItem(h.ctx, "")
		h.fake.Fail["/item/remove"] = "INTERNAL_SERVER_ERROR"
		if err := h.svc.RemoveItem(h.ctx, item.ID); err == nil {
			t.Fatal("expected error")
		}
		if items, _ := h.svc.ListItems(h.ctx); len(items) != 1 {
			t.Fatal("item should remain when Plaid removal fails (still billed)")
		}
	})
}

func TestMapAccountType(t *testing.T) {
	tests := []struct {
		typ, sub string
		want     accounts.Type
	}{
		{"depository", "checking", accounts.Checking},
		{"depository", "savings", accounts.Savings},
		{"depository", "money market", accounts.Savings},
		{"depository", "cd", accounts.Savings},
		{"depository", "", accounts.Checking},
		{"credit", "credit card", accounts.CreditCard},
		{"credit", "paypal", accounts.CreditCard},
		{"loan", "mortgage", accounts.Loan},
		{"loan", "student", accounts.Loan},
		{"investment", "401k", accounts.Investment},
		{"brokerage", "", accounts.Investment},
		{"other", "", accounts.Other},
		{"payroll", "", accounts.Other},
	}
	for _, tt := range tests {
		var sub *string
		if tt.sub != "" {
			sub = &tt.sub
		}
		if got := MapAccountType(tt.typ, sub); got != tt.want {
			t.Errorf("MapAccountType(%q,%q) = %s, want %s", tt.typ, tt.sub, got, tt.want)
		}
	}
}

func i64(v int64) *int64                     { return &v }
func strp(v string) *string                  { return &v }
func boolp(v bool) *bool                     { return &v }
func ptrType(v accounts.Type) *accounts.Type { return &v }
func deref(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}
func eqPtr(a, b *int64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
