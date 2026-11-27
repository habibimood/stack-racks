package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"personalfinance/backend/internal/plaid/plaidtest"
)

type tagOut struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	TransactionCount int64  `json:"transaction_count"`
	CashEntryCount   int64  `json:"cash_entry_count"`
}

type taggedTxn struct {
	ID          int64  `json:"id"`
	AccountID   int64  `json:"account_id"`
	Description string `json:"description"`
	Hidden      bool   `json:"hidden"`
	Category    *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"category"`
	Tag *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"tag"`
}

// taggedTxns lists transactions (hidden ones too) keyed by bank description.
func taggedTxns(e *ruleEnv, query string) map[string]taggedTxn {
	e.t.Helper()
	var page struct {
		Transactions []taggedTxn `json:"transactions"`
	}
	r := e.api.do("GET", "/api/v1/transactions?include_hidden=true"+query, e.tok, "")
	if r.status != 200 {
		e.t.Fatalf("list: %d %s", r.status, r.body)
	}
	mustJSON(e.t, r.body, &page)
	m := map[string]taggedTxn{}
	for _, x := range page.Transactions {
		m[x.Description] = x
	}
	return m
}

func listTags(e *ruleEnv) map[string]tagOut {
	e.t.Helper()
	var out struct {
		Tags []tagOut `json:"tags"`
	}
	mustJSON(e.t, e.api.do("GET", "/api/v1/tags", e.tok, "").body, &out)
	m := map[string]tagOut{}
	for _, t := range out.Tags {
		m[t.Name] = t
	}
	return m
}

