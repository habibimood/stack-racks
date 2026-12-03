package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"personalfinance/backend/internal/plaid/plaidtest"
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

func TestAlertsReportSyncNow(t *testing.T) {
	api, fake := newPlaidAPI(t)
	tok := api.login()
	var item struct {
		ID int64 `json:"id"`
	}
	mustJSON(t, api.do("POST", "/api/v1/plaid/sandbox/items", tok, "").body, &item)

	fake.Mu.Lock()
	fake.SyncPages = []string{plaidtest.SyncPage("["+strings.Join([]string{
		plaidTxn("a", "10.00", "2026-11-01", "FOOD_AND_DRINK"),
		plaidTxn("b", "20.00", "2026-11-02", "TRAVEL"),
	}, ",")+"]", "", "", "", "c1", false)}
	fake.Mu.Unlock()
	if r := api.do("POST", "/api/v1/plaid/items/"+itoa(item.ID)+"/sync", tok, ""); r.status != http.StatusOK {
		t.Fatalf("sync: %d %s", r.status, r.body)
	}

	var out struct {
		Alerts []struct {
			Key              string `json:"key"`
			Kind             string `json:"kind"`
			TransactionCount *int64 `json:"transaction_count"`
		} `json:"alerts"`
	}
	mustJSON(t, api.do("GET", "/api/v1/alerts", tok, "").body, &out)
	var found bool
	for _, a := range out.Alerts {
		if a.Kind == "sync_complete" {
			found = true
			if a.TransactionCount == nil || *a.TransactionCount != 2 || !strings.HasPrefix(a.Key, "sync_complete:") {
				t.Errorf("sync alert = %+v", a)
			}
		}
	}
	if !found {
		t.Errorf("no sync alert in %+v", out.Alerts)
	}
}
