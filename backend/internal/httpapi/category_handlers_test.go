package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/plaid/plaidtest"
)

// plaidTxnNamed builds a Plaid transaction with an explicit bank description
// and merchant ("" = no merchant). Plaid amounts: positive = money out.
func plaidTxnNamed(id, account, amount, name, merchant, primary, detailed string) string {
	m := ""
	if merchant != "" {
		m = `"merchant_name":"` + merchant + `",`
	}
	return `{"transaction_id":"` + id + `","account_id":"` + account + `","amount":` + amount + `,"iso_currency_code":"USD",` +
		`"date":"2026-11-02","name":"` + name + `",` + m + `"pending":false,` +
		`"personal_finance_category":{"primary":"` + primary + `","detailed":"` + detailed + `"}}`
}

type ruleTxn struct {
	ID       int64 `json:"id"`
	Category struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"category"`
	CategorySource     *string `json:"category_source"`
	CategoryOverridden bool    `json:"category_overridden"`
	RuleID             *int64  `json:"rule_id"`
	Flow               string  `json:"flow"`
	TransferMatchID    *int64  `json:"transfer_match_id"`
	ExternalHint       string  `json:"description"`
}

type ruleEnv struct {
	t       *testing.T
	api     *testAPI
	fake    *plaidtest.Fake
	tok     string
	itemID  int64
	cursor  int
	budgets *budgets.Service
}

func newRuleEnv(t *testing.T) *ruleEnv {
	env := newPlaidEnv(t, plaid.EnvSandbox)
	api := env.api
	e := &ruleEnv{t: t, api: api, fake: env.fake, tok: api.login(), budgets: env.budgets}
	var item struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, api.do("POST", "/api/v1/plaid/sandbox/items", e.tok, "").body, &item)
	e.itemID = item.ID
	return e
}

func (e *ruleEnv) sync(txns ...string) {
	e.t.Helper()
	e.cursor++
	e.fake.Mu.Lock()
	e.fake.SyncPages = []string{plaidtest.SyncPage("["+strings.Join(txns, ",")+"]", "", "", "", "c"+itoa(int64(e.cursor)), false)}
	e.fake.Mu.Unlock()
	if r := e.api.do("POST", "/api/v1/plaid/items/"+itoa(e.itemID)+"/sync", e.tok, ""); r.status != http.StatusOK {
		e.t.Fatalf("sync: %d %s", r.status, r.body)
	}
}

// txns returns visible transactions keyed by bank description.
func (e *ruleEnv) txns() map[string]ruleTxn {
	e.t.Helper()
	var page struct {
		Transactions []ruleTxn `json:"transactions"`
	}
	mustJSON(e.t, e.api.do("GET", "/api/v1/transactions", e.tok, "").body, &page)
	m := map[string]ruleTxn{}
	for _, x := range page.Transactions {
		m[x.ExternalHint] = x
	}
	return m
}

func (e *ruleEnv) categoryID(name string) int64 {
	e.t.Helper()
	var cats struct {
		Categories []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"categories"`
	}
	mustJSON(e.t, e.api.do("GET", "/api/v1/categories", e.tok, "").body, &cats)
	for _, c := range cats.Categories {
		if c.Name == name {
			return c.ID
		}
	}
	e.t.Fatalf("no category %q", name)
	return 0
}

func (e *ruleEnv) patch(id int64, body string) resp {
	return e.api.do("PATCH", "/api/v1/transactions/"+itoa(id), e.tok, body)
}

func src(x ruleTxn) string {
	if x.CategorySource == nil {
		return "<nil>"
	}
	return *x.CategorySource
}

func errMessage(t *testing.T, r resp) string {
	t.Helper()
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	mustJSON(t, r.body, &e)
	return e.Error.Message
}