func accountIDs(e *ruleEnv) map[string]int64 {
	e.t.Helper()
	var out struct {
		Accounts []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"accounts"`
	}
	mustJSON(e.t, e.api.do("GET", "/api/v1/accounts", e.tok, "").body, &out)
	m := map[string]int64{}
	for _, a := range out.Accounts {
		m[a.Name] = a.ID
	}
	return m
}

func TestTagsCRUD(t *testing.T) {
	e := newRuleEnv(t)
	api, tok := e.api, e.tok

	r := api.do("POST", "/api/v1/tags", tok, `{"name":"  New   York Trip "}`)
	var trip tagOut
	mustJSON(t, r.body, &trip)
	if r.status != http.StatusCreated || trip.Name != "New York Trip" {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	for body, want := range map[string]int{
		`{"name":"new york trip"}`: http.StatusConflict, // unique ignoring case
		`{"name":"   "}`:           http.StatusBadRequest,
		`{}`:                       http.StatusBadRequest,
		`{"name":"` + strings.Repeat("x", 51) + `"}`: http.StatusBadRequest,
		`{"name":"ok","color":"#fff"}`:               http.StatusBadRequest, // unknown field
	} {
		if r := api.do("POST", "/api/v1/tags", tok, body); r.status != want {
			t.Errorf("create %s: %d, want %d (%s)", body, r.status, want, r.body)
		}
	}

	mustJSON(t, api.do("POST", "/api/v1/tags", tok, `{"name":"Work"}`).body, new(tagOut))
	path := "/api/v1/tags/" + itoa(trip.ID)
	if r := api.do("PATCH", path, tok, `{"name":"NYC 2026"}`); r.status != 200 || !strings.Contains(string(r.body), `"name":"NYC 2026"`) {
		t.Fatalf("rename: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", path, tok, `{"name":"nyc 2026"}`); r.status != 200 {
		t.Errorf("re-case own name: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", path, tok, `{"name":"WORK"}`); r.status != http.StatusConflict {
		t.Errorf("rename onto another tag: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", "/api/v1/tags/999", tok, `{"name":"x"}`); r.status != http.StatusNotFound {
		t.Errorf("rename missing: %d", r.status)
	}
	if got := listTags(e); len(got) != 2 || got["nyc 2026"].ID != trip.ID || got["Work"].ID == 0 {
		t.Errorf("list: %+v", got)
	}
	if r := api.do("DELETE", "/api/v1/tags/999", tok, ""); r.status != http.StatusNotFound {
		t.Errorf("delete missing: %d", r.status)
	}
}

func TestTagOnTransaction(t *testing.T) {
	e := reportFixture(t)
	api, tok := e.api, e.tok
	txns := taggedTxns(e, "")
	sb, refund := txns["POS sb"], txns["POS refund"]
	if sb.Tag != nil {
		t.Fatalf("untagged by default: %+v", sb.Tag)
	}

	// A new name creates the tag; the same name in another case reuses it.
	r := e.patch(sb.ID, `{"tag_name":" Coffee  Run "}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"tag":{"id":`) || !strings.Contains(string(r.body), `"name":"Coffee Run"}`) {
		t.Fatalf("tag by new name: %d %s", r.status, r.body)
	}
	if r := e.patch(refund.ID, `{"tag_name":"coffee run"}`); r.status != 200 {
		t.Fatalf("tag by existing name: %d %s", r.status, r.body)
	}
	tags := listTags(e)
	if len(tags) != 1 || tags["Coffee Run"].TransactionCount != 2 {
		t.Fatalf("one tag on two transactions: %+v", tags)
	}
	coffee := tags["Coffee Run"].ID

	// Filter the list by tag.
	if got := taggedTxns(e, "&tag_id="+itoa(coffee)); len(got) != 2 || got["POS sb"].Tag == nil || got["POS sb"].Tag.ID != coffee {
		t.Errorf("filter by tag: %+v", got)
	}

	// tag_id picks a tag; null removes it; other edits leave it alone.
	oct := taggedTxns(e, "")["POS oct"]
	if r := e.patch(oct.ID, `{"tag_id":`+itoa(coffee)+`}`); r.status != 200 {
		t.Fatalf("tag by id: %d %s", r.status, r.body)
	}
	if r := e.patch(oct.ID, `{"notes":"latte"}`); r.status != 200 || !strings.Contains(string(r.body), `"name":"Coffee Run"`) {
		t.Errorf("notes edit kept the tag: %d %s", r.status, r.body)
	}
	if r := e.patch(oct.ID, `{"tag_id":null}`); r.status != 200 || !strings.Contains(string(r.body), `"tag":null`) {
		t.Errorf("clear tag: %d %s", r.status, r.body)
	}

	for _, body := range []string{
		`{"tag_id":999}`, `{"tag_id":0}`, `{"tag_id":"x"}`, `{"tag_name":null}`, `{"tag_name":"  "}`,
		`{"tag_name":"` + strings.Repeat("y", 51) + `"}`, `{"tag_id":` + itoa(coffee) + `,"tag_name":"Other"}`,
	} {
		if r := e.patch(oct.ID, body); r.status != http.StatusBadRequest {
			t.Errorf("%s: %d %s", body, r.status, r.body)
		}
	}
	if got := listTags(e); len(got) != 1 {
		t.Errorf("refused edits created tags: %+v", got)
	}
	if r := api.do("GET", "/api/v1/transactions?tag_id=x", tok, ""); r.status != http.StatusBadRequest {
		t.Errorf("bad tag_id filter: %d", r.status)
	}

	// Deleting the tag untags its transactions.
	if r := api.do("DELETE", "/api/v1/tags/"+itoa(coffee), tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	for name, x := range taggedTxns(e, "") {
		if x.Tag != nil {
			t.Errorf("%s still tagged after delete", name)
		}
	}
}

func TestTagSurvivesPosting(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(plaidTxnAt("p1", "acc-cc", "30.00", "2026-11-03", "Diner", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", true))
	pending := taggedTxns(e, "")["POS p1"]
	if r := e.patch(pending.ID, `{"tag_name":"Trip"}`); r.status != 200 {
		t.Fatalf("tag pending: %d %s", r.status, r.body)
	}

	posted := strings.Replace(
		plaidTxnAt("t1", "acc-cc", "32.00", "2026-11-04", "Diner", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", false),
		`"pending":false`, `"pending":false,"pending_transaction_id":"p1"`, 1)
	e.fake.Mu.Lock()
	e.fake.SyncPages = []string{plaidtest.SyncPage("["+posted+"]", "", `[{"transaction_id":"p1","account_id":"acc-cc"}]`, "", "c-post", false)}
	e.fake.Mu.Unlock()
	if r := e.api.do("POST", "/api/v1/plaid/items/"+itoa(e.itemID)+"/sync", e.tok, ""); r.status != 200 {
		t.Fatalf("sync: %d %s", r.status, r.body)
	}
	got := taggedTxns(e, "")
	if x, ok := got["POS t1"]; !ok || x.Tag == nil || x.Tag.Name != "Trip" {
		t.Fatalf("posted transaction lost the tag: %+v", got)
	}
	if listTags(e)["Trip"].TransactionCount != 1 {
		t.Errorf("removed pending still counted: %+v", listTags(e))
	}
}

func TestBulkEdit(t *testing.T) {
	e := reportFixture(t)
	api, tok := e.api, e.tok
	txns := taggedTxns(e, "")
	sb, refund, oct, zelle := txns["POS sb"], txns["POS refund"], txns["POS oct"], txns["POS zelle-out"]
	travel := e.categoryID("Travel")
	bulk := func(body string) resp {
		return api.do("POST", "/api/v1/transactions/bulk", tok, body)
	}
	ids := `[` + itoa(sb.ID) + `,` + itoa(zelle.ID) + `,` + itoa(oct.ID) + `,` + itoa(sb.ID) + `]` // duplicate on purpose

	// Mixed categories (Food & Drink, Transfer Out) all become Travel, and a
	// new tag name creates one tag for all of them.
	r := bulk(`{"transaction_ids":` + ids + `,"category_id":` + itoa(travel) + `,"tag_name":"Vegas"}`)
	if r.status != 200 || strings.TrimSpace(string(r.body)) != `{"updated":3}` {
		t.Fatalf("bulk: %d %s", r.status, r.body)
	}
	txns = taggedTxns(e, "")
	for _, name := range []string{"POS sb", "POS zelle-out", "POS oct"} {
		x := txns[name]
		if x.Category == nil || x.Category.ID != travel || x.Tag == nil || x.Tag.Name != "Vegas" {
			t.Errorf("%s: category %+v tag %+v", name, x.Category, x.Tag)
		}
	}
	if x := txns["POS refund"]; x.Category.Name != "Food & Drink" || x.Tag != nil {
		t.Errorf("unselected transaction changed: %+v", x)
	}
	if tags := listTags(e); len(tags) != 1 || tags["Vegas"].TransactionCount != 3 {
		t.Errorf("tags after bulk: %+v", tags)
	}

	// Hide, then revert categories to the bank's with null.
	if r := bulk(`{"transaction_ids":[` + itoa(refund.ID) + `],"hidden":true}`); r.status != 200 {
		t.Fatalf("bulk hide: %d %s", r.status, r.body)
	}
	if r := bulk(`{"transaction_ids":[` + itoa(sb.ID) + `],"category_id":null,"tag_id":null}`); r.status != 200 {
		t.Fatalf("bulk revert: %d %s", r.status, r.body)
	}
	txns = taggedTxns(e, "")
	if !txns["POS refund"].Hidden {
		t.Errorf("refund not hidden")
	}
	if x := txns["POS sb"]; x.Category.Name != "Food & Drink" || x.Tag != nil {
		t.Errorf("revert: %+v", x)
	}

	// All or nothing: an unknown id changes nothing.
	r = bulk(`{"transaction_ids":[` + itoa(oct.ID) + `,99999],"hidden":true}`)
	if r.status != http.StatusBadRequest || !strings.Contains(errMessage(t, r), "99999") {
		t.Errorf("unknown id: %d %s", r.status, r.body)
	}
	if taggedTxns(e, "")["POS oct"].Hidden {
		t.Errorf("partial bulk edit was applied")
	}

	many := make([]string, 501)
	for i := range many {
		many[i] = itoa(int64(i + 1))
	}
	for _, body := range []string{
		`{"transaction_ids":[],"hidden":true}`,
		`{"transaction_ids":[` + strings.Join(many, ",") + `],"hidden":true}`,
		`{"transaction_ids":[0],"hidden":true}`,
		`{"hidden":true}`,
		`{"transaction_ids":"1","hidden":true}`,
		`{"transaction_ids":[` + itoa(oct.ID) + `]}`,
		`{"transaction_ids":[` + itoa(oct.ID) + `],"notes":"x"}`,
		`{"transaction_ids":[` + itoa(oct.ID) + `],"display_name":"x"}`,
		`{"transaction_ids":[` + itoa(oct.ID) + `],"category_id":1,"create_rule":true}`,
		`{"transaction_ids":[` + itoa(oct.ID) + `],"category_id":99999}`,
		`{"transaction_ids":[` + itoa(oct.ID) + `],"amount_cents":1}`,
	} {
		if r := bulk(body); r.status != http.StatusBadRequest {
			t.Errorf("%.80s: %d %s", body, r.status, r.body)
		}
	}
	var rules struct {
		Rules []any `json:"rules"`
	}
	mustJSON(t, api.do("GET", "/api/v1/rules", tok, "").body, &rules)
	if len(rules.Rules) != 0 {
		t.Errorf("bulk edit created rules: %+v", rules.Rules)
	}
}

type tagReportOut struct {
	IncludeCash bool  `json:"include_cash"`
	Spending    int64 `json:"spending_cents"`
	Cash        int64 `json:"cash_cents"`
	Total       int64 `json:"total_cents"`
	Categories  []struct {
		Category *struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"category"`
		Amount int64 `json:"amount_cents"`
		Count  int   `json:"transaction_count"`
	} `json:"categories"`
	Transactions []taggedTxn `json:"transactions"`
	CashEntries  []struct {
		ID          int64   `json:"id"`
		Amount      int64   `json:"amount_cents"`
		Description string  `json:"description"`
		Notes       *string `json:"notes"`
	} `json:"cash_entries"`
}

