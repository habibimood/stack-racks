package httpapi_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/auth"
	"personalfinance/backend/internal/banksync"
	"personalfinance/backend/internal/bills"
	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/dbtest"
	"personalfinance/backend/internal/httpapi"
	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/plaid/plaidtest"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/secretbox"
	"personalfinance/backend/internal/transactions"
)

func newPlaidAPI(t *testing.T) (*testAPI, *plaidtest.Fake) {
	t.Helper()
	env := newPlaidEnv(t, plaid.EnvSandbox)
	return env.api, env.fake
}

type plaidEnv struct {
	api      *testAPI
	fake     *plaidtest.Fake
	bankSync *banksync.Service
	budgets  *budgets.Service
	conn     *sql.DB
}

func newPlaidEnv(t *testing.T, plaidEnvName string) plaidEnv {
	t.Helper()
	conn := dbtest.New(t)
	authSvc := auth.NewService(conn, time.Hour)
	if err := authSvc.SetPassword(context.Background(), password); err != nil {
		t.Fatal(err)
	}
	fake, client := plaidtest.New(t, plaidEnvName)
	box, _ := secretbox.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	bs := banksync.NewService(conn, client, box, logger)
	txnSvc := transactions.NewService(conn)
	reportSvc := reports.NewService(conn, txnSvc)
	budgetSvc := budgets.NewService(conn, txnSvc, reportSvc)
	h := httpapi.NewRouter(httpapi.Deps{
		Auth:         authSvc,
		Limiter:      auth.NewLoginLimiter(),
		Accounts:     accounts.NewService(conn),
		Transactions: txnSvc,
		Reports:      reportSvc,
		Budgets:      budgetSvc,
		Bills:        bills.NewService(conn, txnSvc),
		BankSync:     bs,
		Logger:       logger,
	})
	return plaidEnv{api: &testAPI{t: t, handler: h, logs: logs}, fake: fake, bankSync: bs, budgets: budgetSvc, conn: conn}
}

func TestPlaidNotConfigured(t *testing.T) {
	api := newAPI(t, true) // BankSync is nil
	tok := api.login()
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/v1/plaid/items"},
		{"POST", "/api/v1/plaid/sandbox/items"},
		{"DELETE", "/api/v1/plaid/items/1"},
	} {
		r := api.do(rt.method, rt.path, tok, "")
		if r.status != http.StatusServiceUnavailable || errCode(t, r) != "plaid_not_configured" {
			t.Errorf("%s %s: %d %s", rt.method, rt.path, r.status, r.body)
		}
	}
}

func TestPlaidItemLifecycle(t *testing.T) {
	api, fake := newPlaidAPI(t)
	tok := api.login()

	if r := api.do("GET", "/api/v1/plaid/items", "", ""); r.status != 401 {
		t.Fatalf("unauthenticated list: %d", r.status)
	}

	r := api.do("POST", "/api/v1/plaid/sandbox/items", tok, "")
	if r.status != http.StatusCreated {
		t.Fatalf("link: %d %s", r.status, r.body)
	}
	var item struct {
		ID              int64  `json:"id"`
		InstitutionName string `json:"institution_name"`
		AccountCount    int64  `json:"account_count"`
		Status          string `json:"status"`
	}
	mustJSON(t, r.body, &item)
	if item.InstitutionName != "First Platypus Bank" || item.AccountCount != 4 || item.Status != "ok" {
		t.Fatalf("item: %s", r.body)
	}
	if bytes.Contains(r.body, []byte("access")) || bytes.Contains(r.body, []byte(plaidtest.AccessToken)) {
		t.Fatalf("response must not contain the access token: %s", r.body)
	}

	// Second link of the same institution is refused (billed separately).
	r = api.do("POST", "/api/v1/plaid/sandbox/items", tok, `{"institution_id":"ins_109508"}`)
	if r.status != http.StatusConflict || errCode(t, r) != "conflict" {
		t.Fatalf("duplicate link: %d %s", r.status, r.body)
	}

	// Accounts expose linked balances; credit card balance is negative.
	var list struct {
		Accounts []struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			Linked  bool   `json:"linked"`
			Mask    string `json:"mask"`
			Balance *struct {
				CurrentCents *int64 `json:"current_cents"`
				LimitCents   *int64 `json:"limit_cents"`
			} `json:"balance"`
		} `json:"accounts"`
	}
	mustJSON(t, api.do("GET", "/api/v1/accounts", tok, "").body, &list)
	if len(list.Accounts) != 4 {
		t.Fatalf("accounts: %+v", list.Accounts)
	}
	for _, a := range list.Accounts {
		if !a.Linked || a.Balance == nil || a.Balance.CurrentCents == nil {
			t.Fatalf("account %q not linked or missing balance", a.Name)
		}
		if a.Type == "credit_card" && (*a.Balance.CurrentCents != -41012 || *a.Balance.LimitCents != 200000) {
			t.Fatalf("credit card balance: current=%d limit=%d", *a.Balance.CurrentCents, *a.Balance.LimitCents)
		}
	}

	// Plaid errors surface as 502 with the Plaid code only.
	fake.Mu.Lock()
	fake.Fail["/item/remove"] = "INTERNAL_SERVER_ERROR"
	fake.Mu.Unlock()
	path := "/api/v1/plaid/items/" + itoa(item.ID)
	r = api.do("DELETE", path, tok, "")
	if r.status != http.StatusBadGateway || errCode(t, r) != "upstream_error" || !strings.Contains(string(r.body), "INTERNAL_SERVER_ERROR") {
		t.Fatalf("upstream error: %d %s", r.status, r.body)
	}
	fake.Mu.Lock()
	delete(fake.Fail, "/item/remove")
	fake.Mu.Unlock()

	if r := api.do("DELETE", path, tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	if r := api.do("DELETE", path, tok, ""); r.status != 404 {
		t.Fatalf("delete again: %d %s", r.status, r.body)
	}
	if r := api.do("GET", "/api/v1/plaid/items", tok, ""); !bytes.Contains(r.body, []byte(`"items":[]`)) {
		t.Fatalf("list after delete: %s", r.body)
	}

	if strings.Contains(api.logs.String(), plaidtest.AccessToken) {
		t.Fatal("access token in logs")
	}
}
