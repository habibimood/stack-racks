// Package plaidtest provides a fake Plaid API server for tests.
package plaidtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"personalfinance/backend/internal/plaid"
)

const (
	AccessToken   = "access-sandbox-fake-0001"
	ItemID        = "item-fake-0001"
	InstitutionID = "ins_109508"
)

// DefaultAccounts is a Sandbox-like account list: checking, savings, a credit
// card, a mortgage, and a non-USD account that should be skipped.
const DefaultAccounts = `[
  {"account_id":"acc-chk","name":"Plaid Checking","mask":"0000","type":"depository","subtype":"checking",
   "balances":{"available":100,"current":110.00,"limit":null,"iso_currency_code":"USD"}},
  {"account_id":"acc-sav","name":"Plaid Saving","mask":"1111","type":"depository","subtype":"savings",
   "balances":{"available":200,"current":210.45,"limit":null,"iso_currency_code":"USD"}},
  {"account_id":"acc-cc","name":"Plaid Credit Card","mask":"3333","type":"credit","subtype":"credit card",
   "balances":{"available":1589.88,"current":410.12,"limit":2000,"iso_currency_code":"USD"}},
  {"account_id":"acc-mtg","name":"Plaid Mortgage","mask":"8888","type":"loan","subtype":"mortgage",
   "balances":{"available":null,"current":56302.06,"limit":null,"iso_currency_code":"USD"}},
  {"account_id":"acc-cad","name":"Foreign","mask":"9999","type":"depository","subtype":"checking",
   "balances":{"available":5,"current":5,"limit":null,"iso_currency_code":"CAD"}}
]`

// Fake records requests and serves canned responses. Lock Mu before reading
// or changing fields while requests may be in flight.
type Fake struct {
	Mu        sync.Mutex
	Calls     []string
	Bodies    map[string]map[string]any
	Headers   http.Header
	Fail      map[string]string // path -> Plaid error_code to return
	Accounts  string            // JSON array for /accounts/get
	RemovedOK bool              // /item/remove called with AccessToken

	// SyncPages, if set, is served in order by /transactions/sync, one per
	// call; each entry is a full JSON response body, or "ERROR:<CODE>" to
	// return that Plaid error once.
	SyncPages []string
	// SyncCursors records the cursor sent with each /transactions/sync call
	// ("" when none was sent).
	SyncCursors []string

	// LinkTokens counts /link/token/create calls; tokens are "link-fake-<n>".
	LinkTokens int
	// LinkSessions is the JSON array served as link_sessions by
	// /link/token/get ("" means []).
	LinkSessions string
}

// LinkSessionSucceeded is a finished Hosted Link session that added an Item.
func LinkSessionSucceeded(publicToken string) string {
	return `[{"link_session_id":"ls-1","started_at":"2026-11-18T10:00:00Z","finished_at":"2026-11-18T10:02:00Z",` +
		`"exit":null,"results":{"item_add_results":[{"public_token":"` + publicToken +
		`","institution":{"name":"First Platypus Bank","institution_id":"` + InstitutionID + `"},"accounts":[]}]}}]`
}

// LinkSessionFinished is a finished session with no Item added (update mode).
const LinkSessionFinished = `[{"link_session_id":"ls-1","started_at":"2026-11-18T10:00:00Z","finished_at":"2026-11-18T10:02:00Z","exit":null,"results":{"item_add_results":[]}}]`

// LinkSessionInProgress is a session the user has opened but not finished.
const LinkSessionInProgress = `[{"link_session_id":"ls-1","started_at":"2026-11-18T10:00:00Z","finished_at":null,"exit":null,"results":null}]`

// LinkSessionExited is a session the user abandoned.
const LinkSessionExited = `[{"link_session_id":"ls-1","started_at":"2026-11-18T10:00:00Z","finished_at":"2026-11-18T10:01:00Z",` +
	`"exit":{"error":null,"metadata":{"status":"requires_credentials"}},"results":null}]`

// SyncPage builds a /transactions/sync response body. added, modified,
// removed, and accounts are JSON arrays ("" means []).
func SyncPage(added, modified, removed, accounts, nextCursor string, hasMore bool) string {
	or := func(s string) string {
		if s == "" {
			return "[]"
		}
		return s
	}
	more := "false"
	if hasMore {
		more = "true"
	}
	return `{"added":` + or(added) + `,"modified":` + or(modified) + `,"removed":` + or(removed) +
		`,"accounts":` + or(accounts) + `,"next_cursor":"` + nextCursor + `","has_more":` + more + `,"request_id":"r"}`
}

// New starts a fake server and returns it with a sandbox client pointed at it.
func New(t testing.TB, env string) (*Fake, *plaid.Client) {
	t.Helper()
	f := &Fake{Bodies: map[string]map[string]any{}, Fail: map[string]string{}, Accounts: DefaultAccounts}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, plaid.NewWithBaseURL(srv.URL, env)
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Calls = append(f.Calls, r.URL.Path)
	f.Headers = r.Header.Clone()
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	f.Bodies[r.URL.Path] = body

	if code, ok := f.Fail[r.URL.Path]; ok {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error_type": "ITEM_ERROR", "error_code": code, "error_message": "fake error", "request_id": "req-fake",
		})
		return
	}
	switch r.URL.Path {
	case "/sandbox/public_token/create":
		io.WriteString(w, `{"public_token":"public-sandbox-fake","request_id":"r"}`)
	case "/link/token/create":
		f.LinkTokens++
		n := strconv.Itoa(f.LinkTokens)
		io.WriteString(w, `{"link_token":"link-fake-`+n+`","hosted_link_url":"https://secure.plaid.example/hl/`+n+
			`","expiration":"2099-01-01T00:00:00Z","request_id":"r"}`)
	case "/link/token/get":
		sessions := f.LinkSessions
		if sessions == "" {
			sessions = "[]"
		}
		io.WriteString(w, `{"link_token":"x","link_sessions":`+sessions+`,"request_id":"r"}`)
	case "/item/public_token/exchange":
		io.WriteString(w, `{"access_token":"`+AccessToken+`","item_id":"`+ItemID+`","request_id":"r"}`)
	case "/accounts/get":
		io.WriteString(w, `{"accounts":`+f.Accounts+`,"item":{"item_id":"`+ItemID+`","institution_id":"`+InstitutionID+`"},"request_id":"r"}`)
	case "/institutions/get_by_id":
		io.WriteString(w, `{"institution":{"institution_id":"`+InstitutionID+`","name":"First Platypus Bank"},"request_id":"r"}`)
	case "/item/remove":
		f.RemovedOK = body["access_token"] == AccessToken
		io.WriteString(w, `{"request_id":"r"}`)
	case "/transactions/sync":
		cursor, _ := body["cursor"].(string)
		f.SyncCursors = append(f.SyncCursors, cursor)
		if len(f.SyncPages) == 0 {
			io.WriteString(w, `{"added":[],"modified":[],"removed":[],"next_cursor":"`+cursor+`","has_more":false,"accounts":[],"request_id":"r"}`)
			return
		}
		page := f.SyncPages[0]
		f.SyncPages = f.SyncPages[1:]
		if code, ok := strings.CutPrefix(page, "ERROR:"); ok {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error_type": "TRANSACTIONS_ERROR", "error_code": code, "error_message": "fake error", "request_id": "req-fake",
			})
			return
		}
		io.WriteString(w, page)
	default:
		http.NotFound(w, r)
	}
}

// Called counts requests to path.
func (f *Fake) Called(path string) int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := 0
	for _, c := range f.Calls {
		if c == path {
			n++
		}
	}
	return n
}
