package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"personalfinance/backend/internal/plaid/plaidtest"
)

func plaidTxn(id, amount, date, primary string) string {
	return `{"transaction_id":"` + id + `","account_id":"acc-chk","amount":` + amount + `,"iso_currency_code":"USD",` +
		`"date":"` + date + `","name":"POS ` + id + `","merchant_name":"Shop ` + id + `","pending":false,` +
		`"personal_finance_category":{"primary":"` + primary + `","detailed":"` + primary + `_X"}}`
}

type txnJSON struct {
	ID          int64   `json:"id"`
	AccountID   int64   `json:"account_id"`
	Date        string  `json:"date"`
	AmountCents int64   `json:"amount_cents"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Merchant    *string `json:"merchant_name"`
	DisplayName *string `json:"display_name"`
	Category    *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"category"`
	CategoryOverridden bool    `json:"category_overridden"`
	Notes              *string `json:"notes"`
	Hidden             bool    `json:"hidden"`
	Removed            bool    `json:"removed"`
}

type txnList struct {
	Transactions []txnJSON `json:"transactions"`
	NextCursor   *string   `json:"next_cursor"`
}

func TestTransactionsSyncListAndEdit(t *testing.T) {
	api, fake := newPlaidAPI(t)
	tok := api.login()

	r := api.do("POST", "/api/v1/plaid/sandbox/items", tok, "")
	var item struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, r.body, &item)

	fake.Mu.Lock()
	fake.SyncPages = []string{plaidtest.SyncPage("["+strings.Join([]string{
		plaidTxn("a", "10.00", "2026-11-01", "FOOD_AND_DRINK"),
		plaidTxn("b", "20.00", "2026-11-02", "TRAVEL"),
		plaidTxn("c", "-30.00", "2026-11-02", "INCOME"),
	}, ",")+"]", "", "", "", "c1", false)}
	fake.Mu.Unlock()

	syncPath := "/api/v1/plaid/items/" + itoa(item.ID) + "/sync"
	r = api.do("POST", syncPath, tok, "")
	if r.status != http.StatusOK || !strings.Contains(string(r.body), `"added":3`) || !strings.Contains(string(r.body), `"status":"ok"`) {
		t.Fatalf("sync: %d %s", r.status, r.body)
	}

	// Newest first, paginated.
	var page txnList
	mustJSON(t, api.do("GET", "/api/v1/transactions?limit=2", tok, "").body, &page)
	if len(page.Transactions) != 2 || page.NextCursor == nil {
		t.Fatalf("page 1: %+v", page)
	}
	if page.Transactions[0].Date != "2026-11-02" || page.Transactions[1].Date != "2026-11-02" {
		t.Fatalf("order: %+v", page.Transactions)
	}
	var page2 txnList
	mustJSON(t, api.do("GET", "/api/v1/transactions?limit=2&cursor="+*page.NextCursor, tok, "").body, &page2)
	if len(page2.Transactions) != 1 || page2.NextCursor != nil || page2.Transactions[0].Merchant == nil || *page2.Transactions[0].Merchant != "Shop a" {
		t.Fatalf("page 2: %+v", page2)
	}
	a := page2.Transactions[0]
	if a.AmountCents != -1000 || a.Name != "Shop a" || a.Description != "POS a" || a.Category == nil || a.Category.Name != "Food & Drink" {
		t.Fatalf("transaction a: %+v", a)
	}

	// Categories.
	var cats struct {
		Categories []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"categories"`
	}
	mustJSON(t, api.do("GET", "/api/v1/categories", tok, "").body, &cats)
	if len(cats.Categories) != 19 {
		t.Fatalf("categories = %d, want 19", len(cats.Categories))
	}
	var shopping int64
	for _, c := range cats.Categories {
		if c.Name == "General Merchandise" {
			shopping = c.ID
		}
	}

	// Edit the four user fields.
	path := "/api/v1/transactions/" + itoa(a.ID)
	r = api.do("PATCH", path, tok, `{"category_id":`+itoa(shopping)+`,"display_name":"  Groceries  ","notes":"weekly","hidden":true}`)
	var edited txnJSON
	mustJSON(t, r.body, &edited)
	if r.status != 200 || edited.Name != "Groceries" || edited.Category.Name != "General Merchandise" || !edited.CategoryOverridden ||
		*edited.Notes != "weekly" || !edited.Hidden || edited.AmountCents != -1000 {
		t.Fatalf("edit: %d %s", r.status, r.body)
	}

	// Hidden transactions drop out of the default list.
	mustJSON(t, api.do("GET", "/api/v1/transactions", tok, "").body, &page)
	if len(page.Transactions) != 2 {
		t.Fatalf("default list after hide: %d", len(page.Transactions))
	}
	mustJSON(t, api.do("GET", "/api/v1/transactions?include_hidden=true", tok, "").body, &page)
	if len(page.Transactions) != 3 {
		t.Fatalf("include_hidden: %d", len(page.Transactions))
	}

	// Null reverts the category to the bank's and clears the display name.
	r = api.do("PATCH", path, tok, `{"category_id":null,"display_name":null}`)
	mustJSON(t, r.body, &edited)
	if edited.Category.Name != "Food & Drink" || edited.CategoryOverridden || edited.DisplayName != nil || edited.Name != "Shop a" || *edited.Notes != "weekly" {
		t.Fatalf("revert: %s", r.body)
	}

	// Filters.
	mustJSON(t, api.do("GET", "/api/v1/transactions?from=2026-11-02&to=2026-11-02", tok, "").body, &page)
	if len(page.Transactions) != 2 {
		t.Fatalf("date filter: %d", len(page.Transactions))
	}
	mustJSON(t, api.do("GET", "/api/v1/transactions?include_hidden=true&category_id="+itoa(a.Category.ID), tok, "").body, &page)
	if len(page.Transactions) != 1 {
		t.Fatalf("category filter: %d", len(page.Transactions))
	}

	if r := api.do("GET", path, tok, ""); r.status != 200 {
		t.Fatalf("get: %d", r.status)
	}
}

func TestTransactionErrors(t *testing.T) {
	api, fake := newPlaidAPI(t)
	tok := api.login()
	r := api.do("POST", "/api/v1/plaid/sandbox/items", tok, "")
	var item struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, r.body, &item)
	fake.Mu.Lock()
	fake.SyncPages = []string{plaidtest.SyncPage("["+plaidTxn("a", "1", "2026-11-01", "OTHER")+"]", "", "", "", "c1", false)}
	fake.Mu.Unlock()
	api.do("POST", "/api/v1/plaid/items/"+itoa(item.ID)+"/sync", tok, "")
	var page txnList
	mustJSON(t, api.do("GET", "/api/v1/transactions", tok, "").body, &page)
	path := "/api/v1/transactions/" + itoa(page.Transactions[0].ID)

	tests := []struct {
		name, method, path, body string
		status                   int
		msgContains              string
	}{
		{"unauthenticated", "GET", "/api/v1/transactions", "", 401, ""},
		{"bank field is read-only", "PATCH", path, `{"amount_cents":1}`, 400, "cannot be changed"},
		{"unknown category", "PATCH", path, `{"category_id":9999}`, 400, "category_id"},
		{"category wrong type", "PATCH", path, `{"category_id":"food"}`, 400, "category_id"},
		{"hidden null", "PATCH", path, `{"hidden":null}`, 400, "hidden must be a boolean"},
		{"empty patch", "PATCH", path, `{}`, 400, "at least one"},
		{"long display name", "PATCH", path, `{"display_name":"` + strings.Repeat("x", 101) + `"}`, 400, "display_name"},
		{"missing transaction", "GET", "/api/v1/transactions/999", "", 404, ""},
		{"bad id", "GET", "/api/v1/transactions/abc", "", 404, ""},
		{"bad date filter", "GET", "/api/v1/transactions?from=11/01/2026", "", 400, "from"},
		{"from after to", "GET", "/api/v1/transactions?from=2026-12-01&to=2026-11-01", "", 400, "from"},
		{"bad limit", "GET", "/api/v1/transactions?limit=0", "", 400, "limit"},
		{"limit too big", "GET", "/api/v1/transactions?limit=501", "", 400, "limit"},
		{"bad cursor", "GET", "/api/v1/transactions?cursor=nope", "", 400, "cursor"},
		{"bad bool", "GET", "/api/v1/transactions?include_hidden=maybe", "", 400, "include_hidden"},
		{"sync missing item", "POST", "/api/v1/plaid/items/999/sync", "", 404, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := tok
			if tt.status == 401 {
				token = ""
			}
			r := api.do(tt.method, tt.path, token, tt.body)
			if r.status != tt.status || !strings.Contains(string(r.body), tt.msgContains) {
				t.Fatalf("%d %s", r.status, r.body)
			}
		})
	}
}

func TestSyncEndpointSurfacesLoginRequired(t *testing.T) {
	api, fake := newPlaidAPI(t)
	tok := api.login()
	r := api.do("POST", "/api/v1/plaid/sandbox/items", tok, "")
	var item struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, r.body, &item)
	fake.Mu.Lock()
	fake.Fail["/transactions/sync"] = "ITEM_LOGIN_REQUIRED"
	fake.Mu.Unlock()

	r = api.do("POST", "/api/v1/plaid/items/"+itoa(item.ID)+"/sync", tok, "")
	if r.status != http.StatusBadGateway || !strings.Contains(string(r.body), "log in again") {
		t.Fatalf("sync: %d %s", r.status, r.body)
	}
	if r := api.do("GET", "/api/v1/plaid/items", tok, ""); !strings.Contains(string(r.body), `"status":"login_required"`) {
		t.Fatalf("items: %s", r.body)
	}
	if strings.Contains(api.logs.String(), plaidtest.AccessToken) || strings.Contains(api.logs.String(), "Shop") {
		t.Fatal("logs contain secrets or transaction details")
	}
}

func plaidTxnOn(id, account, amount, date, primary, detailed string) string {
	return `{"transaction_id":"` + id + `","account_id":"` + account + `","amount":` + amount + `,"iso_currency_code":"USD",` +
		`"date":"` + date + `","name":"POS ` + id + `","pending":false,` +
		`"personal_finance_category":{"primary":"` + primary + `","detailed":"` + detailed + `"}}`
}

func TestTransfersAreMatchedAndClassified(t *testing.T) {
	api, fake := newPlaidAPI(t)
	tok := api.login()
	r := api.do("POST", "/api/v1/plaid/sandbox/items", tok, "")
	var item struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, r.body, &item)

	// Plaid amounts: positive = money out of the account.
	fake.Mu.Lock()
	fake.SyncPages = []string{plaidtest.SyncPage("["+strings.Join([]string{
		plaidTxnOn("pay-out", "acc-chk", "500.00", "2026-11-01", "LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT"),
		plaidTxnOn("pay-in", "acc-cc", "-500.00", "2026-11-03", "LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT"),
		plaidTxnOn("dinner", "acc-cc", "40.00", "2026-11-02", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT"),
		plaidTxnOn("zelle", "acc-chk", "25.00", "2026-11-04", "TRANSFER_OUT", "TRANSFER_OUT_ACCOUNT_TRANSFER"),
		plaidTxnOn("mortgage", "acc-chk", "1200.00", "2026-11-05", "LOAN_PAYMENTS", "LOAN_PAYMENTS_MORTGAGE_PAYMENT"),
		plaidTxnOn("mortgage-in", "acc-mtg", "-1200.00", "2026-11-06", "LOAN_PAYMENTS", "LOAN_PAYMENTS_MORTGAGE_PAYMENT"),
	}, ",")+"]", "", "", "", "c1", false)}
	fake.Mu.Unlock()
	if r := api.do("POST", "/api/v1/plaid/items/"+itoa(item.ID)+"/sync", tok, ""); r.status != 200 {
		t.Fatalf("sync: %d %s", r.status, r.body)
	}

	type txn struct {
		ID              int64  `json:"id"`
		Description     string `json:"description"`
		Flow            string `json:"flow"`
		TransferMatchID *int64 `json:"transfer_match_id"`
		Category        struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"category"`
	}
	load := func() map[string]txn {
		var page struct {
			Transactions []txn `json:"transactions"`
		}
		mustJSON(t, api.do("GET", "/api/v1/transactions", tok, "").body, &page)
		m := map[string]txn{}
		for _, x := range page.Transactions {
			m[strings.TrimPrefix(x.Description, "POS ")] = x
		}
		return m
	}
	got := load()
	want := map[string]string{
		"pay-out":     "transfer_internal",
		"pay-in":      "transfer_internal",
		"dinner":      "spending",
		"zelle":       "spending", // sent to a person: spending (owner decision, 2026-11-20)
		"mortgage":    "spending",
		"mortgage-in": "transfer_internal",
	}
	for k, w := range want {
		if got[k].Flow != w {
			t.Errorf("%s: flow = %q, want %q", k, got[k].Flow, w)
		}
	}
	if got["pay-out"].Category.Name != "Credit Card Payment" || got["pay-out"].Category.Kind != "transfer" {
		t.Errorf("card payment category: %+v", got["pay-out"].Category)
	}
	if m := got["pay-out"].TransferMatchID; m == nil || *m != got["pay-in"].ID {
		t.Errorf("card payment not paired: %+v", got["pay-out"])
	}
	if m := got["mortgage"].TransferMatchID; m == nil || *m != got["mortgage-in"].ID {
		t.Errorf("mortgage not paired: %+v", got["mortgage"])
	}
	if got["zelle"].TransferMatchID != nil {
		t.Errorf("zelle paired: %+v", got["zelle"])
	}

	// Recategorizing one side as spending breaks the pair.
	var shopping int64
	var cats struct {
		Categories []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"categories"`
	}
	mustJSON(t, api.do("GET", "/api/v1/categories", tok, "").body, &cats)
	for _, c := range cats.Categories {
		if c.Name == "General Merchandise" {
			shopping = c.ID
		}
	}
	r = api.do("PATCH", "/api/v1/transactions/"+itoa(got["pay-out"].ID), tok, `{"category_id":`+itoa(shopping)+`}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"flow":"spending"`) || !strings.Contains(string(r.body), `"transfer_match_id":null`) {
		t.Fatalf("override: %d %s", r.status, r.body)
	}
	got = load()
	if got["pay-in"].TransferMatchID != nil || got["pay-in"].Flow != "transfer_internal" {
		t.Errorf("other side after override: %+v", got["pay-in"])
	}

	// Reverting the category pairs them again.
	api.do("PATCH", "/api/v1/transactions/"+itoa(got["pay-out"].ID), tok, `{"category_id":null}`)
	got = load()
	if m := got["pay-out"].TransferMatchID; m == nil || *m != got["pay-in"].ID {
		t.Errorf("not re-paired after revert: %+v", got["pay-out"])
	}

	// A re-sync of the same data keeps exactly the same pairs.
	fake.Mu.Lock()
	fake.SyncPages = []string{plaidtest.SyncPage("", "["+plaidTxnOn("pay-in", "acc-cc", "-500.00", "2026-11-03", "LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT")+"]", "", "", "c2", false)}
	fake.Mu.Unlock()
	api.do("POST", "/api/v1/plaid/items/"+itoa(item.ID)+"/sync", tok, "")
	again := load()
	for k := range want {
		a, b := got[k].TransferMatchID, again[k].TransferMatchID
		if (a == nil) != (b == nil) || (a != nil && *a != *b) {
			t.Errorf("%s: pair changed on re-sync", k)
		}
	}
}
