package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"personalfinance/backend/internal/plaid/plaidtest"
)

type cashTxn struct {
	ID             int64  `json:"id"`
	Description    string `json:"description"`
	Name           string `json:"name"`
	Flow           string `json:"flow"`
	Counted        int64  `json:"counted_cents"`
	CashWithdrawal bool   `json:"cash_withdrawal"`
	CashLines      int64  `json:"cash_lines_cents"`
	CashLine       *struct {
		EntryID     int64  `json:"entry_id"`
		Description string `json:"description"`
	} `json:"cash_line"`
}

type cashEntryOut struct {
	ID           int64  `json:"id"`
	TagID        *int64 `json:"tag_id"`
	WithdrawalID *int64 `json:"withdrawal_id"`
	Category     *struct {
		Name string `json:"name"`
	} `json:"category"`
	Amount      int64  `json:"amount_cents"`
	Applied     int64  `json:"applied_cents"`
	Description string `json:"description"`
}

func cashTxns(e *ruleEnv) map[string]cashTxn {
	e.t.Helper()
	var page struct {
		Transactions []cashTxn `json:"transactions"`
	}
	mustJSON(e.t, e.api.do("GET", "/api/v1/transactions?include_hidden=true&include_removed=true&limit=500", e.tok, "").body, &page)
	m := map[string]cashTxn{}
	for _, x := range page.Transactions {
		m[x.Description] = x
	}
	return m
}

func withdrawalLines(e *ruleEnv, id int64) []cashEntryOut {
	e.t.Helper()
	var out struct {
		CashEntries []cashEntryOut `json:"cash_entries"`
	}
	r := e.api.do("GET", "/api/v1/transactions/"+itoa(id)+"/cash-entries", e.tok, "")
	if r.status != http.StatusOK {
		e.t.Fatalf("list cash lines: %d %s", r.status, r.body)
	}
	mustJSON(e.t, r.body, &out)
	return out.CashEntries
}

func (e *ruleEnv) addCash(id int64, body string) cashEntryOut {
	e.t.Helper()
	r := e.api.do("POST", "/api/v1/transactions/"+itoa(id)+"/cash-entries", e.tok, body)
	if r.status != http.StatusCreated {
		e.t.Fatalf("add cash %s: %d %s", body, r.status, r.body)
	}
	var out cashEntryOut
	mustJSON(e.t, r.body, &out)
	return out
}

// atm is a cash withdrawal from checking (Plaid: positive = money out).
func atm(id, amount, date string) string {
	return plaidTxnAt(id, "acc-chk", amount, date, "", "TRANSFER_OUT", "TRANSFER_OUT_WITHDRAWAL", false)
}