func TestCustomCategories(t *testing.T) {
	e := newRuleEnv(t)
	api, tok := e.api, e.tok

	r := api.do("POST", "/api/v1/categories", tok, `{"name":"  Coffee   Shops ","kind":"expense"}`)
	var coffee struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Custom bool   `json:"custom"`
	}
	mustJSON(t, r.body, &coffee)
	if r.status != http.StatusCreated || coffee.Name != "Coffee Shops" || coffee.Kind != "expense" || !coffee.Custom {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	// Kind defaults to expense.
	if r := api.do("POST", "/api/v1/categories", tok, `{"name":"Kids"}`); r.status != http.StatusCreated || !strings.Contains(string(r.body), `"kind":"expense"`) {
		t.Fatalf("default kind: %d %s", r.status, r.body)
	}

	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"name":"coffee shops"}`, http.StatusConflict}, // case-insensitive duplicate
		{`{"name":"Food & Drink"}`, http.StatusConflict}, // built-in name
		{`{"name":"   "}`, http.StatusBadRequest},        // empty
		{`{}`, http.StatusBadRequest},                    // missing name
		{`{"name":"X","kind":"savings"}`, http.StatusBadRequest},
		{`{"name":"` + strings.Repeat("a", 51) + `"}`, http.StatusBadRequest},
		{`{"name":"X","custom":true}`, http.StatusBadRequest}, // unknown field
	} {
		if r := api.do("POST", "/api/v1/categories", tok, tc.body); r.status != tc.status {
			t.Errorf("create %s: %d %s, want %d", tc.body, r.status, r.body, tc.status)
		}
	}

	path := "/api/v1/categories/" + itoa(coffee.ID)
	if r := api.do("PATCH", path, tok, `{"name":"Coffee","kind":"transfer"}`); r.status != 200 ||
		!strings.Contains(string(r.body), `"name":"Coffee"`) || !strings.Contains(string(r.body), `"kind":"transfer"`) {
		t.Fatalf("update: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", path, tok, `{"name":"COFFEE"}`); r.status != 200 { // renaming to itself, new case
		t.Fatalf("rename own case: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", path, tok, `{"name":"Kids"}`); r.status != http.StatusConflict {
		t.Fatalf("rename to taken: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", path, tok, `{}`); r.status != http.StatusBadRequest {
		t.Fatalf("empty update: %d", r.status)
	}

	// Built-in categories are fixed.
	food := "/api/v1/categories/" + itoa(e.categoryID("Food & Drink"))
	if r := api.do("PATCH", food, tok, `{"name":"Eating"}`); r.status != http.StatusConflict {
		t.Fatalf("rename built-in: %d %s", r.status, r.body)
	}
	if r := api.do("DELETE", food, tok, ""); r.status != http.StatusConflict {
		t.Fatalf("delete built-in: %d %s", r.status, r.body)
	}
	if r := api.do("DELETE", "/api/v1/categories/99999", tok, ""); r.status != http.StatusNotFound {
		t.Fatalf("delete missing: %d", r.status)
	}

	// Custom categories are selectable on transactions.
	e.sync(plaidTxnNamed("a", "acc-cc", "4.50", "BLUE BOTTLE 12", "Blue Bottle", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE"))
	a := e.txns()["BLUE BOTTLE 12"]
	r = e.patch(a.ID, `{"category_id":`+itoa(coffee.ID)+`}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"name":"COFFEE"`) || !strings.Contains(string(r.body), `"category_source":"manual"`) {
		t.Fatalf("assign custom: %d %s", r.status, r.body)
	}

	// In use by a transaction: refused with a clear message.
	r = api.do("DELETE", path, tok, "")
	if r.status != http.StatusConflict || errMessage(t, r) != "Category has 1 transaction. Re-categorize them before deleting it." {
		t.Fatalf("delete in use: %d %s", r.status, r.body)
	}
	e.patch(a.ID, `{"category_id":null}`)
	if r := api.do("DELETE", path, tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	if got := e.txns()["BLUE BOTTLE 12"]; got.Category.Name != "Food & Drink" || src(got) != "bank" {
		t.Fatalf("after delete: %+v", got)
	}
}

func TestMerchantRules(t *testing.T) {
	e := newRuleEnv(t)
	api, tok := e.api, e.tok

	e.sync(
		plaidTxnNamed("sb1", "acc-cc", "5.00", "STARBUCKS 0001", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE"),
		plaidTxnNamed("sb2", "acc-cc", "6.00", "STARBUCKS 0002", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE"),
		plaidTxnNamed("sb3", "acc-cc", "7.00", "STARBUCKS 0003", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE"),
		plaidTxnNamed("other", "acc-cc", "8.00", "PEETS 0004", "Peet's", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE"),
		plaidTxnNamed("z1", "acc-chk", "50.00", "Zelle payment to Jane Roe Conf# h7k2mq", "", "TRANSFER_OUT", "TRANSFER_OUT_ACCOUNT_TRANSFER"),
		plaidTxnNamed("z2", "acc-chk", "60.00", "Zelle payment to Jane Roe Conf# QQPZX", "", "TRANSFER_OUT", "TRANSFER_OUT_ACCOUNT_TRANSFER"),
		plaidTxnNamed("z3", "acc-chk", "70.00", "Zelle payment to John Moe Conf# AB12C", "", "TRANSFER_OUT", "TRANSFER_OUT_ACCOUNT_TRANSFER"),
	)
	var coffee struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, api.do("POST", "/api/v1/categories", tok, `{"name":"Coffee"}`).body, &coffee)
	travel := e.categoryID("Travel")
	food := e.categoryID("Food & Drink")

	got := e.txns()
	// A manual choice made before the rule exists is kept.
	e.patch(got["STARBUCKS 0003"].ID, `{"category_id":`+itoa(travel)+`}`)

	// Validation.
	if r := e.patch(got["STARBUCKS 0001"].ID, `{"create_rule":true}`); r.status != http.StatusBadRequest {
		t.Fatalf("create_rule alone: %d %s", r.status, r.body)
	}
	if r := e.patch(got["STARBUCKS 0001"].ID, `{"category_id":null,"create_rule":true}`); r.status != http.StatusBadRequest {
		t.Fatalf("create_rule with null category: %d %s", r.status, r.body)
	}
	if r := e.patch(got["STARBUCKS 0001"].ID, `{"category_id":`+itoa(coffee.ID)+`,"create_rule":"yes"}`); r.status != http.StatusBadRequest {
		t.Fatalf("create_rule not bool: %d %s", r.status, r.body)
	}

	r := e.patch(got["STARBUCKS 0001"].ID, `{"category_id":`+itoa(coffee.ID)+`,"create_rule":true}`)
	var edited ruleTxn
	mustJSON(t, r.body, &edited)
	if r.status != 200 || edited.Category.Name != "Coffee" || src(edited) != "rule" || edited.CategoryOverridden || edited.RuleID == nil {
		t.Fatalf("create rule: %d %s", r.status, r.body)
	}
	ruleID := *edited.RuleID

	// Past transactions from the same merchant follow; manual choices and
	// other merchants don't.
	got = e.txns()
	if x := got["STARBUCKS 0002"]; x.Category.Name != "Coffee" || src(x) != "rule" || x.RuleID == nil || *x.RuleID != ruleID {
		t.Errorf("sb2: %+v", x)
	}
	if x := got["STARBUCKS 0003"]; x.Category.Name != "Travel" || src(x) != "manual" || x.RuleID == nil {
		t.Errorf("sb3 (manual): %+v", x)
	}
	if x := got["PEETS 0004"]; x.Category.Name != "Food & Drink" || src(x) != "bank" || x.RuleID != nil {
		t.Errorf("other merchant: %+v", x)
	}

	// Future transactions follow, including a bank re-sync of an existing one.
	e.sync(plaidTxnNamed("sb4", "acc-cc", "9.00", "STARBUCKS 0009", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE"))
	if x := e.txns()["STARBUCKS 0009"]; x.Category.Name != "Coffee" || src(x) != "rule" {
		t.Errorf("new transaction: %+v", x)
	}

	// The category filter uses the effective category.
	var page struct {
		Transactions []ruleTxn `json:"transactions"`
	}
	mustJSON(t, api.do("GET", "/api/v1/transactions?category_id="+itoa(coffee.ID), tok, "").body, &page)
	if len(page.Transactions) != 3 {
		t.Errorf("category filter: %d transactions, want 3", len(page.Transactions))
	}

	// Rule list.
	var rules struct {
		Rules []struct {
			ID       int64  `json:"id"`
			Label    string `json:"label"`
			Count    int64  `json:"transaction_count"`
			Category struct {
				Name string `json:"name"`
			} `json:"category"`
		} `json:"rules"`
	}
	mustJSON(t, api.do("GET", "/api/v1/rules", tok, "").body, &rules)
	if len(rules.Rules) != 1 || rules.Rules[0].Label != "Starbucks" || rules.Rules[0].Count != 4 || rules.Rules[0].Category.Name != "Coffee" {
		t.Fatalf("rules: %+v", rules)
	}

	// A second create_rule for the same merchant re-points the rule.
	e.patch(got["STARBUCKS 0002"].ID, `{"category_id":`+itoa(food)+`,"create_rule":true}`)
	mustJSON(t, api.do("GET", "/api/v1/rules", tok, "").body, &rules)
	if len(rules.Rules) != 1 || rules.Rules[0].Category.Name != "Food & Drink" {
		t.Fatalf("rules after second create: %+v", rules)
	}

	// A category used by a rule can't be deleted.
	e.patch(got["STARBUCKS 0001"].ID, `{"category_id":`+itoa(coffee.ID)+`,"create_rule":true}`)
	r = api.do("DELETE", "/api/v1/categories/"+itoa(coffee.ID), tok, "")
	if r.status != http.StatusConflict || errMessage(t, r) != "Category is used by 1 rule. Change or delete those rules before deleting it." {
		t.Fatalf("delete category with rule: %d %s", r.status, r.body)
	}
	e.patch(got["PEETS 0004"].ID, `{"category_id":`+itoa(coffee.ID)+`}`)
	r = api.do("DELETE", "/api/v1/categories/"+itoa(coffee.ID), tok, "")
	if want := "Category has 1 transaction and 1 rule. Re-categorize the transactions and change or delete the rules before deleting it."; errMessage(t, r) != want {
		t.Fatalf("delete category with both: %s", r.body)
	}

	// PATCH /rules re-points every matching transaction.
	rulePath := "/api/v1/rules/" + itoa(ruleID)
	if r := api.do("PATCH", rulePath, tok, `{"category_id":`+itoa(travel)+`}`); r.status != 200 || !strings.Contains(string(r.body), `"name":"Travel"`) {
		t.Fatalf("update rule: %d %s", r.status, r.body)
	}
	if x := e.txns()["STARBUCKS 0009"]; x.Category.Name != "Travel" || src(x) != "rule" {
		t.Errorf("after rule update: %+v", x)
	}
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"category_id":99999}`, http.StatusBadRequest},
		{`{}`, http.StatusBadRequest},
		{`{"match_key":"x"}`, http.StatusBadRequest},
	} {
		if r := api.do("PATCH", rulePath, tok, tc.body); r.status != tc.status {
			t.Errorf("update rule %s: %d %s", tc.body, r.status, r.body)
		}
	}

	// Deleting the rule reverts its transactions to the bank's category;
	// manual choices stay.
	if r := api.do("DELETE", rulePath, tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete rule: %d %s", r.status, r.body)
	}
	got = e.txns()
	if x := got["STARBUCKS 0001"]; x.Category.Name != "Food & Drink" || src(x) != "bank" || x.RuleID != nil {
		t.Errorf("after rule delete: %+v", x)
	}
	if x := got["STARBUCKS 0003"]; x.Category.Name != "Travel" || src(x) != "manual" {
		t.Errorf("manual after rule delete: %+v", x)
	}
	if r := api.do("DELETE", rulePath, tok, ""); r.status != http.StatusNotFound {
		t.Fatalf("delete rule twice: %d", r.status)
	}
	if r := api.do("PATCH", "/api/v1/rules/abc", tok, `{"category_id":1}`); r.status != http.StatusNotFound {
		t.Fatalf("bad rule id: %d", r.status)
	}

	// Without a merchant, the cleaned description is matched: the same
	// person's Zelle payments share a rule; another person's don't.
	var gifts struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, api.do("POST", "/api/v1/categories", tok, `{"name":"Gifts"}`).body, &gifts)
	e.patch(got["Zelle payment to Jane Roe Conf# h7k2mq"].ID, `{"category_id":`+itoa(gifts.ID)+`,"create_rule":true}`)
	got = e.txns()
	if x := got["Zelle payment to Jane Roe Conf# QQPZX"]; x.Category.Name != "Gifts" || x.Flow != "spending" {
		t.Errorf("same payee: %+v", x)
	}
	if x := got["Zelle payment to John Moe Conf# AB12C"]; x.Category.Name != "Transfer Out" || x.Flow != "spending" {
		t.Errorf("other payee: %+v", x)
	}

	// Nothing about merchants or descriptions reaches the logs.
	for _, s := range []string{"Starbucks", "Jane Roe", "Coffee", "Gifts"} {
		if strings.Contains(api.logs.String(), s) {
			t.Errorf("logs contain %q", s)
		}
	}
}

