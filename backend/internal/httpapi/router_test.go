package httpapi_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/bills"
	"personalfinance/backend/internal/auth"
	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/dbtest"
	"personalfinance/backend/internal/goals"
	"personalfinance/backend/internal/insights"
	"personalfinance/backend/internal/httpapi"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/settings"
	"personalfinance/backend/internal/transactions"
)

const password = "correct horse battery staple"

type testAPI struct {
	t       *testing.T
	handler http.Handler
	logs    *bytes.Buffer
	limiter *auth.LoginLimiter
	conn    *sql.DB // for setting up data the API can't create (bank balances)
}

func newAPI(t *testing.T, setPassword bool) *testAPI {
	t.Helper()
	conn := dbtest.New(t)
	authSvc := auth.NewService(conn, time.Hour)
	if setPassword {
		if err := authSvc.SetPassword(context.Background(), password); err != nil {
			t.Fatal(err)
		}
	}
	logs := &bytes.Buffer{}
	limiter := auth.NewLoginLimiter()
	txnSvc := transactions.NewService(conn)
	reportSvc := reports.NewService(conn, txnSvc)
	budgetSvc := budgets.NewService(conn, txnSvc, reportSvc)
	h := httpapi.NewRouter(httpapi.Deps{
		Auth:         authSvc,
		Limiter:      limiter,
		Accounts:     accounts.NewService(conn),
		Transactions: txnSvc,
		Reports:      reportSvc,
		Budgets:      budgetSvc,
		Insights:     insights.NewService(txnSvc, budgetSvc),
		Goals:        goals.NewService(conn, txnSvc),
		Bills:        bills.NewService(conn, txnSvc),
		Settings:     settings.NewService(conn),
		Logger:       slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return &testAPI{t: t, handler: h, logs: logs, limiter: limiter, conn: conn}
}

type resp struct {
	status int
	header http.Header
	body   []byte
}

func (a *testAPI) do(method, path, token, body string) resp {
	a.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	req.RemoteAddr = "100.64.0.10:51234"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return resp{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

func (a *testAPI) login() string {
	a.t.Helper()
	r := a.do("POST", "/api/v1/auth/login", "", `{"password":"`+password+`"}`)
	if r.status != http.StatusOK {
		a.t.Fatalf("login: status %d body %s", r.status, r.body)
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	mustJSON(a.t, r.body, &out)
	if out.Token == "" || out.ExpiresAt.IsZero() {
		a.t.Fatalf("login response incomplete: %s", r.body)
	}
	return out.Token
}

func mustJSON(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
}

func errCode(t *testing.T, r resp) string {
	t.Helper()
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	mustJSON(t, r.body, &e)
	if e.Error.Message == "" {
		t.Fatalf("error without message: %s", r.body)
	}
	return e.Error.Code
}

type account struct {
	ID                  int64      `json:"id"`
	Name                string     `json:"name"`
	Type                string     `json:"type"`
	Institution         *string    `json:"institution"`
	OpeningBalanceCents int64      `json:"opening_balance_cents"`
	OpeningBalanceDate  *string    `json:"opening_balance_date"`
	Archived            bool       `json:"archived"`
	ArchivedAt          *time.Time `json:"archived_at"`
}

func TestHealthz(t *testing.T) {
	api := newAPI(t, false)
	r := api.do("GET", "/healthz", "", "")
	if r.status != 200 || !bytes.Contains(r.body, []byte(`"status":"ok"`)) {
		t.Fatalf("status %d body %s", r.status, r.body)
	}
}

func TestProtectedRoutesRequireValidToken(t *testing.T) {
	api := newAPI(t, true)
	routes := []struct{ method, path, body string }{
		{"GET", "/api/v1/accounts", ""},
		{"POST", "/api/v1/accounts", `{"name":"x","type":"cash"}`},
		{"GET", "/api/v1/accounts/1", ""},
		{"PATCH", "/api/v1/accounts/1", `{"name":"x"}`},
		{"GET", "/api/v1/auth/session", ""},
		{"POST", "/api/v1/auth/logout", ""},
		{"GET", "/api/v1/settings", ""},
		{"PATCH", "/api/v1/settings", `{"report_view":"treemap"}`},
		{"GET", "/api/v1/reports/monthly/transactions?month=2026-11&flow=spending&category_id=none", ""},
	}
	for _, rt := range routes {
		for _, tok := range []string{"", "bogus-token"} {
			r := api.do(rt.method, rt.path, tok, rt.body)
			if r.status != http.StatusUnauthorized || errCode(t, r) != "unauthorized" {
				t.Errorf("%s %s token=%q: status %d body %s", rt.method, rt.path, tok, r.status, r.body)
			}
		}
	}

	// Wrong scheme is rejected too.
	req := httptest.NewRequest("GET", "/api/v1/accounts", nil)
	req.Header.Set("Authorization", "Basic abc")
	rec := httptest.NewRecorder()
	api.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("Basic auth: status %d", rec.Code)
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name       string
		setPw      bool
		body       string
		wantStatus int
		wantCode   string
	}{
		{"wrong password", true, `{"password":"nope nope nope"}`, 401, "unauthorized"},
		{"no password set", false, `{"password":"` + password + `"}`, 401, "unauthorized"},
		{"empty password", true, `{"password":""}`, 400, "invalid_request"},
		{"missing body", true, ``, 400, "invalid_request"},
		{"not json", true, `password=x`, 400, "invalid_request"},
		{"unknown field", true, `{"password":"x","remember":true}`, 400, "invalid_request"},
		{"trailing data", true, `{"password":"x"}{}`, 400, "invalid_request"},
		{"array body", true, `[]`, 400, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newAPI(t, tt.setPw)
			r := api.do("POST", "/api/v1/auth/login", "", tt.body)
			if r.status != tt.wantStatus || errCode(t, r) != tt.wantCode {
				t.Fatalf("status %d body %s", r.status, r.body)
			}
		})
	}
}

func TestLoginRateLimit(t *testing.T) {
	api := newAPI(t, true)
	for i := 0; i < 5; i++ {
		if r := api.do("POST", "/api/v1/auth/login", "", `{"password":"wrong password"}`); r.status != 401 {
			t.Fatalf("attempt %d: status %d", i+1, r.status)
		}
	}
	// Locked out now, even with the right password.
	r := api.do("POST", "/api/v1/auth/login", "", `{"password":"`+password+`"}`)
	if r.status != http.StatusTooManyRequests || errCode(t, r) != "rate_limited" {
		t.Fatalf("status %d body %s", r.status, r.body)
	}
	if r.header.Get("Retry-After") != "30" {
		t.Fatalf("Retry-After = %q, want 30", r.header.Get("Retry-After"))
	}
}

func TestSessionAndLogout(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	r := api.do("GET", "/api/v1/auth/session", tok, "")
	if r.status != 200 || !bytes.Contains(r.body, []byte("expires_at")) {
		t.Fatalf("session: %d %s", r.status, r.body)
	}
	if r := api.do("POST", "/api/v1/auth/logout", tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("logout: %d %s", r.status, r.body)
	}
	if r := api.do("GET", "/api/v1/auth/session", tok, ""); r.status != 401 {
		t.Fatalf("after logout: %d", r.status)
	}
}

func TestAccountsLifecycle(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	// Empty list is [] not null.
	r := api.do("GET", "/api/v1/accounts", tok, "")
	if r.status != 200 || !bytes.Contains(r.body, []byte(`"accounts":[]`)) {
		t.Fatalf("empty list: %d %s", r.status, r.body)
	}

	// Create.
	r = api.do("POST", "/api/v1/accounts", tok, `{"name":"Visa","type":"credit_card","institution":"Big Bank","opening_balance_cents":-123456,"opening_balance_date":"2026-01-31"}`)
	if r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	var visa account
	mustJSON(t, r.body, &visa)
	if visa.ID == 0 || visa.OpeningBalanceCents != -123456 || visa.Archived || visa.ArchivedAt != nil || *visa.OpeningBalanceDate != "2026-01-31" {
		t.Fatalf("created: %+v", visa)
	}
	// Nullable fields are present as null, not omitted.
	r = api.do("POST", "/api/v1/accounts", tok, `{"name":"Wallet","type":"cash"}`)
	if r.status != 201 || !bytes.Contains(r.body, []byte(`"institution":null`)) || !bytes.Contains(r.body, []byte(`"opening_balance_date":null`)) {
		t.Fatalf("create minimal: %d %s", r.status, r.body)
	}

	// Get.
	path := "/api/v1/accounts/" + itoa(visa.ID)
	if r := api.do("GET", path, tok, ""); r.status != 200 {
		t.Fatalf("get: %d %s", r.status, r.body)
	}

	// Patch: rename + clear institution.
	r = api.do("PATCH", path, tok, `{"name":"Visa Rewards","institution":null}`)
	var patched account
	mustJSON(t, r.body, &patched)
	if r.status != 200 || patched.Name != "Visa Rewards" || patched.Institution != nil || patched.OpeningBalanceCents != -123456 {
		t.Fatalf("patch: %d %s", r.status, r.body)
	}

	// Archive: hidden from default list, visible with include_archived.
	r = api.do("PATCH", path, tok, `{"archived":true}`)
	mustJSON(t, r.body, &patched)
	if r.status != 200 || !patched.Archived || patched.ArchivedAt == nil {
		t.Fatalf("archive: %d %s", r.status, r.body)
	}
	var list struct{ Accounts []account }
	mustJSON(t, api.do("GET", "/api/v1/accounts", tok, "").body, &list)
	if len(list.Accounts) != 1 || list.Accounts[0].Name != "Wallet" {
		t.Fatalf("active list: %+v", list.Accounts)
	}
	mustJSON(t, api.do("GET", "/api/v1/accounts?include_archived=true", tok, "").body, &list)
	if len(list.Accounts) != 2 {
		t.Fatalf("include_archived list: %+v", list.Accounts)
	}
}

func TestAccountRequestErrors(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()
	r := api.do("POST", "/api/v1/accounts", tok, `{"name":"Checking","type":"checking"}`)
	var acct account
	mustJSON(t, r.body, &acct)
	path := "/api/v1/accounts/" + itoa(acct.ID)

	tests := []struct {
		name, method, path, body string
		wantStatus               int
		wantCode                 string
	}{
		{"float cents", "POST", "/api/v1/accounts", `{"name":"A","type":"cash","opening_balance_cents":10.5,"opening_balance_date":"2026-01-01"}`, 400, "invalid_request"},
		{"string cents", "POST", "/api/v1/accounts", `{"name":"A","type":"cash","opening_balance_cents":"1000","opening_balance_date":"2026-01-01"}`, 400, "invalid_request"},
		{"cents overflow int64", "POST", "/api/v1/accounts", `{"name":"A","type":"cash","opening_balance_cents":9223372036854775808,"opening_balance_date":"2026-01-01"}`, 400, "invalid_request"},
		{"positive credit card", "POST", "/api/v1/accounts", `{"name":"A","type":"credit_card","opening_balance_cents":500,"opening_balance_date":"2026-01-01"}`, 400, "invalid_request"},
		{"bad type", "POST", "/api/v1/accounts", `{"name":"A","type":"brokerage"}`, 400, "invalid_request"},
		{"unknown field", "POST", "/api/v1/accounts", `{"name":"A","type":"cash","balance":1}`, 400, "invalid_request"},
		{"empty patch", "PATCH", path, `{}`, 400, "invalid_request"},
		{"null patch body", "PATCH", path, `null`, 400, "invalid_request"},
		{"null name", "PATCH", path, `{"name":null}`, 400, "invalid_request"},
		{"null archived", "PATCH", path, `{"archived":null}`, 400, "invalid_request"},
		{"float cents in patch", "PATCH", path, `{"opening_balance_cents":1.5}`, 400, "invalid_request"},
		{"unknown patch field", "PATCH", path, `{"id":5}`, 400, "invalid_request"},
		{"bad include_archived", "GET", "/api/v1/accounts?include_archived=maybe", "", 400, "invalid_request"},
		{"missing account", "GET", "/api/v1/accounts/9999", "", 404, "not_found"},
		{"non-numeric id", "GET", "/api/v1/accounts/abc", "", 404, "not_found"},
		{"zero id", "GET", "/api/v1/accounts/0", "", 404, "not_found"},
		{"patch missing", "PATCH", "/api/v1/accounts/9999", `{"name":"x"}`, 404, "not_found"},
		{"unknown route", "GET", "/api/v1/nope", "", 404, "not_found"},
		{"wrong method", "DELETE", path, "", 405, "method_not_allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := api.do(tt.method, tt.path, tok, tt.body)
			if r.status != tt.wantStatus || errCode(t, r) != tt.wantCode {
				t.Fatalf("status %d body %s", r.status, r.body)
			}
		})
	}
}

func TestLogsContainNoSecretsOrFinancialData(t *testing.T) {
	api := newAPI(t, true)
	api.do("POST", "/api/v1/auth/login", "", `{"password":"a wrong guess here"}`)
	tok := api.login()
	api.do("POST", "/api/v1/accounts", tok, `{"name":"SecretBankName Checking","type":"checking","institution":"SecretBankName","opening_balance_cents":8675309,"opening_balance_date":"2026-01-01"}`)
	api.do("GET", "/api/v1/accounts?include_archived=true", tok, "")

	logs := api.logs.String()
	if !strings.Contains(logs, `"route":"/api/v1/accounts"`) {
		t.Fatalf("expected request logs, got: %s", logs)
	}
	for _, secret := range []string{tok, password, "a wrong guess here", "SecretBankName", "8675309", "include_archived"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain %q", secret)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestSecurityHeadersAndLogoutAll(t *testing.T) {
	api := newAPI(t, true)
	web := api.login()
	phone := api.login()

	r := api.do("GET", "/api/v1/auth/session", web, "")
	if r.status != http.StatusOK {
		t.Fatalf("session: status %d", r.status)
	}
	for k, want := range map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"} {
		if got := r.header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	// Errors carry them too.
	if got := api.do("GET", "/api/v1/accounts", "", "").header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("401 Cache-Control = %q", got)
	}

	if r := api.do("POST", "/api/v1/auth/logout-all", phone, ""); r.status != http.StatusNoContent {
		t.Fatalf("logout-all: status %d body %s", r.status, r.body)
	}
	for _, tok := range []string{web, phone} {
		if r := api.do("GET", "/api/v1/auth/session", tok, ""); r.status != http.StatusUnauthorized {
			t.Errorf("token still valid after logout-all: status %d", r.status)
		}
	}
	if r := api.do("POST", "/api/v1/auth/logout-all", "", ""); r.status != http.StatusUnauthorized {
		t.Errorf("logout-all without a session: status %d", r.status)
	}
}
