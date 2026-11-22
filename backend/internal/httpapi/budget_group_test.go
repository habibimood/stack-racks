package httpapi_test

import (
	"net/http"
	"testing"
)

type groupedCategory struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	BudgetGroup string `json:"budget_group"`
}

func categoryGroups(t *testing.T, api *testAPI, tok string) map[string]groupedCategory {
	t.Helper()
	var out struct {
		Categories []groupedCategory `json:"categories"`
	}
	mustJSON(t, api.do("GET", "/api/v1/categories", tok, "").body, &out)
	m := map[string]groupedCategory{}
	for _, c := range out.Categories {
		m[c.Name] = c
	}
	return m
}

func TestCategoryBudgetGroups(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	// Migration 13 defaults: the owner-approved needs; everything else wants.
	cats := categoryGroups(t, api, tok)
	for name, want := range map[string]string{
		"Rent & Utilities": "needs", "Groceries": "needs", "Loan Payments": "needs", "Medical": "needs",
		"Transportation": "needs", "Bank Fees": "needs", "Government & Non-Profit": "needs", "General Services": "needs",
		"Food & Drink": "wants", "Entertainment": "wants", "Travel": "wants", "Other": "wants",
	} {
		if got := cats[name].BudgetGroup; got != want {
			t.Errorf("%s: budget_group = %q, want %q", name, got, want)
		}
	}

	// A built-in category can move groups (but still not be renamed).
	travel := cats["Travel"].ID
	r := api.do("PATCH", "/api/v1/categories/"+itoa(travel), tok, `{"budget_group":"savings"}`)
	if r.status != http.StatusOK {
		t.Fatalf("move group: %d %s", r.status, r.body)
	}
	if got := categoryGroups(t, api, tok)["Travel"].BudgetGroup; got != "savings" {
		t.Errorf("Travel group = %q, want savings", got)
	}
	if r := api.do("PATCH", "/api/v1/categories/"+itoa(travel), tok, `{"budget_group":"fun"}`); r.status != http.StatusBadRequest {
		t.Errorf("bad group: status %d, want 400", r.status)
	}

	// New custom categories start as wants unless told otherwise.
	r = api.do("POST", "/api/v1/categories", tok, `{"name":"Car Payments"}`)
	var created groupedCategory
	mustJSON(t, r.body, &created)
	if created.BudgetGroup != "wants" {
		t.Errorf("new category group = %q, want wants", created.BudgetGroup)
	}
	r = api.do("POST", "/api/v1/categories", tok, `{"name":"Brokerage","budget_group":"savings"}`)
	mustJSON(t, r.body, &created)
	if r.status != http.StatusCreated || created.BudgetGroup != "savings" {
		t.Errorf("create with group: %d %s", r.status, r.body)
	}
}
