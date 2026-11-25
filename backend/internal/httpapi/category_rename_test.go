package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestRenameBuiltInCategory(t *testing.T) {
	e := newRuleEnv(t)
	api, tok := e.api, e.tok

	type catOut struct {
		ID          int64   `json:"id"`
		Name        string  `json:"name"`
		Kind        string  `json:"kind"`
		Custom      bool    `json:"custom"`
		DefaultName *string `json:"default_name"`
	}
	get := func(id int64) catOut {
		t.Helper()
		var list struct {
			Categories []catOut `json:"categories"`
		}
		mustJSON(t, api.do("GET", "/api/v1/categories", tok, "").body, &list)
		for _, c := range list.Categories {
			if c.ID == id {
				return c
			}
		}
		t.Fatalf("no category %d", id)
		return catOut{}
	}

	foodID := e.categoryID("Food & Drink")
	if c := get(foodID); c.DefaultName == nil || *c.DefaultName != "Food & Drink" {
		t.Fatalf("built-in default_name: %+v", c)
	}
	path := "/api/v1/categories/" + itoa(foodID)
	r := api.do("PATCH", path, tok, `{"name":"  Eating   Out "}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"name":"Eating Out"`) {
		t.Fatalf("rename built-in: %d %s", r.status, r.body)
	}
	if c := get(foodID); c.Name != "Eating Out" || c.Custom || c.Kind != "expense" || *c.DefaultName != "Food & Drink" {
		t.Errorf("after rename: %+v", c)
	}

	// The bank's transactions still land in it under the new name.
	e.sync(plaidTxnNamed("a", "acc-cc", "4.50", "BLUE BOTTLE 12", "Blue Bottle", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE"))
	if x := e.txns()["BLUE BOTTLE 12"]; x.Category.ID != foodID || x.Category.Name != "Eating Out" {
		t.Errorf("synced into renamed category: %+v", x.Category)
	}

	// Names stay unique, ignoring case, across built-in and custom categories.
	coffee := api.do("POST", "/api/v1/categories", tok, `{"name":"Coffee"}`)
	if coffee.status != http.StatusCreated {
		t.Fatalf("create custom: %d %s", coffee.status, coffee.body)
	}
	for body, want := range map[string]int{
		`{"name":"travel"}`:                          http.StatusConflict, // another built-in
		`{"name":"COFFEE"}`:                          http.StatusConflict, // a custom one
		`{"name":"  "}`:                              http.StatusBadRequest,
		`{"kind":"income"}`:                          http.StatusConflict, // built-ins keep their kind
		`{"name":"` + strings.Repeat("x", 51) + `"}`: http.StatusBadRequest,
	} {
		if r := api.do("PATCH", path, tok, body); r.status != want {
			t.Errorf("%s: %d, want %d (%s)", body, r.status, want, r.body)
		}
	}
	if r := api.do("POST", "/api/v1/categories", tok, `{"name":"eating out"}`); r.status != http.StatusConflict {
		t.Errorf("custom with the renamed built-in's name: %d", r.status)
	}

	// Reset: send the default name back.
	if r := api.do("PATCH", path, tok, `{"name":"Food & Drink"}`); r.status != 200 {
		t.Fatalf("reset: %d %s", r.status, r.body)
	}
	if c := get(foodID); c.Name != "Food & Drink" {
		t.Errorf("after reset: %+v", c)
	}
	if c := get(e.categoryID("Coffee")); c.DefaultName != nil {
		t.Errorf("custom default_name = %q", *c.DefaultName)
	}
}
