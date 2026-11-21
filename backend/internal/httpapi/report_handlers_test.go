package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// plaidTxnAt is a Plaid transaction with an explicit date and pending flag.
// Plaid amounts: positive = money out.
func plaidTxnAt(id, account, amount, date, merchant, primary, detailed string, pending bool) string {
	p := "false"
	if pending {
		p = "true"
	}
	m := ""
	if merchant != "" {
		m = `"merchant_name":"` + merchant + `",`
	}
	return `{"transaction_id":"` + id + `","account_id":"` + account + `","amount":` + amount + `,"iso_currency_code":"USD",` +
		`"date":"` + date + `","name":"POS ` + id + `",` + m + `"pending":` + p + `,` +
		`"personal_finance_category":{"primary":"` + primary + `","detailed":"` + detailed + `"}}`
}

type totals struct {
	Income   int64 `json:"income_cents"`
	Spending int64 `json:"spending_cents"`
	Savings  int64 `json:"net_savings_cents"`
	Sent     int64 `json:"sent_to_people_cents"`
	Received int64 `json:"received_from_people_cents"`
	CashFlow int64 `json:"net_cash_flow_cents"`
}

type monthlyReport struct {
	Month    string `json:"month"`
	Totals   totals `json:"totals"`
	Spending []struct {
		Category struct {
			Name string `json:"name"`
		} `json:"category"`
		Amount int64 `json:"amount_cents"`
		Count  int   `json:"transaction_count"`
	} `json:"spending_by_category"`
	Income []struct {
		Amount int64 `json:"amount_cents"`
	} `json:"income_by_category"`
	Accounts []struct {
		ID       int64  `json:"account_id"`
		Type     string `json:"type"`
		Color    string `json:"color"`
		Spending int64  `json:"spending_cents"`
		Income   int64  `json:"income_cents"`
	} `json:"accounts"`
	Merchants []struct {
		Name     string `json:"name"`
		Spending int64  `json:"spending_cents"`
		Count    int    `json:"transaction_count"`
	} `json:"top_merchants"`
	Trend []struct {
		Month string `json:"month"`
		totals
	} `json:"trend"`
}

