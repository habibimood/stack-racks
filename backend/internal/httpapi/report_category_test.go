package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

type categoryDetail struct {
	Month        string `json:"month"`
	Flow         string `json:"flow"`
	Total        int64  `json:"total_cents"`
	Transactions []struct {
		Description string `json:"description"`
		Amount      int64  `json:"amount_cents"`
		Merchant    string `json:"merchant_name"`
		Flow        string `json:"flow"`
	} `json:"transactions"`
}

func TestMonthlyCategoryTransactions(t *testing.T) {
	e := reportFixture(t)
	api, tok := e.api, e.tok
	// A transaction Plaid sends without a category stays uncategorized.
	e.sync(`{"transaction_id":"odd","account_id":"acc-cc","amount":12.00,"iso_currency_code":"USD",` +
		`"date":"2026-11-20","name":"POS odd","merchant_name":"Mystery","pending":false}`)

	get := func(query string) categoryDetail {
		t.Helper()
		r := api.do("GET", "/api/v1/reports/monthly/transactions?"+query, tok, "")
		if r.status != http.StatusOK {
			t.Fatalf("%s: %d %s", query, r.status, r.body)
		}
		var d categoryDetail
		mustJSON(t, r.body, &d)
		return d
	}
	descs := func(d categoryDetail) string {
		var s []string
		for _, x := range d.Transactions {
			s = append(s, x.Description)
		}
		return strings.Join(s, ",")
	}

	// Food & Drink: the purchase, the pending one, and the refund, newest
	// first; other months are left out. The total matches the report.
	food := get("month=2026-11&flow=spending&category_id=" + itoa(e.categoryID("Food & Drink")))
	if food.Month != "2026-11" || food.Flow != "spending" || food.Total != 4500 ||
		descs(food) != "POS bb,POS refund,POS sb" || food.Transactions[1].Amount != 1000 || food.Transactions[0].Merchant != "Blue Bottle" {
		t.Errorf("food: %+v", food)
	}

	// Card payments are transfers and the hidden purchase counts nowhere, so
	// their categories have nothing behind them as spending.
	for _, name := range []string{"Loan Payments", "General Merchandise"} {
		if d := get("month=2026-11&flow=spending&category_id=" + itoa(e.categoryID(name))); d.Total != 0 || len(d.Transactions) != 0 {
			t.Errorf("%s: %+v", name, d)
		}
	}

	income := get("month=2026-11&flow=income&category_id=" + itoa(e.categoryID("Income")))
	if income.Total != 500000 || descs(income) != "POS pay" {
		t.Errorf("income: %+v", income)
	}

	// Uncategorized matches the report's null-category entry.
	var rep monthlyReport
	mustJSON(t, api.do("GET", "/api/v1/reports/monthly?month=2026-11", tok, "").body, &rep)
	var reportNone int64 = -1
	for _, c := range rep.Spending {
		if c.Category.Name == "" {
			reportNone = c.Amount
		}
	}
	none := get("month=2026-11&flow=spending&category_id=none")
	if reportNone != 1200 || none.Total != 1200 || descs(none) != "POS odd" {
		t.Errorf("uncategorized: report %d, detail %+v", reportNone, none)
	}

	// An unknown category or empty month is an empty list.
	if d := get("month=2026-11&flow=spending&category_id=99999"); d.Total != 0 || d.Transactions == nil || len(d.Transactions) != 0 {
		t.Errorf("unknown category: %+v", d)
	}

	for _, q := range []string{
		"flow=spending&category_id=none",
		"month=2026-13&flow=spending&category_id=none",
		"month=2026-11&category_id=none",
		"month=2026-11&flow=transfer_internal&category_id=none",
		"month=2026-11&flow=spending",
		"month=2026-11&flow=spending&category_id=0",
		"month=2026-11&flow=spending&category_id=food",
	} {
		if r := api.do("GET", "/api/v1/reports/monthly/transactions?"+q, tok, ""); r.status != http.StatusBadRequest {
			t.Errorf("%s: %d %s", q, r.status, r.body)
		}
	}

	for _, s := range []string{"Blue Bottle", "Mystery", "4500"} {
		if strings.Contains(api.logs.String(), s) {
			t.Errorf("logs contain %q", s)
		}
	}
}
