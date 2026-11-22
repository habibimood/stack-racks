package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

type builderResp struct {
	Month         string  `json:"month"`
	HistoryMonths int     `json:"history_months"`
	Template      string  `json:"template"`
	SavedTemplate *string `json:"saved_template"`
	IncomeCents   int64   `json:"income_cents"`
	Targets       *struct {
		NeedsCents   int64 `json:"needs_cents"`
		WantsCents   int64 `json:"wants_cents"`
		SavingsCents int64 `json:"savings_cents"`
	} `json:"targets"`
	Income struct {
		PlannedCents      *int64 `json:"planned_cents"`
		RecurringDeposits []any  `json:"recurring_deposits"`
	} `json:"income"`
	Categories []struct {
		Category struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			BudgetGroup string `json:"budget_group"`
		} `json:"category"`
		CurrentBudgetCents *int64 `json:"current_budget_cents"`
		SuggestedCents     *int64 `json:"suggested_cents"`
	} `json:"categories"`
}

func TestBudgetBuilder(t *testing.T) {
	api := newAPI(t, true)
	tok := api.login()
	cats := categoryGroups(t, api, tok)
	rent, dining, travel, gifts := cats["Rent & Utilities"].ID, cats["Food & Drink"].ID, cats["Travel"].ID, cats["Medical"].ID
	month := time.Now().Format("2006-01")

	// No data yet: the builder still answers, with nothing to average.
	var b builderResp
	r := api.do("GET", "/api/v1/budgets/builder", tok, "")
	if r.status != http.StatusOK {
		t.Fatalf("builder: %d %s", r.status, r.body)
	}
	mustJSON(t, r.body, &b)
	if b.Month != month || b.HistoryMonths != 0 || b.Template != "none" || b.SavedTemplate != nil || b.Targets != nil {
		t.Errorf("empty builder = %+v", b)
	}
	if b.Income.RecurringDeposits == nil {
		t.Error("recurring_deposits must be [] not null")
	}
	for _, c := range b.Categories {
		if c.Category.Name == "Income" || c.Category.Name == "Transfer Out" {
			t.Errorf("non-expense category %s listed", c.Category.Name)
		}
	}

	// A percent template sets group targets from the income asked for.
	mustJSON(t, api.do("GET", "/api/v1/budgets/builder?template=70_20_10&income_cents=500000", tok, "").body, &b)
	if b.Targets == nil || b.Targets.NeedsCents != 350000 || b.Targets.WantsCents != 100000 || b.Targets.SavingsCents != 50000 {
		t.Errorf("70/20/10 targets = %+v", b.Targets)
	}

	// Existing budgets: Medical has one (to be cleared) and a one-month override on Rent.
	api.do("PUT", "/api/v1/budgets/"+itoa(gifts), tok, `{"amount_cents":5000}`)
	api.do("PUT", "/api/v1/budgets/"+itoa(rent)+"/months/"+month, tok, `{"amount_cents":99900}`)
	api.do("PATCH", "/api/v1/categories/"+itoa(travel), tok, `{"budget_group":"savings"}`)

	body := fmt.Sprintf(`{"template":"50_30_20","planned_income_cents":400000,"budgets":[
		{"category_id":%d,"amount_cents":150000},
		{"category_id":%d,"amount_cents":60000},
		{"category_id":%d,"amount_cents":20000},
		{"category_id":%d,"amount_cents":null}]}`, rent, dining, travel, gifts)
	r = api.do("PUT", "/api/v1/budgets/builder", tok, body)
	if r.status != http.StatusOK {
		t.Fatalf("save: %d %s", r.status, r.body)
	}
	var saved struct {
		BudgetedCents int64 `json:"budgeted_cents"`
		Groups        struct {
			NeedsCents   int64 `json:"needs_cents"`
			WantsCents   int64 `json:"wants_cents"`
			SavingsCents int64 `json:"savings_cents"`
		} `json:"groups"`
		PlannedIncomeCents *int64 `json:"planned_income_cents"`
		LeftCents          int64  `json:"left_cents"`
	}
	mustJSON(t, r.body, &saved)
	if saved.BudgetedCents != 230000 || saved.Groups.NeedsCents != 150000 || saved.Groups.WantsCents != 60000 ||
		saved.Groups.SavingsCents != 20000 || saved.LeftCents != 170000 || *saved.PlannedIncomeCents != 400000 {
		t.Errorf("saved = %+v", saved)
	}

	// The month's budget reflects the plan: Rent's override is gone, Medical has none.
	var month1 struct {
		Categories []struct {
			Category      struct{ ID int64 } `json:"category"`
			BudgetedCents *int64             `json:"budgeted_cents"`
			OverrideCents *int64             `json:"override_cents"`
		} `json:"categories"`
	}
	mustJSON(t, api.do("GET", "/api/v1/budgets?month="+month, tok, "").body, &month1)
	got := map[int64]*int64{}
	for _, c := range month1.Categories {
		got[c.Category.ID] = c.BudgetedCents
		if c.Category.ID == rent && c.OverrideCents != nil {
			t.Error("rent override kept")
		}
	}
	if got[rent] == nil || *got[rent] != 150000 || got[gifts] != nil || got[dining] == nil || *got[dining] != 60000 {
		t.Errorf("budgets after save: rent %v medical %v dining %v", got[rent], got[gifts], got[dining])
	}

	// Next time the builder opens with the saved plan.
	mustJSON(t, api.do("GET", "/api/v1/budgets/builder", tok, "").body, &b)
	if b.Template != "50_30_20" || b.SavedTemplate == nil || *b.SavedTemplate != "50_30_20" ||
		b.Income.PlannedCents == nil || *b.Income.PlannedCents != 400000 || b.IncomeCents != 400000 {
		t.Errorf("reopened builder: template %q saved %v income %d planned %v", b.Template, b.SavedTemplate, b.IncomeCents, b.Income.PlannedCents)
	}

	// Over income: budgets beyond the planned income leave a negative remainder.
	r = api.do("PUT", "/api/v1/budgets/builder", tok, fmt.Sprintf(
		`{"planned_income_cents":100000,"budgets":[{"category_id":%d,"amount_cents":150000}]}`, rent))
	mustJSON(t, r.body, &saved)
	if saved.LeftCents != -130000 { // 1,000 income - 2,300 budgeted (dining and travel kept)
		t.Errorf("over income left = %d, want -130000", saved.LeftCents)
	}

	// Clearing for all months removes the budget from past months too; from
	// this month on (the default), past months keep it.
	lastMonth := time.Now().AddDate(0, -1, 0).Format("2006-01")
	pastBudget := func(id int64) *int64 {
		var m struct {
			Categories []struct {
				Category      struct{ ID int64 } `json:"category"`
				BudgetedCents *int64             `json:"budgeted_cents"`
			} `json:"categories"`
		}
		mustJSON(t, api.do("GET", "/api/v1/budgets?month="+lastMonth, tok, "").body, &m)
		for _, c := range m.Categories {
			if c.Category.ID == id {
				return c.BudgetedCents
			}
		}
		return nil
	}
	if pastBudget(dining) == nil { // a first budget applies since the beginning
		t.Fatal("dining has no budget last month")
	}
	api.do("PUT", "/api/v1/budgets/builder", tok, fmt.Sprintf(`{"budgets":[{"category_id":%d,"amount_cents":null}]}`, dining))
	if pastBudget(dining) == nil {
		t.Error("clearing from this month removed last month's budget")
	}
	api.do("PUT", "/api/v1/budgets/builder", tok, fmt.Sprintf(`{"applies_from":"all_months","budgets":[{"category_id":%d,"amount_cents":null}]}`, dining))
	if b := pastBudget(dining); b != nil {
		t.Errorf("all_months clear kept last month's budget %d", *b)
	}

	for name, bad := range map[string]string{
		"income category": fmt.Sprintf(`{"budgets":[{"category_id":%d,"amount_cents":100}]}`, cats["Income"].ID),
		"listed twice":    fmt.Sprintf(`{"budgets":[{"category_id":%d,"amount_cents":1},{"category_id":%d,"amount_cents":2}]}`, rent, rent),
		"negative":        fmt.Sprintf(`{"budgets":[{"category_id":%d,"amount_cents":-1}]}`, rent),
		"unknown":         `{"budgets":[{"category_id":99999,"amount_cents":1}]}`,
		"template":        `{"template":"60_40","budgets":[]}`,
		"no budgets":      `{"template":"none"}`,
		"applies_from":    `{"applies_from":"next_year","budgets":[]}`,
	} {
		if r := api.do("PUT", "/api/v1/budgets/builder", tok, bad); r.status != http.StatusBadRequest {
			t.Errorf("%s: status %d %s, want 400", name, r.status, r.body)
		}
	}
	if r := api.do("GET", "/api/v1/budgets/builder?template=60_40", tok, ""); r.status != http.StatusBadRequest {
		t.Errorf("bad template query: %d", r.status)
	}
	if r := api.do("GET", "/api/v1/budgets/builder?income_cents=lots", tok, ""); r.status != http.StatusBadRequest {
		t.Errorf("bad income query: %d", r.status)
	}
}