// A rule can move a transaction into a transfer category, which pairs it with
// its other side.
func TestRuleCanCreateTransferPair(t *testing.T) {
	e := newRuleEnv(t)
	// A card payment the bank filed as a general service on both sides.
	e.sync(
		plaidTxnNamed("out", "acc-chk", "300.00", "CARD CO DES:EPAYMENT ID:XYZ123", "", "GENERAL_SERVICES", "GENERAL_SERVICES_OTHER"),
		plaidTxnNamed("in", "acc-cc", "-300.00", "ONLINE PAYMENT THANK YOU", "", "GENERAL_SERVICES", "GENERAL_SERVICES_OTHER"),
	)
	ccp := itoa(e.categoryID("Credit Card Payment"))
	got := e.txns()
	if got["ONLINE PAYMENT THANK YOU"].Flow != "spending" {
		t.Fatalf("before: %+v", got)
	}
	e.patch(got["CARD CO DES:EPAYMENT ID:XYZ123"].ID, `{"category_id":`+ccp+`,"create_rule":true}`)
	if x := e.txns()["CARD CO DES:EPAYMENT ID:XYZ123"]; x.TransferMatchID != nil {
		t.Fatalf("paired with a non-transfer side: %+v", x)
	}
	e.patch(got["ONLINE PAYMENT THANK YOU"].ID, `{"category_id":`+ccp+`,"create_rule":true}`)
	got = e.txns()
	out, in := got["CARD CO DES:EPAYMENT ID:XYZ123"], got["ONLINE PAYMENT THANK YOU"]
	if out.TransferMatchID == nil || *out.TransferMatchID != in.ID || out.Flow != "transfer_internal" || in.Flow != "transfer_internal" {
		t.Fatalf("not paired by rules: out=%+v in=%+v", out, in)
	}
}
