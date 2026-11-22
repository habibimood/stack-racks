package httpapi_test

import (
	"net/http"
	"testing"
	"time"
)

type insightsResp struct {
	Month         string `json:"month"`
	ThroughDay    *int   `json:"through_day"`
	StreakThrough string `json:"streak_through"`
	TopCategories []struct {
		Category *struct {
			Name string `json:"name"`
		} `json:"category"`
		AmountCents   int64  `json:"amount_cents"`
		ChangePercent *int64 `json:"change_percent"`
	} `json:"top_categories"`
	Overspending []struct{} `json:"overspending"`
	Savings      struct {
		Month struct {
			IncomeCents int64  `json:"income_cents"`
			SavedCents  int64  `json:"saved_cents"`
			RateBP      *int64 `json:"rate_bp"`
		} `json:"month"`
		Trend []struct {
			Month string `json:"month"`
		} `json:"trend"`
		Since *string `json:"since"`
	} `json:"savings"`
}

func TestInsights(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()
	now := time.Now()

	var in insightsResp
	r := api.do("GET", "/api/v1/insights", tok, "")
	if r.status != http.StatusOK {
		t.Fatalf("insights: %d %s", r.status, r.body)
	}
	mustJSON(t, r.body, &in)
	if in.Month != now.Format("2006-01") || in.ThroughDay == nil || *in.ThroughDay != now.Day() ||
		in.TopCategories == nil || in.Overspending == nil || len(in.Savings.Trend) != 12 ||
		in.Savings.Since != nil || in.Savings.Month.RateBP != nil {
		t.Fatalf("empty insights = %s", r.body)
	}

	ts := "2026-01-01T00:00:00Z"
	if _, err := api.conn.Exec(`INSERT INTO accounts (id, name, type, created_at, updated_at) VALUES (1, 'Checking', 'checking', ?, ?)`, ts, ts); err != nil {
		t.Fatal(err)
	}
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	for i, row := range []struct {
		cents    int64
		category string
	}{{-2500, "Entertainment"}, {100000, "Income"}} {
		if _, err := api.conn.Exec(`INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description,
			bank_category_id, created_at, updated_at)
			VALUES (1, 'plaid', ?, ?, ?, 'x', (SELECT id FROM categories WHERE name = ?), ?, ?)`,
			itoa(int64(i)), first, row.cents, row.category, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	r = api.do("GET", "/api/v1/insights?month="+now.Format("2006-01"), tok, "")
	mustJSON(t, r.body, &in)
	if len(in.TopCategories) != 1 || in.TopCategories[0].Category.Name != "Entertainment" || in.TopCategories[0].AmountCents != 2500 ||
		in.TopCategories[0].ChangePercent != nil {
		t.Errorf("top = %s", r.body)
	}
	if in.Savings.Month.SavedCents != 97500 || in.Savings.Month.RateBP == nil || *in.Savings.Month.RateBP != 9750 ||
		in.Savings.Since == nil || *in.Savings.Since != first {
		t.Errorf("savings = %s", r.body)
	}

	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	last := monthStart.AddDate(0, -1, 0).Format("2006-01")
	r = api.do("GET", "/api/v1/insights?month="+last, tok, "")
	mustJSON(t, r.body, &in)
	if r.status != http.StatusOK || in.ThroughDay != nil || in.StreakThrough != last {
		t.Errorf("last month = %d %s", r.status, r.body)
	}

	future := monthStart.AddDate(0, 1, 0).Format("2006-01")
	for _, bad := range []string{future, "2026-13"} {
		if r := api.do("GET", "/api/v1/insights?month="+bad, tok, ""); r.status != http.StatusBadRequest || errCode(t, r) != "invalid_request" {
			t.Errorf("month %s: %d %s", bad, r.status, r.body)
		}
	}
}
