package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestCategoryIcons(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	type cat struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Icon string `json:"icon"`
	}
	var list struct {
		Categories []cat `json:"categories"`
	}
	mustJSON(t, api.do("GET", "/api/v1/categories", tok, "").body, &list)
	icons := map[string]string{}
	var food cat
	for _, c := range list.Categories {
		icons[c.Name] = c.Icon
		if c.Name == "Food & Drink" {
			food = c
		}
	}
	// Every built-in gets a default from migration 17.
	for name, want := range map[string]string{
		"Food & Drink": "restaurant", "Groceries": "shopping_cart", "Rent & Utilities": "home",
		"Travel": "flight", "Credit Card Payment": "credit_card", "Other": "category",
	} {
		if icons[name] != want {
			t.Errorf("%s: icon %q, want %q", name, icons[name], want)
		}
	}
	for name, icon := range icons {
		if icon == "" {
			t.Errorf("%s has no icon", name)
		}
	}

	// New custom categories default to the generic icon, or take one given.
	create := func(body string) (int, string) {
		t.Helper()
		r := api.do("POST", "/api/v1/categories", tok, body)
		var c cat
		mustJSON(t, r.body, &c)
		return r.status, c.Icon
	}
	if s, icon := create(`{"name":"Coffee"}`); s != http.StatusCreated || icon != "category" {
		t.Errorf("default icon: %d %q", s, icon)
	}
	if s, icon := create(`{"name":"Gym","icon":"fitness_center"}`); s != http.StatusCreated || icon != "fitness_center" {
		t.Errorf("given icon: %d %q", s, icon)
	}

	// Built-ins can change icon (like color).
	foodPath := "/api/v1/categories/" + itoa(food.ID)
	if r := api.do("PATCH", foodPath, tok, `{"icon":"local_pizza"}`); r.status != 200 || !strings.Contains(string(r.body), `"icon":"local_pizza"`) {
		t.Fatalf("set icon: %d %s", r.status, r.body)
	}
	for _, bad := range []string{`""`, `"Pizza"`, `"local-pizza"`, `"a b"`, `"` + strings.Repeat("a", 51) + `"`, `"<svg>"`, `42`} {
		if r := api.do("PATCH", foodPath, tok, `{"icon":`+bad+`}`); r.status != http.StatusBadRequest {
			t.Errorf("icon %s: %d %s", bad, r.status, r.body)
		}
		if r := api.do("POST", "/api/v1/categories", tok, `{"name":"Bad","icon":`+bad+`}`); r.status != http.StatusBadRequest {
			t.Errorf("create icon %s: %d %s", bad, r.status, r.body)
		}
	}
	// Refused requests changed nothing.
	if r := api.do("GET", "/api/v1/categories", tok, ""); !strings.Contains(string(r.body), `"icon":"local_pizza"`) {
		t.Errorf("after bad patches: %s", r.body)
	}
}