func TestCashLines(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(
		atm("atm", "200.00", "2026-11-28"),
		plaidTxnAt("dinner", "acc-cc", "30.00", "2026-11-12", "Joe's", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", false),
	)
	tx := cashTxns(e)
	w := tx["POS atm"]
	if !w.CashWithdrawal || tx["POS dinner"].CashWithdrawal || w.Flow != "spending" {
		t.Fatalf("withdrawal: %+v dinner: %+v", w, tx["POS dinner"])
	}
	travel, food := itoa(e.categoryID("Travel")), itoa(e.categoryID("Food & Drink"))

	// A line dated in December still counts in the withdrawal's month.
	taxi := e.addCash(w.ID, `{"date":"2026-12-02","amount_cents":6000,"description":" Taxi ","category_id":`+travel+`}`)
	e.addCash(w.ID, `{"date":"2026-11-29","amount_cents":8000,"description":"Street food","category_id":`+food+`,"notes":"night market"}`)
	if taxi.WithdrawalID == nil || *taxi.WithdrawalID != w.ID || taxi.TagID != nil || taxi.Category.Name != "Travel" ||
		taxi.Applied != 6000 || taxi.Description != "Taxi" {
		t.Errorf("taxi: %+v", taxi)
	}

	// $200 out: $60 travel + $80 food, the other $60 stays in Transfer Out.
	w = cashTxns(e)["POS atm"]
	if w.CashLines != 14000 || w.Counted != -6000 {
		t.Errorf("withdrawal with lines: %+v", w)
	}
	nov := monthReport(e, "2026-11")
	if nov.Totals.Spending != 23000 || spendingOf(nov, "Travel") != 6000 || spendingOf(nov, "Food & Drink") != 3000+8000 ||
		spendingOf(nov, "Transfer Out") != 6000 {
		t.Errorf("november: %+v %+v", nov.Totals, nov.Spending)
	}
	if dec := monthReport(e, "2026-12"); dec.Totals.Spending != 0 {
		t.Errorf("december: %+v", dec.Totals)
	}
	var detail struct {
		Total        int64     `json:"total_cents"`
		Transactions []cashTxn `json:"transactions"`
	}
	mustJSON(t, e.api.do("GET", "/api/v1/reports/monthly/transactions?month=2026-11&flow=spending&category_id="+travel, e.tok, "").body, &detail)
	if detail.Total != 6000 || len(detail.Transactions) != 1 || detail.Transactions[0].CashLine == nil ||
		detail.Transactions[0].CashLine.EntryID != taxi.ID || detail.Transactions[0].CashLine.Description != "Taxi" || detail.Transactions[0].ID != w.ID {
		t.Errorf("travel detail: %+v", detail)
	}

	// Lines can't add up to more than the withdrawal; a line needs an
	// expense category; only withdrawals take lines.
	for _, c := range []struct {
		id   int64
		body string
		want int
	}{
		{w.ID, `{"date":"2026-11-29","amount_cents":6001,"description":"Too much","category_id":` + food + `}`, http.StatusBadRequest},
		{w.ID, `{"date":"2026-11-29","amount_cents":100,"description":"No category"}`, http.StatusBadRequest},
		{w.ID, `{"date":"2026-11-29","amount_cents":100,"description":"Income","category_id":` + itoa(e.categoryID("Income")) + `}`, http.StatusBadRequest},
		{tx["POS dinner"].ID, `{"date":"2026-11-29","amount_cents":100,"description":"x","category_id":` + food + `}`, http.StatusBadRequest},
		{99999, `{"date":"2026-11-29","amount_cents":100,"description":"x","category_id":` + food + `}`, http.StatusNotFound},
	} {
		if r := e.api.do("POST", "/api/v1/transactions/"+itoa(c.id)+"/cash-entries", e.tok, c.body); r.status != c.want {
			t.Errorf("add %s: %d %s", c.body, r.status, r.body)
		}
	}
	entry := "/api/v1/cash-entries/" + itoa(taxi.ID)
	if r := e.api.do("PATCH", entry, e.tok, `{"amount_cents":12001}`); r.status != http.StatusBadRequest {
		t.Errorf("grow past the withdrawal: %d %s", r.status, r.body)
	}
	if r := e.api.do("PATCH", entry, e.tok, `{"category_id":null}`); r.status != http.StatusBadRequest {
		t.Errorf("clear a line's category: %d %s", r.status, r.body)
	}
	if r := e.api.do("PATCH", entry, e.tok, `{"amount_cents":12000,"category_id":`+food+`}`); r.status != http.StatusOK {
		t.Errorf("edit line: %d %s", r.status, r.body)
	}
	if nov := monthReport(e, "2026-11"); spendingOf(nov, "Travel") != 0 || spendingOf(nov, "Food & Drink") != 3000+20000 ||
		spendingOf(nov, "Transfer Out") != 0 || nov.Totals.Spending != 23000 {
		t.Errorf("after edit: %+v %+v", nov.Totals, nov.Spending)
	}

	// A category with cash entries can't be deleted.
	var custom struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, e.api.do("POST", "/api/v1/categories", e.tok, `{"name":"Tips","kind":"expense"}`).body, &custom)
	if r := e.api.do("PATCH", entry, e.tok, `{"category_id":`+itoa(custom.ID)+`}`); r.status != http.StatusOK {
		t.Fatalf("move to custom: %d %s", r.status, r.body)
	}
	if r := e.api.do("DELETE", "/api/v1/categories/"+itoa(custom.ID), e.tok, ""); r.status != http.StatusConflict ||
		!strings.Contains(string(r.body), "1 cash entry") {
		t.Errorf("delete used category: %d %s", r.status, r.body)
	}

	// Hiding the withdrawal stops its lines counting; they are kept.
	e.mustPatch(w.ID, `{"hidden":true}`)
	if nov := monthReport(e, "2026-11"); nov.Totals.Spending != 3000 {
		t.Errorf("hidden withdrawal: %+v %+v", nov.Totals, nov.Spending)
	}
	lines := withdrawalLines(e, w.ID)
	if len(lines) != 2 || lines[0].Applied != 0 || lines[1].Applied != 0 {
		t.Errorf("lines of hidden withdrawal: %+v", lines)
	}
	e.mustPatch(w.ID, `{"hidden":false}`)

	// Deleting a line gives its money back to the withdrawal.
	if r := e.api.do("DELETE", entry, e.tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete line: %d %s", r.status, r.body)
	}
	if nov := monthReport(e, "2026-11"); spendingOf(nov, "Transfer Out") != 12000 || spendingOf(nov, "Food & Drink") != 3000+8000 {
		t.Errorf("after delete: %+v", nov.Spending)
	}
}

