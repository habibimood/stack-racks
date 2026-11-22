package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

type recurringResp struct {
	Month string `json:"month"`
	Bills []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Category *struct {
			Name string `json:"name"`
		} `json:"category"`
		Cadence      string `json:"cadence"`
		TypicalCents int64  `json:"typical_cents"`
		YearlyCents  int64  `json:"yearly_cents"`
		LastCents    int64  `json:"last_cents"`
		NextDate     string `json:"next_date"`
	} `json:"bills"`
	Calendar []struct {
		Date   string `json:"date"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
	} `json:"calendar"`
	Dismissed []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"dismissed"`
	PaidCents int64 `json:"paid_cents"`
}

func TestRecurring(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()
	now := time.Now()

	var rec recurringResp
	r := api.do("GET", "/api/v1/recurring", tok, "")
	if r.status != http.StatusOK {
		t.Fatalf("recurring: %d %s", r.status, r.body)
	}
	mustJSON(t, r.body, &rec)
	if rec.Month != now.Format("2006-01") || rec.Bills == nil || rec.Calendar == nil || rec.Dismissed == nil {
		t.Fatalf("empty recurring = %s", r.body)
	}

	ts := "2026-01-01T00:00:00Z"
	res, err := api.conn.Exec(`INSERT INTO accounts (name, type, created_at, updated_at) VALUES ('Checking', 'checking', ?, ?)`, ts, ts)
	if err != nil {
		t.Fatal(err)
	}
	acct, _ := res.LastInsertId()
	for i, days := range []int{60, 30, 0} {
		_, err := api.conn.Exec(`INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description,
			merchant_name, match_key, bank_category_id, created_at, updated_at)
			VALUES (?, 'plaid', ?, ?, -1599, 'NETFLIX.COM', 'Netflix', 'm:netflix',
			(SELECT id FROM categories WHERE name = 'Entertainment'), ?, ?)`,
			acct, fmt.Sprintf("n%d", i), now.AddDate(0, 0, -days).Format("2006-01-02"), ts, ts)
		if err != nil {
			t.Fatal(err)
		}
	}

	r = api.do("GET", "/api/v1/recurring", tok, "")
	mustJSON(t, r.body, &rec)
	if len(rec.Bills) != 1 {
		t.Fatalf("bills = %s", r.body)
	}
	b := rec.Bills[0]
	if b.Name != "Netflix" || b.Cadence != "monthly" || b.TypicalCents != 1599 || b.YearlyCents != 1599*12 ||
		b.LastCents != 1599 || b.Category == nil || b.Category.Name != "Entertainment" ||
		b.NextDate[:7] != time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01") {
		t.Errorf("bill = %+v", b)
	}
	if rec.PaidCents != 1599 || len(rec.Calendar) == 0 || rec.Calendar[len(rec.Calendar)-1].Status != "paid" ||
		rec.Calendar[len(rec.Calendar)-1].Kind != "bill" {
		t.Errorf("calendar = %+v paid %d", rec.Calendar, rec.PaidCents)
	}

	next := now.AddDate(0, 0, 32).Format("2006-01")
	r = api.do("GET", "/api/v1/recurring?month="+next, tok, "")
	mustJSON(t, r.body, &rec)
	if r.status != http.StatusOK || rec.Month != next || len(rec.Calendar) != 1 || rec.Calendar[0].Status != "due" {
		t.Errorf("next month: %d %s", r.status, r.body)
	}

	path := "/api/v1/recurring/bills/" + b.ID + "/dismissal"
	if r = api.do("PUT", path, tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("dismiss: %d %s", r.status, r.body)
	}
	r = api.do("GET", "/api/v1/recurring", tok, "")
	mustJSON(t, r.body, &rec)
	if len(rec.Bills) != 0 || len(rec.Dismissed) != 1 || rec.Dismissed[0].ID != b.ID || rec.Dismissed[0].Name != "Netflix" {
		t.Errorf("after dismiss = %s", r.body)
	}
	if r = api.do("DELETE", path, tok, ""); r.status != http.StatusNoContent {
		t.Fatalf("restore: %d %s", r.status, r.body)
	}

	for _, c := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/v1/recurring?month=2020-01", http.StatusBadRequest},
		{"GET", "/api/v1/recurring?month=soon", http.StatusBadRequest},
		{"DELETE", path, http.StatusNotFound},
		{"PUT", "/api/v1/recurring/bills/abc/dismissal", http.StatusNotFound},
	} {
		if r := api.do(c.method, c.path, tok, ""); r.status != c.status {
			t.Errorf("%s %s = %d %s", c.method, c.path, r.status, r.body)
		}
	}
	if r := api.do("GET", "/api/v1/recurring", "", ""); r.status != http.StatusUnauthorized {
		t.Errorf("no token = %d", r.status)
	}
}