func TestTagReportAndCash(t *testing.T) {
	e := reportFixture(t)
	api, tok := e.api, e.tok
	txns := taggedTxns(e, "")
	accts := accountIDs(e)
	card, checking := accts["Plaid Credit Card"], accts["Plaid Checking"]
	if card == 0 || checking == 0 {
		t.Fatalf("accounts: %+v", accts)
	}

	var ids []string
	for _, name := range []string{"POS sb", "POS refund", "POS zelle-out", "POS pay", "POS ccp-out", "POS hide-me"} {
		ids = append(ids, itoa(txns[name].ID))
	}
	if r := api.do("POST", "/api/v1/transactions/bulk", tok, `{"transaction_ids":[`+strings.Join(ids, ",")+`],"tag_name":"Trip"}`); r.status != 200 {
		t.Fatalf("tag: %d %s", r.status, r.body)
	}
	trip := listTags(e)["Trip"].ID
	report := func(query string) tagReportOut {
		t.Helper()
		r := api.do("GET", "/api/v1/reports/tags/"+itoa(trip)+query, tok, "")
		if r.status != 200 {
			t.Fatalf("report %s: %d %s", query, r.status, r.body)
		}
		var out tagReportOut
		mustJSON(t, r.body, &out)
		return out
	}

	// Spending counts like the monthly report: 40 - 10 refund on the card,
	// 25 Zelle sent from checking. The paycheck (income), the paired card
	// payment, and the hidden purchase don't count; hidden isn't listed.
	rep := report("")
	if rep.Spending != 5500 || rep.Cash != 0 || rep.Total != 5500 || rep.IncludeCash {
		t.Fatalf("totals: %+v", rep)
	}
	if len(rep.Transactions) != 5 {
		t.Errorf("listed %d transactions, want 5 (hidden left out)", len(rep.Transactions))
	}
	// By category, largest first: the card's 40 - 10 refund in Food & Drink,
	// the Zelle in Transfer Out.
	if c := rep.Categories; len(c) != 2 || c[0].Category == nil || c[0].Category.Name != "Food & Drink" || c[0].Amount != 3000 || c[0].Count != 2 ||
		c[1].Category == nil || c[1].Category.Name != "Transfer Out" || c[1].Amount != 2500 || c[1].Count != 1 {
		t.Errorf("categories: %+v", rep.Categories)
	}
	if rep := report("?account_id=" + itoa(card)); rep.Spending != 3000 || len(rep.Transactions) != 2 || len(rep.Categories) != 1 {
		t.Errorf("card only: %+v", rep)
	}
	if rep := report("?account_id=" + itoa(card) + "&account_id=" + itoa(checking)); rep.Spending != 5500 {
		t.Errorf("both accounts: %+v", rep)
	}

	// Cash entries.
	cashPath := "/api/v1/tags/" + itoa(trip) + "/cash-entries"
	r := api.do("POST", cashPath, tok, `{"date":"2026-11-04","amount_cents":1250,"description":" Taxi ","notes":"to airport"}`)
	if r.status != http.StatusCreated || !strings.Contains(string(r.body), `"description":"Taxi"`) {
		t.Fatalf("create cash: %d %s", r.status, r.body)
	}
	var taxi struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, r.body, &taxi)
	for _, body := range []string{
		`{"amount_cents":100,"description":"x"}`,
		`{"date":"2026-11-04","description":"x"}`,
		`{"date":"2026-11-04","amount_cents":100}`,
		`{"date":"11/04/2026","amount_cents":100,"description":"x"}`,
		`{"date":"2026-11-04","amount_cents":0,"description":"x"}`,
		`{"date":"2026-11-04","amount_cents":-5,"description":"x"}`,
		`{"date":"2026-11-04","amount_cents":1.5,"description":"x"}`,
		`{"date":"2026-11-04","amount_cents":100,"description":"  "}`,
		`{"date":"2026-11-04","amount_cents":100,"description":"x","account_id":1}`,
	} {
		if r := api.do("POST", cashPath, tok, body); r.status != http.StatusBadRequest {
			t.Errorf("cash %s: %d %s", body, r.status, r.body)
		}
	}
	if r := api.do("POST", "/api/v1/tags/999/cash-entries", tok, `{"date":"2026-11-04","amount_cents":100,"description":"x"}`); r.status != http.StatusNotFound {
		t.Errorf("cash on missing tag: %d", r.status)
	}

	rep = report("?include_cash=true")
	if !rep.IncludeCash || rep.Cash != 1250 || rep.Total != 6750 || len(rep.CashEntries) != 1 || rep.CashEntries[0].Description != "Taxi" {
		t.Errorf("with cash: %+v", rep)
	}
	if rep := report("?include_cash=false"); rep.Total != 5500 || len(rep.CashEntries) != 0 {
		t.Errorf("without cash: %+v", rep)
	}
	if r := api.do("GET", "/api/v1/reports/tags/"+itoa(trip)+"?include_cash=maybe", tok, ""); r.status != http.StatusBadRequest {
		t.Errorf("bad include_cash: %d", r.status)
	}
	if r := api.do("GET", "/api/v1/reports/tags/"+itoa(trip)+"?account_id=x", tok, ""); r.status != http.StatusBadRequest {
		t.Errorf("bad account_id: %d", r.status)
	}
	if r := api.do("GET", "/api/v1/reports/tags/999", tok, ""); r.status != http.StatusNotFound {
		t.Errorf("missing tag: %d", r.status)
	}

	// Edit and clear notes; the report follows.
	entry := "/api/v1/cash-entries/" + itoa(taxi.ID)
	if r := api.do("PATCH", entry, tok, `{"amount_cents":2000,"notes":null}`); r.status != 200 || !strings.Contains(string(r.body), `"notes":null`) {
		t.Fatalf("edit cash: %d %s", r.status, r.body)
	}
	for _, body := range []string{`{}`, `{"amount_cents":0}`, `{"notes":5}`, `{"tag_id":1}`} {
		if r := api.do("PATCH", entry, tok, body); r.status != http.StatusBadRequest {
			t.Errorf("edit cash %s: %d %s", body, r.status, r.body)
		}
	}
	if rep := report("?include_cash=true"); rep.Total != 7500 {
		t.Errorf("after edit: %+v", rep)
	}

	// Cash never reaches the monthly report or budgets.
	var monthly monthlyReport
	mustJSON(t, api.do("GET", "/api/v1/reports/monthly?month=2026-11", tok, "").body, &monthly)
	if monthly.Totals.Spending != 7000 {
		t.Errorf("monthly spending = %d, want 7000 (cash must not count)", monthly.Totals.Spending)
	}

	if r := api.do("DELETE", entry, tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete cash: %d", r.status)
	}
	if r := api.do("DELETE", entry, tok, ""); r.status != http.StatusNotFound {
		t.Errorf("delete again: %d", r.status)
	}
	if r := api.do("PATCH", entry, tok, `{"amount_cents":1}`); r.status != http.StatusNotFound {
		t.Errorf("edit deleted: %d", r.status)
	}

	// Deleting a tag deletes its cash entries.
	mustJSON(t, api.do("POST", cashPath, tok, `{"date":"2026-11-05","amount_cents":500,"description":"Tip"}`).body, &taxi)
	if listTags(e)["Trip"].CashEntryCount != 1 {
		t.Errorf("cash count: %+v", listTags(e))
	}
	if r := api.do("DELETE", "/api/v1/tags/"+itoa(trip), tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete tag: %d", r.status)
	}
	if r := api.do("PATCH", "/api/v1/cash-entries/"+itoa(taxi.ID), tok, `{"amount_cents":1}`); r.status != http.StatusNotFound {
		t.Errorf("cash entry outlived its tag: %d", r.status)
	}
}
