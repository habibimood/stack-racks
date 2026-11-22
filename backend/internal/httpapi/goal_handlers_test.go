package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

type goalsResp struct {
	Month        string `json:"month"`
	BalanceCents int64  `json:"balance_cents"`
	Accounts     []struct {
		Name         string `json:"name"`
		BalanceCents *int64 `json:"balance_cents"`
	} `json:"accounts"`
	Goals []struct {
		ID                 int64   `json:"id"`
		Name               string  `json:"name"`
		TargetMonth        *string `json:"target_month"`
		SavedCents         int64   `json:"saved_cents"`
		RemainingCents     int64   `json:"remaining_cents"`
		MonthlyNeededCents *int64  `json:"monthly_needed_cents"`
		OnTrack            *bool   `json:"on_track"`
	} `json:"goals"`
	Completed []struct {
		ID          int64   `json:"id"`
		CompletedAt *string `json:"completed_at"`
		SavedCents  int64   `json:"saved_cents"`
	} `json:"completed"`
	ThisMonth struct {
		Month            string `json:"month"`
		WithdrawalsCents int64  `json:"withdrawals_cents"`
	} `json:"this_month"`
	History []any `json:"history"`
}

func TestGoals(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()
	month := time.Now().Format("2006-01")
	next := time.Now().AddDate(0, 2, 0).Format("2006-01")

	var g goalsResp
	r := api.do("GET", "/api/v1/goals", tok, "")
	if r.status != http.StatusOK {
		t.Fatalf("goals: %d %s", r.status, r.body)
	}
	mustJSON(t, r.body, &g)
	if g.Month != month || g.BalanceCents != 0 || g.Accounts == nil || g.Goals == nil || g.Completed == nil || len(g.History) != 12 {
		t.Fatalf("empty goals = %s", r.body)
	}

	ts := "2026-01-01T00:00:00Z"
	if _, err := api.conn.Exec(`INSERT INTO accounts (name, type, current_balance_cents, created_at, updated_at)
		VALUES ('Savings', 'savings', 250000, ?, ?)`, ts, ts); err != nil {
		t.Fatal(err)
	}

	r = api.do("POST", "/api/v1/goals", tok, `{"name":"Emergency fund","target_cents":200000}`)
	if r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	r = api.do("POST", "/api/v1/goals", tok, fmt.Sprintf(`{"name":"Trip","target_cents":150000,"target_month":%q}`, next))
	mustJSON(t, r.body, &g)
	if g.BalanceCents != 250000 || len(g.Completed) != 1 || g.Completed[0].CompletedAt == nil || g.Completed[0].SavedCents != 200000 {
		t.Fatalf("after create: %s", r.body)
	}
	trip := g.Goals[0]
	if len(g.Goals) != 1 || trip.Name != "Trip" || trip.SavedCents != 50000 || trip.MonthlyNeededCents == nil || *trip.MonthlyNeededCents != 33334 {
		t.Fatalf("trip = %+v", trip)
	}

	r = api.do("PUT", fmt.Sprintf("/api/v1/goals/%d", trip.ID), tok, `{"name":"Japan","target_cents":50000,"target_month":null}`)
	mustJSON(t, r.body, &g)
	if r.status != http.StatusOK || len(g.Goals) != 0 || len(g.Completed) != 2 {
		t.Fatalf("update: %d %s", r.status, r.body)
	}

	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/api/v1/goals", `{"name":"","target_cents":100}`, http.StatusBadRequest},
		{"POST", "/api/v1/goals", `{"name":"X"}`, http.StatusBadRequest},
		{"POST", "/api/v1/goals", `{"name":"X","target_cents":100,"target_month":"2020-01"}`, http.StatusBadRequest},
		{"PUT", fmt.Sprintf("/api/v1/goals/%d", trip.ID), `{"name":"X","target_cents":100}`, http.StatusBadRequest}, // completed
		{"PUT", "/api/v1/goals/999", `{"name":"X","target_cents":100}`, http.StatusNotFound},
		{"PUT", "/api/v1/goals/order", `{"goal_ids":[1]}`, http.StatusBadRequest},
		{"PUT", "/api/v1/goals/order", `{"goal_ids":[]}`, http.StatusOK},
		{"DELETE", "/api/v1/goals/999", "", http.StatusNotFound},
		{"DELETE", fmt.Sprintf("/api/v1/goals/%d", trip.ID), "", http.StatusNoContent},
	} {
		if r := api.do(c.method, c.path, tok, c.body); r.status != c.status {
			t.Errorf("%s %s %s: %d %s, want %d", c.method, c.path, c.body, r.status, r.body, c.status)
		}
	}
	if r := api.do("GET", "/api/v1/goals", "", ""); r.status != http.StatusUnauthorized {
		t.Errorf("no token: %d", r.status)
	}
}