// A withdrawal paid back in part holds only what is left; a tagged
// withdrawal's lines count in its tag's categories, once.
func TestCashLinesWithPaybackAndTag(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(
		atm("atm", "100.00", "2026-11-28"),
		plaidTxnAt("hotel", "acc-cc", "300.00", "2026-11-10", "Hilton", "TRAVEL", "TRAVEL_LODGING", false),
		plaidTxnAt("out", "acc-sav", "50.00", "2026-11-20", "", "TRANSFER_OUT", "TRANSFER_OUT_ACCOUNT_TRANSFER", false),
		zelleIn("sam", "40.00", "2026-12-02"),
		zelleIn("ana", "100.00", "2026-12-03"),
	)
	tx := cashTxns(e)
	w := tx["POS atm"]
	if !tx["POS out"].CashWithdrawal {
		t.Errorf("a Transfer Out from savings takes cash lines: %+v", tx["POS out"])
	}
	e.mustPatch(tx["POS sam"].ID, `{"payback_for_id":`+itoa(w.ID)+`}`)
	food := itoa(e.categoryID("Food & Drink"))
	if r := e.api.do("POST", "/api/v1/transactions/"+itoa(w.ID)+"/cash-entries", e.tok,
		`{"date":"2026-11-29","amount_cents":6001,"description":"x","category_id":`+food+`}`); r.status != http.StatusBadRequest {
		t.Errorf("more than what is left after the payback: %d %s", r.status, r.body)
	}
	e.addCash(w.ID, `{"date":"2026-11-29","amount_cents":6000,"description":"Food","category_id":`+food+`}`)
	if w := cashTxns(e)["POS atm"]; w.Counted != 0 || w.CashLines != 6000 {
		t.Errorf("paid back and split: %+v", w)
	}

	// Tag the withdrawal and the hotel: the trip's spending is 300 travel +
	// 60 food (the lines follow the withdrawal's tag) + 0 Transfer Out.
	for _, d := range []string{"POS atm", "POS hotel", "POS ana"} {
		e.mustPatch(tx[d].ID, `{"tag_name":"Trip"}`)
	}
	tagID := listTags(e)["Trip"].ID
	var rep tagReportOut
	mustJSON(t, e.api.do("GET", "/api/v1/reports/tags/"+itoa(tagID)+"?include_cash=true", e.tok, "").body, &rep)
	got := map[string]int64{}
	for _, c := range rep.Categories {
		got[c.Category.Name] = c.Amount
	}
	if rep.Spending != 36000 || got["Travel"] != 30000 || got["Food & Drink"] != 6000 || got["Transfer Out"] != 0 || len(rep.CashEntries) != 0 {
		t.Errorf("tag report: %+v", rep)
	}

	// Ana's tag payback is split over the same spending: 100 of 360 ->
	// 83.33 travel and 16.67 food.
	e.mustPatch(tx["POS ana"].ID, `{"payback_tag":true}`)
	var ana paybackTxn
	for _, x := range paybackTxns(e) {
		if x.Description == "POS ana" {
			ana = x
		}
	}
	if ana.Payback == nil || len(ana.Payback.Parts) != 2 || ana.Payback.Parts[0].Category.Name != "Travel" ||
		ana.Payback.Parts[0].Cents != 8333 || ana.Payback.Parts[1].Cents != 1667 {
		t.Errorf("ana: %+v", ana.Payback)
	}
}

func TestCashLinesSurvivePosting(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(plaidTxnAt("atm-p", "acc-chk", "80.00", "2026-11-28", "", "TRANSFER_OUT", "TRANSFER_OUT_WITHDRAWAL", true))
	pending := cashTxns(e)["POS atm-p"]
	e.addCash(pending.ID, `{"date":"2026-11-28","amount_cents":2000,"description":"Tip","category_id":`+itoa(e.categoryID("Food & Drink"))+`}`)

	posted := strings.Replace(plaidTxnAt("atm", "acc-chk", "80.00", "2026-11-29", "", "TRANSFER_OUT", "TRANSFER_OUT_WITHDRAWAL", false),
		`"pending":false,`, `"pending":false,"pending_transaction_id":"atm-p",`, 1)
	e.cursor++
	e.fake.Mu.Lock()
	e.fake.SyncPages = []string{plaidtest.SyncPage("["+posted+"]", "", `[{"transaction_id":"atm-p"}]`, "", "c"+itoa(int64(e.cursor)), false)}
	e.fake.Mu.Unlock()
	if r := e.api.do("POST", "/api/v1/plaid/items/"+itoa(e.itemID)+"/sync", e.tok, ""); r.status != http.StatusOK {
		t.Fatalf("sync: %d %s", r.status, r.body)
	}
	tx := cashTxns(e)
	if w := tx["POS atm"]; w.CashLines != 2000 || len(withdrawalLines(e, w.ID)) != 1 {
		t.Errorf("posted: %+v", w)
	}
	if p := tx["POS atm-p"]; p.CashLines != 0 || len(withdrawalLines(e, p.ID)) != 0 {
		t.Errorf("pending: %+v", p)
	}
}
