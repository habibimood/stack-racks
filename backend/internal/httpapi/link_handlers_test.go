package httpapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/banksync"
	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/plaid/plaidtest"
	"personalfinance/backend/internal/secretbox"
)

type linkSession struct {
	ID        int64     `json:"id"`
	Mode      string    `json:"mode"`
	Status    string    `json:"status"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
	ErrorCode *string   `json:"error_code"`
	Item      *struct {
		ID              int64  `json:"id"`
		InstitutionName string `json:"institution_name"`
		AccountCount    int64  `json:"account_count"`
		Status          string `json:"status"`
	} `json:"item"`
}

func (e plaidEnv) setSessions(sessions string) {
	e.fake.Mu.Lock()
	e.fake.LinkSessions = sessions
	e.fake.Mu.Unlock()
}

func (e plaidEnv) complete(tok string, id int64) (int, linkSession) {
	e.api.t.Helper()
	r := e.api.do("POST", "/api/v1/plaid/link/"+itoa(id)+"/complete", tok, "")
	var ls linkSession
	if r.status == http.StatusOK {
		mustJSON(e.api.t, r.body, &ls)
	}
	return r.status, ls
}

func TestHostedLinkAddsInstitution(t *testing.T) {
	env := newPlaidEnv(t, plaid.EnvProduction)
	tok := env.api.login()

	r := env.api.do("POST", "/api/v1/plaid/link", tok, "")
	if r.status != http.StatusCreated {
		t.Fatalf("start: %d %s", r.status, r.body)
	}
	if strings.Contains(string(r.body), "link-fake") {
		t.Fatal("link token returned to the client")
	}
	var ls linkSession
	mustJSON(t, r.body, &ls)
	if ls.Mode != "add" || ls.Status != "pending" || ls.URL != "https://secure.plaid.example/hl/1" || ls.Item != nil {
		t.Fatalf("start: %+v", ls)
	}
	if d := time.Until(ls.ExpiresAt); d < 29*time.Minute || d > 31*time.Minute {
		t.Errorf("expires in %v, want ~30m", d)
	}

	// What was asked of Plaid.
	env.fake.Mu.Lock()
	body := env.fake.Bodies["/link/token/create"]
	env.fake.Mu.Unlock()
	if _, ok := body["access_token"]; ok {
		t.Error("add mode sent an access token")
	}
	if p, _ := body["products"].([]any); len(p) != 1 || p[0] != "transactions" {
		t.Errorf("products = %v", body["products"])
	}
	if tx, _ := body["transactions"].(map[string]any); tx["days_requested"] != float64(730) {
		t.Errorf("transactions = %v", body["transactions"])
	}
	if hl, _ := body["hosted_link"].(map[string]any); hl["url_lifetime_seconds"] != float64(1800) {
		t.Errorf("hosted_link = %v", body["hosted_link"])
	}
	if u, _ := body["user"].(map[string]any); u["client_user_id"] != "owner" {
		t.Errorf("user = %v", body["user"])
	}

	// Not opened yet, then opened but unfinished: still pending, nothing stored.
	for _, sessions := range []string{"", plaidtest.LinkSessionInProgress} {
		env.setSessions(sessions)
		if st, got := env.complete(tok, ls.ID); st != 200 || got.Status != "pending" {
			t.Fatalf("pending: %d %+v", st, got)
		}
	}
	if env.fake.Called("/item/public_token/exchange") != 0 {
		t.Fatal("exchanged before the user finished")
	}

	// Finished: Item stored, accounts imported, first sync run.
	env.setSessions(plaidtest.LinkSessionSucceeded("public-production-xyz"))
	st, got := env.complete(tok, ls.ID)
	if st != 200 || got.Status != "completed" || got.Item == nil || got.Item.InstitutionName != "First Platypus Bank" || got.Item.AccountCount != 4 {
		t.Fatalf("complete: %d %+v", st, got)
	}
	env.fake.Mu.Lock()
	exchanged := env.fake.Bodies["/item/public_token/exchange"]["public_token"]
	env.fake.Mu.Unlock()
	if exchanged != "public-production-xyz" {
		t.Errorf("exchanged %v", exchanged)
	}
	if env.fake.Called("/transactions/sync") != 1 {
		t.Error("no initial sync")
	}

	// Idempotent: the single-use public token is not exchanged again.
	if st, again := env.complete(tok, ls.ID); st != 200 || again.Status != "completed" || again.Item == nil || again.Item.ID != got.Item.ID {
		t.Fatalf("second complete: %d %+v", st, again)
	}
	if env.fake.Called("/item/public_token/exchange") != 1 {
		t.Fatal("public token exchanged twice")
	}

	// The Sandbox shortcut is unavailable in Production.
	if r := env.api.do("POST", "/api/v1/plaid/sandbox/items", tok, ""); r.status != http.StatusNotFound {
		t.Errorf("sandbox endpoint in production: %d", r.status)
	}

	logs := env.api.logs.String()
	if strings.Contains(logs, "public-production") || strings.Contains(logs, "link-fake") || strings.Contains(logs, plaidtest.AccessToken) {
		t.Fatal("logs contain tokens")
	}
}

func TestHostedLinkUserExited(t *testing.T) {
	env := newPlaidEnv(t, plaid.EnvProduction)
	tok := env.api.login()
	var ls linkSession
	mustJSON(t, env.api.do("POST", "/api/v1/plaid/link", tok, "").body, &ls)
	env.setSessions(plaidtest.LinkSessionExited)
	st, got := env.complete(tok, ls.ID)
	if st != 200 || got.Status != "failed" || got.ErrorCode == nil || *got.ErrorCode != "USER_EXITED" {
		t.Fatalf("%d %+v", st, got)
	}
	// Final: later results are ignored.
	env.setSessions(plaidtest.LinkSessionSucceeded("public-late"))
	if _, again := env.complete(tok, ls.ID); again.Status != "failed" || env.fake.Called("/item/public_token/exchange") != 0 {
		t.Fatalf("after failure: %+v", again)
	}
}

func TestHostedLinkExpires(t *testing.T) {
	env := newPlaidEnv(t, plaid.EnvProduction)
	tok := env.api.login()
	var ls linkSession
	mustJSON(t, env.api.do("POST", "/api/v1/plaid/link", tok, "").body, &ls)
	env.bankSync.SetNow(func() time.Time { return time.Now().Add(31 * time.Minute) })
	if st, got := env.complete(tok, ls.ID); st != 200 || got.Status != "expired" {
		t.Fatalf("%d %+v", st, got)
	}
}

func TestHostedLinkDuplicateInstitutionIsRemovedAtPlaid(t *testing.T) {
	env := newPlaidEnv(t, plaid.EnvSandbox)
	tok := env.api.login()
	if r := env.api.do("POST", "/api/v1/plaid/sandbox/items", tok, ""); r.status != http.StatusCreated {
		t.Fatalf("sandbox link: %d", r.status)
	}
	var ls linkSession
	mustJSON(t, env.api.do("POST", "/api/v1/plaid/link", tok, "").body, &ls)
	env.setSessions(plaidtest.LinkSessionSucceeded("public-dup"))

	r := env.api.do("POST", "/api/v1/plaid/link/"+itoa(ls.ID)+"/complete", tok, "")
	if r.status != http.StatusConflict {
		t.Fatalf("duplicate: %d %s", r.status, r.body)
	}
	env.fake.Mu.Lock()
	removed := env.fake.RemovedOK
	env.fake.Mu.Unlock()
	if !removed {
		t.Error("duplicate Item not removed at Plaid (would keep billing)")
	}
	if st, got := env.complete(tok, ls.ID); st != 200 || got.Status != "failed" || *got.ErrorCode != "ALREADY_LINKED" {
		t.Fatalf("after duplicate: %d %+v", st, got)
	}
}

func TestHostedLinkUpdateModeFixesLogin(t *testing.T) {
	env := newPlaidEnv(t, plaid.EnvSandbox)
	tok := env.api.login()
	var item struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, env.api.do("POST", "/api/v1/plaid/sandbox/items", tok, "").body, &item)

	// The bank starts requiring a new login.
	env.fake.Mu.Lock()
	env.fake.Fail["/transactions/sync"] = plaid.CodeItemLoginRequired
	env.fake.Fail["/accounts/get"] = plaid.CodeItemLoginRequired
	env.fake.Mu.Unlock()
	env.api.do("POST", "/api/v1/plaid/items/"+itoa(item.ID)+"/sync", tok, "")

	start := func() linkSession {
		r := env.api.do("POST", "/api/v1/plaid/items/"+itoa(item.ID)+"/link", tok, "")
		if r.status != http.StatusCreated {
			t.Fatalf("relink: %d %s", r.status, r.body)
		}
		var ls linkSession
		mustJSON(t, r.body, &ls)
		return ls
	}
	ls := start()
	if ls.Mode != "update" || ls.Item == nil || ls.Item.Status != "login_required" {
		t.Fatalf("relink: %+v", ls)
	}
	env.fake.Mu.Lock()
	body := env.fake.Bodies["/link/token/create"]
	env.fake.Mu.Unlock()
	if body["access_token"] != plaidtest.AccessToken || body["products"] != nil {
		t.Errorf("update mode request: access_token set=%v products=%v", body["access_token"] != nil, body["products"])
	}

	// Finished, but the bank still rejects the login: failed, still login_required.
	env.setSessions(plaidtest.LinkSessionFinished)
	if st, got := env.complete(tok, ls.ID); st != 200 || got.Status != "failed" || *got.ErrorCode != plaid.CodeItemLoginRequired {
		t.Fatalf("still broken: %d %+v", st, got)
	}

	// Second attempt works.
	ls = start()
	env.fake.Mu.Lock()
	delete(env.fake.Fail, "/transactions/sync")
	delete(env.fake.Fail, "/accounts/get")
	env.fake.Mu.Unlock()
	st, got := env.complete(tok, ls.ID)
	if st != 200 || got.Status != "completed" || got.Item == nil || got.Item.Status != "ok" {
		t.Fatalf("fixed: %d %+v", st, got)
	}
	if env.fake.Called("/item/public_token/exchange") != 1 {
		t.Error("update mode must not exchange a new token")
	}
}

func TestHostedLinkNotFound(t *testing.T) {
	env := newPlaidEnv(t, plaid.EnvProduction)
	tok := env.api.login()
	for _, tt := range []struct{ method, path string }{
		{"POST", "/api/v1/plaid/link/999/complete"},
		{"POST", "/api/v1/plaid/link/abc/complete"},
		{"POST", "/api/v1/plaid/items/999/link"},
	} {
		if r := env.api.do(tt.method, tt.path, tok, ""); r.status != http.StatusNotFound {
			t.Errorf("%s: %d %s", tt.path, r.status, r.body)
		}
	}
	if r := env.api.do("POST", "/api/v1/plaid/link", "", ""); r.status != http.StatusUnauthorized {
		t.Errorf("unauthenticated start: %d", r.status)
	}
}

func TestCheckEnvironmentRejectsMixedDatabases(t *testing.T) {
	env := newPlaidEnv(t, plaid.EnvSandbox)
	tok := env.api.login()
	env.api.do("POST", "/api/v1/plaid/sandbox/items", tok, "")
	ctx := context.Background()
	if err := env.bankSync.CheckEnvironment(ctx); err != nil {
		t.Fatalf("same environment: %v", err)
	}

	_, prodClient := plaidtest.New(t, plaid.EnvProduction)
	box, _ := secretbox.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	prod := banksync.NewService(env.conn, prodClient, box, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)))
	err := prod.CheckEnvironment(ctx)
	if err == nil || !strings.Contains(err.Error(), "separate database") {
		t.Fatalf("mixed environments: %v", err)
	}
}
