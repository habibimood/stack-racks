package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestCategoryColors(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	type cat struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Custom bool   `json:"custom"`
		Color  string `json:"color"`
	}
	var list struct {
		Categories []cat `json:"categories"`
	}
	mustJSON(t, api.do("GET", "/api/v1/categories", tok, "").body, &list)
	seen := map[string]string{}
	var food cat
	for _, c := range list.Categories {
		if len(c.Color) != 7 || c.Color[0] != '#' || strings.ToLower(c.Color) != c.Color {
			t.Errorf("%s: color %q is not lowercase #rrggbb", c.Name, c.Color)
		}
		if other, dup := seen[c.Color]; dup {
			t.Errorf("%s and %s share color %s", c.Name, other, c.Color)
		}
		seen[c.Color] = c.Name
		if c.Name == "Food & Drink" {
			food = c
		}
	}
	if len(list.Categories) != 20 || food.Color != "#f59e0b" {
		t.Fatalf("built-ins: %d categories, Food & Drink %q", len(list.Categories), food.Color)
	}

	// New custom categories take the next unused palette color; an explicit
	// color is normalized to lowercase.
	create := func(body string) cat {
		t.Helper()
		r := api.do("POST", "/api/v1/categories", tok, body)
		var c cat
		mustJSON(t, r.body, &c)
		if r.status != http.StatusCreated {
			t.Fatalf("create %s: %d %s", body, r.status, r.body)
		}
		return c
	}
	if c := create(`{"name":"Coffee"}`); c.Color != "#f43f5e" {
		t.Errorf("first custom color %q", c.Color)
	}
	if c := create(`{"name":"Kids"}`); c.Color != "#0369a1" {
		t.Errorf("second custom color %q", c.Color)
	}
	gym := create(`{"name":"Gym","color":"#ABCDEF"}`)
	if gym.Color != "#abcdef" {
		t.Errorf("explicit color %q", gym.Color)
	}
	for _, bad := range []string{`"red"`, `"#abc"`, `"#12345g"`, `"abcdef1"`, `""`} {
		if r := api.do("POST", "/api/v1/categories", tok, `{"name":"Bad","color":`+bad+`}`); r.status != http.StatusBadRequest {
			t.Errorf("create color %s: %d %s", bad, r.status, r.body)
		}
	}

	// Built-in categories can't change kind (renaming: category_rename_test.go).
	foodPath := "/api/v1/categories/" + itoa(food.ID)
	if r := api.do("PATCH", foodPath, tok, `{"color":"#22C55E"}`); r.status != 200 || !strings.Contains(string(r.body), `"color":"#22c55e"`) {
		t.Fatalf("recolor built-in: %d %s", r.status, r.body)
	}
	for _, body := range []string{`{"kind":"income"}`, `{"kind":"income","color":"#000000"}`, `{"name":"Food","kind":"income"}`} {
		if r := api.do("PATCH", foodPath, tok, body); r.status != http.StatusConflict {
			t.Errorf("built-in %s: %d %s", body, r.status, r.body)
		}
	}
	// The refused request changed nothing, including its color.
	var after struct {
		Categories []struct {
			cat
			Kind string `json:"kind"`
		} `json:"categories"`
	}
	mustJSON(t, api.do("GET", "/api/v1/categories", tok, "").body, &after)
	for _, c := range after.Categories {
		if c.ID == food.ID && (c.Name != "Food & Drink" || c.Kind != "expense" || c.Color != "#22c55e") {
			t.Errorf("built-in after refused edits: %+v", c)
		}
	}
	if r := api.do("PATCH", foodPath, tok, `{"color":"green"}`); r.status != http.StatusBadRequest {
		t.Errorf("bad color: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", foodPath, tok, `{}`); r.status != http.StatusBadRequest {
		t.Errorf("empty patch: %d %s", r.status, r.body)
	}

	// Custom categories can change name and color together.
	if r := api.do("PATCH", "/api/v1/categories/"+itoa(gym.ID), tok, `{"name":"Fitness","color":"#000000"}`); r.status != 200 ||
		!strings.Contains(string(r.body), `"name":"Fitness"`) || !strings.Contains(string(r.body), `"color":"#000000"`) {
		t.Fatalf("update custom: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", "/api/v1/categories/99999", tok, `{"color":"#000000"}`); r.status != http.StatusNotFound {
		t.Errorf("unknown category: %d %s", r.status, r.body)
	}
}

func TestSettings(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	if r := api.do("GET", "/api/v1/settings", tok, ""); r.status != 200 || !strings.Contains(string(r.body), `"report_view":"pie"`) {
		t.Fatalf("default: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", "/api/v1/settings", tok, `{"report_view":"treemap"}`); r.status != 200 || !strings.Contains(string(r.body), `"report_view":"treemap"`) {
		t.Fatalf("set treemap: %d %s", r.status, r.body)
	}
	if r := api.do("GET", "/api/v1/settings", tok, ""); !strings.Contains(string(r.body), `"report_view":"treemap"`) {
		t.Fatalf("after set: %s", r.body)
	}
	for _, body := range []string{`{"report_view":"bar"}`, `{"report_view":null}`, `{}`, `{"theme":"dark"}`} {
		if r := api.do("PATCH", "/api/v1/settings", tok, body); r.status != http.StatusBadRequest {
			t.Errorf("patch %s: %d %s", body, r.status, r.body)
		}
	}
	if r := api.do("GET", "/api/v1/settings", tok, ""); !strings.Contains(string(r.body), `"report_view":"treemap"`) {
		t.Fatalf("bad patches changed settings: %s", r.body)
	}
}

func TestDisplayNameSetting(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	if r := api.do("GET", "/api/v1/settings", tok, ""); !strings.Contains(string(r.body), `"display_name":""`) {
		t.Fatalf("default: %s", r.body)
	}
	// Trimmed; other settings untouched.
	r := api.do("PATCH", "/api/v1/settings", tok, `{"display_name":"  Zoë  "}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"display_name":"Zoë"`) || !strings.Contains(string(r.body), `"report_view":"pie"`) {
		t.Fatalf("set: %d %s", r.status, r.body)
	}
	// 40 characters (multi-byte) is the limit.
	long := strings.Repeat("é", 40)
	if r := api.do("PATCH", "/api/v1/settings", tok, `{"display_name":"`+long+`"}`); r.status != 200 {
		t.Fatalf("40 chars: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", "/api/v1/settings", tok, `{"display_name":"`+long+`e"}`); r.status != http.StatusBadRequest {
		t.Errorf("41 chars: %d %s", r.status, r.body)
	}
	if r := api.do("PATCH", "/api/v1/settings", tok, `{"display_name":42}`); r.status != http.StatusBadRequest {
		t.Errorf("number: %d %s", r.status, r.body)
	}
	// Blank clears it.
	if r := api.do("PATCH", "/api/v1/settings", tok, `{"display_name":"   "}`); r.status != 200 || !strings.Contains(string(r.body), `"display_name":""`) {
		t.Fatalf("clear: %d %s", r.status, r.body)
	}
}
