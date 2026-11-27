package httpapi_test

import (
	"net/http"
	"testing"
)

func TestAlerts(t *testing.T) {
	api := newAPI(t, true)
	if r := api.do("GET", "/api/v1/alerts", "", ""); r.status != http.StatusUnauthorized {
		t.Fatalf("no token: %d", r.status)
	}
	tok := api.login()
	r := api.do("GET", "/api/v1/alerts", tok, "")
	if r.status != http.StatusOK {
		t.Fatalf("alerts: %d %s", r.status, r.body)
	}
	var out struct {
		Alerts []map[string]any `json:"alerts"`
	}
	mustJSON(t, r.body, &out)
	if out.Alerts == nil || len(out.Alerts) != 0 {
		t.Errorf("empty database: %s", r.body)
	}
}
