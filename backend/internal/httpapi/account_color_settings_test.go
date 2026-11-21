package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAccountColors(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	type account struct {
		ID    int64  `json:"id"`
		Color string `json:"color"`
	}
	create := func(name string) account {
		t.Helper()
		r := api.do("POST", "/api/v1/accounts", tok, `{"name":"`+name+`","type":"checking"}`)
		var a account
		mustJSON(t, r.body, &a)
		if r.status != http.StatusCreated {
			t.Fatalf("create: %d %s", r.status, r.body)
		}
		return a
	}
	a, b := create("One"), create("Two")
	// Without a chosen color, accounts get distinct palette colors.
	if a.Color == "" || a.Color == b.Color {
		t.Fatalf("default colors %q and %q", a.Color, b.Color)
	}

	path := "/api/v1/accounts/" + itoa(a.ID)
	if r := api.do("PATCH", path, tok, `{"color":"#ABCDEF"}`); r.status != 200 || !strings.Contains(string(r.body), `"color":"#abcdef"`) {
		t.Fatalf("set color: %d %s", r.status, r.body)
	}
	// Another edit keeps the chosen color.
	if r := api.do("PATCH", path, tok, `{"name":"Uno"}`); r.status != 200 || !strings.Contains(string(r.body), `"color":"#abcdef"`) {
		t.Fatalf("rename kept color: %d %s", r.status, r.body)
	}
	for _, bad := range []string{`"red"`, `"#abc"`, `"#12345g"`, `""`, `null`} {
		if r := api.do("PATCH", path, tok, `{"color":`+bad+`}`); r.status != http.StatusBadRequest {
			t.Errorf("color %s: %d %s", bad, r.status, r.body)
		}
	}
}

func TestBudgetAlertPercentSetting(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()

	if r := api.do("GET", "/api/v1/settings", tok, ""); !strings.Contains(string(r.body), `"budget_alert_percent":80`) {
		t.Fatalf("default: %d %s", r.status, r.body)
	}
	r := api.do("PATCH", "/api/v1/settings", tok, `{"budget_alert_percent":65}`)
	if r.status != 200 || !strings.Contains(string(r.body), `"budget_alert_percent":65`) || !strings.Contains(string(r.body), `"report_view":"pie"`) {
		t.Fatalf("set: %d %s", r.status, r.body)
	}
	for _, bad := range []string{`0`, `100`, `-5`, `"65"`, `65.5`} {
		if r := api.do("PATCH", "/api/v1/settings", tok, `{"budget_alert_percent":`+bad+`}`); r.status != http.StatusBadRequest {
			t.Errorf("percent %s: %d %s", bad, r.status, r.body)
		}
	}
	// The month budget reports the setting it used.
	if r := api.do("GET", "/api/v1/budgets?month=2026-11", tok, ""); r.status != 200 || !strings.Contains(string(r.body), `"alert_percent":65`) {
		t.Fatalf("budget: %d %s", r.status, r.body)
	}
}