func reportFixture(t *testing.T) *ruleEnv {
	e := newRuleEnv(t)
	e.sync(
		plaidTxnAt("sb", "acc-cc", "40.00", "2026-11-03", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", false),
		plaidTxnAt("bb", "acc-cc", "15.00", "2026-11-28", "Blue Bottle", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", true), // pending
		plaidTxnAt("refund", "acc-cc", "-10.00", "2026-11-05", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", false),
		plaidTxnAt("pay", "acc-chk", "-5000.00", "2026-11-01", "", "INCOME", "INCOME_SALARY", false),
		plaidTxnAt("ccp-out", "acc-chk", "800.00", "2026-11-10", "", "LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT", false),
		plaidTxnAt("ccp-in", "acc-cc", "-800.00", "2026-11-11", "", "LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT", false),
		plaidTxnAt("zelle-out", "acc-chk", "25.00", "2026-11-16", "", "TRANSFER_OUT", "TRANSFER_OUT_ACCOUNT_TRANSFER", false),
		plaidTxnAt("zelle-in", "acc-chk", "-40.00", "2026-11-17", "", "TRANSFER_IN", "TRANSFER_IN_ACCOUNT_TRANSFER", false),
		plaidTxnAt("hide-me", "acc-cc", "999.99", "2026-11-18", "Jewelry", "GENERAL_MERCHANDISE", "GENERAL_MERCHANDISE_OTHER", false),
		plaidTxnAt("oct", "acc-cc", "100.00", "2026-10-15", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", false),
		plaidTxnAt("dec", "acc-cc", "7.00", "2026-12-01", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", false),
	)
	if r := e.patch(e.txns()["POS hide-me"].ID, `{"hidden":true}`); r.status != 200 {
		t.Fatalf("hide: %d %s", r.status, r.body)
	}
	return e
}

func TestMonthlyReport(t *testing.T) {
	e := reportFixture(t)
	api, tok := e.api, e.tok

	r := api.do("GET", "/api/v1/reports/monthly?month=2026-11", tok, "")
	var rep monthlyReport
	mustJSON(t, r.body, &rep)
	if r.status != 200 || rep.Month != "2026-11" {
		t.Fatalf("report: %d %s", r.status, r.body)
	}
	// Spending: 40 + 15 (pending) - 10 (refund) on the card, plus the 25 Zelle
	// sent to a person. The paired card payment, hidden purchase, and other
	// months are not spending; the Zelle received is cash flow, not income.
	want := totals{Income: 500000, Spending: 7000, Savings: 493000, Sent: 0, Received: 4000, CashFlow: 493000 + 4000}
	if rep.Totals != want {
		t.Fatalf("totals = %+v, want %+v", rep.Totals, want)
	}
	if len(rep.Spending) != 2 || rep.Spending[0].Category.Name != "Food & Drink" || rep.Spending[0].Amount != 4500 || rep.Spending[0].Count != 3 ||
		rep.Spending[1].Category.Name != "Transfer Out" || rep.Spending[1].Amount != 2500 {
		t.Errorf("spending by category: %+v", rep.Spending)
	}
	if len(rep.Income) != 1 || rep.Income[0].Amount != 500000 {
		t.Errorf("income by category: %+v", rep.Income)
	}
	var cardID int64
	for _, a := range rep.Accounts {
		switch a.Type {
		case "credit_card":
			cardID = a.ID
			if a.Spending != 4500 || a.Income != 0 {
				t.Errorf("card account: %+v", a)
			}
		case "checking":
			if a.Spending != 2500 || a.Income != 500000 { // the Zelle sent
				t.Errorf("checking account: %+v", a)
			}
		}
	}
	if len(rep.Accounts) == 2 && (len(rep.Accounts[0].Color) != 7 || rep.Accounts[0].Color == rep.Accounts[1].Color) {
		t.Errorf("account colors: %+v", rep.Accounts)
	}
	if len(rep.Accounts) != 2 || cardID == 0 {
		t.Errorf("accounts: %+v", rep.Accounts)
	}
	// Without a merchant name, the Zelle is listed by its bank description.
	if len(rep.Merchants) != 3 || rep.Merchants[0].Name != "Starbucks" || rep.Merchants[0].Spending != 3000 || rep.Merchants[0].Count != 2 ||
		rep.Merchants[1].Name != "POS zelle-out" || rep.Merchants[1].Spending != 2500 ||
		rep.Merchants[2].Name != "Blue Bottle" || rep.Merchants[2].Spending != 1500 {
		t.Errorf("top merchants: %+v", rep.Merchants)
	}
	if len(rep.Trend) != 6 || rep.Trend[0].Month != "2026-06" || rep.Trend[5].Month != "2026-11" ||
		rep.Trend[4].Spending != 10000 || rep.Trend[5].Spending != 7000 || rep.Trend[0].Spending != 0 {
		t.Errorf("trend: %+v", rep.Trend)
	}

	// One account only.
	mustJSON(t, api.do("GET", "/api/v1/reports/monthly?month=2026-11&months=2&account_id="+itoa(cardID), tok, "").body, &rep)
	if rep.Totals.Spending != 4500 || rep.Totals.Income != 0 || rep.Totals.Sent != 0 || len(rep.Trend) != 2 || rep.Trend[0].Spending != 10000 {
		t.Errorf("card only: %+v", rep)
	}

	// An empty month is all zeros, not an error.
	mustJSON(t, api.do("GET", "/api/v1/reports/monthly?month=2025-01", tok, "").body, &rep)
	if (rep.Totals != totals{}) || len(rep.Spending) != 0 || len(rep.Merchants) != 0 {
		t.Errorf("empty month: %+v", rep)
	}

	for path, status := range map[string]int{
		"/api/v1/reports/monthly":                             http.StatusBadRequest,
		"/api/v1/reports/monthly?month=2026-13":               http.StatusBadRequest,
		"/api/v1/reports/monthly?month=2026-11&months=25":     http.StatusBadRequest,
		"/api/v1/reports/monthly?month=2026-11&months=0":      http.StatusBadRequest,
		"/api/v1/reports/monthly?month=2026-11&account_id=x":  http.StatusBadRequest,
		"/api/v1/reports/monthly?month=2026-11&account_id=99": http.StatusNotFound,
	} {
		if r := api.do("GET", path, tok, ""); r.status != status {
			t.Errorf("%s: %d %s, want %d", path, r.status, r.body, status)
		}
	}

	for _, s := range []string{"Starbucks", "Blue Bottle", "4500"} {
		if strings.Contains(api.logs.String(), s) {
			t.Errorf("logs contain %q", s)
		}
	}
}

type monthBudget struct {
	Month      string `json:"month"`
	Categories []struct {
		Category struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"category"`
		Default   *int64 `json:"default_cents"`
		Override  *int64 `json:"override_cents"`
		Budgeted  *int64 `json:"budgeted_cents"`
		Spent     int64  `json:"spent_cents"`
		Remaining *int64 `json:"remaining_cents"`
		Projected int64  `json:"projected_cents"`
		Alert     string `json:"alert"`
		Count     int    `json:"transaction_count"`
	} `json:"categories"`
	Period struct {
		Status      string `json:"status"`
		DaysInMonth int    `json:"days_in_month"`
		DaysElapsed int    `json:"days_elapsed"`
	} `json:"period"`
	TopOver []struct {
		Category struct {
			Name string `json:"name"`
		} `json:"category"`
		OverCents int64 `json:"over_cents"`
	} `json:"top_over"`
	Totals struct {
		Budgeted          int64 `json:"budgeted_cents"`
		Spent             int64 `json:"spent_cents"`
		SpentInBudgeted   int64 `json:"spent_in_budgeted_cents"`
		Remaining         int64 `json:"remaining_cents"`
		UnbudgetedSpening int64 `json:"unbudgeted_spending_cents"`
		Projected         int64 `json:"projected_in_budgeted_cents"`
	} `json:"totals"`
}

func TestBudgets(t *testing.T) {
	e := reportFixture(t)
	api, tok := e.api, e.tok
	food := itoa(e.categoryID("Food & Drink"))
	// Today is Nov 20, 2026: 20 of November's 30 days have passed.
	e.budgets.SetNow(func() time.Time { return time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local) })

	load := func(month string) monthBudget {
		t.Helper()
		r := api.do("GET", "/api/v1/budgets?month="+month, tok, "")
		if r.status != 200 {
			t.Fatalf("budgets %s: %d %s", month, r.status, r.body)
		}
		var b monthBudget
		mustJSON(t, r.body, &b)
		return b
	}
	foodRow := func(b monthBudget) (budgeted, remaining *int64, spent int64, def, ovr *int64) {
		for _, c := range b.Categories {
			if c.Category.Name == "Food & Drink" {
				return c.Budgeted, c.Remaining, c.Spent, c.Default, c.Override
			}
		}
		t.Fatal("no Food & Drink row")
		return
	}
	val := func(p *int64) any {
		if p == nil {
			return nil
		}
		return *p
	}

	b := load("2026-11")
	for _, c := range b.Categories {
		if c.Category.Kind != "expense" {
			t.Errorf("non-expense category listed: %+v", c.Category)
		}
	}
	if bud, rem, spent, _, _ := foodRow(b); bud != nil || rem != nil || spent != 4500 {
		t.Fatalf("before any budget: budgeted=%v remaining=%v spent=%d", val(bud), val(rem), spent)
	}
	// The Zelle (Transfer Out, not budgetable) is unbudgeted spending.
	if b.Totals.Spent != 7000 || b.Totals.UnbudgetedSpening != 7000 || b.Totals.Budgeted != 0 {
		t.Fatalf("totals before: %+v", b.Totals)
	}

	// Recurring default applies to every month.
	r := api.do("PUT", "/api/v1/budgets/"+food, tok, `{"amount_cents":4000}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"amount_cents":4000`) || !strings.Contains(string(r.body), `"month":null`) {
		t.Fatalf("set default: %d %s", r.status, r.body)
	}
	if bud, rem, _, _, _ := foodRow(load("2026-11")); val(bud) != int64(4000) || val(rem) != int64(-500) {
		t.Fatalf("Nov with default: budgeted=%v remaining=%v", val(bud), val(rem))
	}
	if bud, rem, spent, _, _ := foodRow(load("2026-10")); val(bud) != int64(4000) || spent != 10000 || val(rem) != int64(-6000) {
		t.Fatalf("Oct with default: budgeted=%v remaining=%v spent=%d", val(bud), val(rem), spent)
	}
	// November is in progress: $45 over 20 days projects to $67.50 for 30.
	b = load("2026-11")
	if b.Period.Status != "current" || b.Period.DaysInMonth != 30 || b.Period.DaysElapsed != 20 {
		t.Fatalf("Nov period: %+v", b.Period)
	}
	for _, c := range b.Categories {
		if c.Category.Name == "Food & Drink" && (c.Projected != 6750 || c.Alert != "reached") {
			t.Fatalf("Nov food: projected=%d alert=%q", c.Projected, c.Alert)
		}
	}
	if b.Totals.Projected != 6750 || len(b.TopOver) != 1 || b.TopOver[0].Category.Name != "Food & Drink" || b.TopOver[0].OverCents != 500 {
		t.Fatalf("Nov totals/top over: %+v %+v", b.Totals, b.TopOver)
	}
	if o := load("2026-10"); o.Period.Status != "past" || o.Period.DaysElapsed != 31 || o.TopOver[0].OverCents != 6000 {
		t.Fatalf("Oct period/top over: %+v %+v", o.Period, o.TopOver)
	}

	// History: oldest first, ending at the month asked for.
	r = api.do("GET", "/api/v1/budgets/history?month=2026-11&months=2", tok, "")
	var hist struct {
		Months []struct {
			Month     string `json:"month"`
			Budgeted  int64  `json:"budgeted_cents"`
			Spent     int64  `json:"spent_in_budgeted_cents"`
			Remaining int64  `json:"remaining_cents"`
			Over      int    `json:"over_category_count"`
		} `json:"months"`
	}
	mustJSON(t, r.body, &hist)
	if r.status != 200 || len(hist.Months) != 2 || hist.Months[0].Month != "2026-10" || hist.Months[0].Spent != 10000 ||
		hist.Months[0].Remaining != -6000 || hist.Months[0].Over != 1 || hist.Months[1].Month != "2026-11" {
		t.Fatalf("history: %d %s", r.status, r.body)
	}

	// A change from this month on leaves October alone; all_months rewrites it.
	api.do("PUT", "/api/v1/budgets/"+food, tok, `{"amount_cents":5000}`)
	if bud, _, _, _, _ := foodRow(load("2026-10")); val(bud) != int64(4000) {
		t.Fatalf("Oct after this-month change: %v", val(bud))
	}
	if bud, _, _, _, _ := foodRow(load("2026-11")); val(bud) != int64(5000) {
		t.Fatalf("Nov after this-month change: %v", val(bud))
	}
	if r := api.do("PUT", "/api/v1/budgets/"+food, tok, `{"amount_cents":4000,"applies_from":"all_months"}`); r.status != 200 {
		t.Fatalf("all months: %d %s", r.status, r.body)
	}
	if bud, _, _, _, _ := foodRow(load("2026-10")); val(bud) != int64(4000) {
		t.Fatalf("Oct after all-months change: %v", val(bud))
	}

	// An override replaces the default for one month only.
	r = api.do("PUT", "/api/v1/budgets/"+food+"/months/2026-11", tok, `{"amount_cents":10000}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"month":"2026-11"`) {
		t.Fatalf("set override: %d %s", r.status, r.body)
	}
	b = load("2026-11")
	if bud, rem, _, def, ovr := foodRow(b); val(bud) != int64(10000) || val(rem) != int64(5500) || val(def) != int64(4000) || val(ovr) != int64(10000) {
		t.Fatalf("Nov with override: budgeted=%v remaining=%v default=%v override=%v", val(bud), val(rem), val(def), val(ovr))
	}
	if b.Totals.Budgeted != 10000 || b.Totals.SpentInBudgeted != 4500 || b.Totals.Remaining != 5500 || b.Totals.UnbudgetedSpening != 2500 {
		t.Fatalf("totals with override: %+v", b.Totals)
	}
	if bud, _, _, _, _ := foodRow(load("2026-12")); val(bud) != int64(4000) {
		t.Fatalf("Dec should use the default, got %v", val(bud))
	}
	// Setting it again replaces it.
	api.do("PUT", "/api/v1/budgets/"+food+"/months/2026-11", tok, `{"amount_cents":0}`)
	if bud, rem, _, _, _ := foodRow(load("2026-11")); val(bud) != int64(0) || val(rem) != int64(-4500) {
		t.Fatalf("$0 override: budgeted=%v remaining=%v", val(bud), val(rem))
	}

	// Clearing the override falls back to the default; clearing the default
	// leaves no budget. Clearing twice is fine.
	for i := 0; i < 2; i++ {
		if r := api.do("DELETE", "/api/v1/budgets/"+food+"/months/2026-11", tok, ""); r.status != http.StatusNoContent {
			t.Fatalf("clear override: %d %s", r.status, r.body)
		}
	}
	if bud, _, _, _, _ := foodRow(load("2026-11")); val(bud) != int64(4000) {
		t.Fatalf("after clearing override: %v", val(bud))
	}
	if r := api.do("DELETE", "/api/v1/budgets/"+food, tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("clear default: %d %s", r.status, r.body)
	}
	if bud, _, _, _, _ := foodRow(load("2026-11")); bud != nil {
		t.Fatalf("after clearing default: %v", val(bud))
	}

	income := itoa(e.categoryID("Income"))
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/v1/budgets", "", http.StatusBadRequest},
		{"GET", "/api/v1/budgets?month=11-2026", "", http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + income, `{"amount_cents":100}`, http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + food, `{"amount_cents":-1}`, http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + food, `{"amount_cents":12.5}`, http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + food, `{"amount_cents":"100"}`, http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + food, `{"amount_cents":1000000001}`, http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + food, `{}`, http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + food, `{"amount_cents":1,"applies_from":"later"}`, http.StatusBadRequest},
		{"GET", "/api/v1/budgets/history", "", http.StatusBadRequest},
		{"GET", "/api/v1/budgets/history?month=2026-11&months=0", "", http.StatusBadRequest},
		{"GET", "/api/v1/budgets/history?month=2026-11&months=25", "", http.StatusBadRequest},
		{"GET", "/api/v1/budgets/history?month=2026-11&months=x", "", http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/" + food, `{"amount_cents":1,"month":"2026-11"}`, http.StatusBadRequest},
		{"PUT", "/api/v1/budgets/99999", `{"amount_cents":100}`, http.StatusNotFound},
		{"PUT", "/api/v1/budgets/abc", `{"amount_cents":100}`, http.StatusNotFound},
		{"PUT", "/api/v1/budgets/" + food + "/months/2026-1", `{"amount_cents":100}`, http.StatusBadRequest},
		{"DELETE", "/api/v1/budgets/" + food + "/months/nope", "", http.StatusBadRequest},
		{"DELETE", "/api/v1/budgets/99999", "", http.StatusNotFound},
	} {
		if r := api.do(tc.method, tc.path, tok, tc.body); r.status != tc.status {
			t.Errorf("%s %s %s: %d %s, want %d", tc.method, tc.path, tc.body, r.status, r.body, tc.status)
		}
	}

	// A custom category's budgets go away with it.
	var coffee struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, api.do("POST", "/api/v1/categories", tok, `{"name":"Coffee"}`).body, &coffee)
	api.do("PUT", "/api/v1/budgets/"+itoa(coffee.ID), tok, `{"amount_cents":2000}`)
	api.do("PUT", "/api/v1/budgets/"+itoa(coffee.ID)+"/months/2026-11", tok, `{"amount_cents":3000}`)
	if b := load("2026-11"); b.Totals.Budgeted != 3000 {
		t.Fatalf("coffee budget: %+v", b.Totals)
	}
	if r := api.do("DELETE", "/api/v1/categories/"+itoa(coffee.ID), tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete coffee: %d %s", r.status, r.body)
	}
	if b := load("2026-11"); b.Totals.Budgeted != 0 {
		t.Fatalf("budget survived its category: %+v", b.Totals)
	}
}
