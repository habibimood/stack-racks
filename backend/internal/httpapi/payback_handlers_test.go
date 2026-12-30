package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"personalfinance/backend/internal/plaid/plaidtest"
)

type paybackTxn struct {
	ID          int64  `json:"id"`
	Description string `json:"description"`
	Amount      int64  `json:"amount_cents"`
	Flow        string `json:"flow"`
	Counted     int64  `json:"counted_cents"`
	PaidBack    int64  `json:"paid_back_cents"`
	Payback     *struct {
		For *struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"for_transaction"`
		Tag     bool  `json:"tag"`
		Applied int64 `json:"applied_cents"`
		Parts   []struct {
			Category *struct {
				Name string `json:"name"`
			} `json:"category"`
			Cents int64 `json:"cents"`
		} `json:"parts"`
	} `json:"payback"`
}

// paybackTxns lists transactions (removed ones too) keyed by bank description.
func paybackTxns(e *ruleEnv) map[string]paybackTxn {
	e.t.Helper()
	var page struct {
		Transactions []paybackTxn `json:"transactions"`
	}
	r := e.api.do("GET", "/api/v1/transactions?include_hidden=true&include_removed=true&limit=500", e.tok, "")
	if r.status != 200 {
		e.t.Fatalf("list: %d %s", r.status, r.body)
	}
	mustJSON(e.t, r.body, &page)
	m := map[string]paybackTxn{}
	for _, x := range page.Transactions {
		m[x.Description] = x
	}
	return m
}

func monthReport(e *ruleEnv, month string) monthlyReport {
	e.t.Helper()
	var rep monthlyReport
	r := e.api.do("GET", "/api/v1/reports/monthly?month="+month, e.tok, "")
	if r.status != 200 {
		e.t.Fatalf("report %s: %d %s", month, r.status, r.body)
	}
	mustJSON(e.t, r.body, &rep)
	return rep
}

func spendingOf(rep monthlyReport, category string) int64 {
	for _, c := range rep.Spending {
		if c.Category.Name == category {
			return c.Amount
		}
	}
	return 0
}

func (e *ruleEnv) mustPatch(id int64, body string) {
	e.t.Helper()
	if r := e.patch(id, body); r.status != 200 {
		e.t.Fatalf("patch %d %s: %d %s", id, body, r.status, r.body)
	}
}

// zelleIn is money received from a person on checking (Plaid: negative = in).
func zelleIn(id, amount, date string) string {
	return plaidTxnAt(id, "acc-chk", "-"+amount, date, "", "TRANSFER_IN", "TRANSFER_IN_ACCOUNT_TRANSFER", false)
}

func TestPaybackForPurchase(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(
		plaidTxnAt("hotel", "acc-cc", "900.00", "2026-11-10", "Hilton", "TRAVEL", "TRAVEL_LODGING", false),
		plaidTxnAt("coffee", "acc-cc", "5.00", "2026-11-11", "Starbucks", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", false),
		plaidTxnAt("pay", "acc-chk", "-1000.00", "2026-12-01", "", "INCOME", "INCOME_SALARY", false),
		zelleIn("sam", "300.00", "2026-12-02"),
		zelleIn("ana", "350.00", "2026-12-05"),
		zelleIn("lee", "400.00", "2026-12-08"),
	)
	tx := paybackTxns(e)
	hotel := tx["POS hotel"].ID
	for _, z := range []string{"POS sam", "POS ana", "POS lee"} {
		e.mustPatch(tx[z].ID, `{"payback_for_id":`+itoa(hotel)+`}`)
	}

	// The paybacks fill the hotel oldest first: 300 + 350 + 250 of Lee's 400;
	// Lee's other 150 is still money received from a person.
	tx = paybackTxns(e)
	if h := tx["POS hotel"]; h.PaidBack != 90000 || h.Counted != 0 || h.Amount != -90000 || h.Flow != "spending" {
		t.Errorf("hotel: %+v", h)
	}
	for z, want := range map[string][2]int64{"POS sam": {30000, 0}, "POS ana": {35000, 0}, "POS lee": {25000, 15000}} {
		x := tx[z]
		if x.Flow != "payback" || x.Payback == nil || x.Payback.For == nil || x.Payback.For.ID != hotel ||
			x.Payback.For.Name != "Hilton" || x.Payback.Applied != want[0] || x.Counted != want[1] {
			t.Errorf("%s: %+v %+v", z, x, x.Payback)
		}
	}

	// The purchase's month drops by what was paid back; the paybacks' month no
	// longer counts them as received money (only Lee's extra 150).
	nov := monthReport(e, "2026-11")
	if nov.Totals.Spending != 500 || spendingOf(nov, "Travel") != 0 || spendingOf(nov, "Food & Drink") != 500 {
		t.Errorf("november: %+v %+v", nov.Totals, nov.Spending)
	}
	dec := monthReport(e, "2026-12")
	if dec.Totals.Received != 15000 || dec.Totals.Spending != 0 || dec.Totals.CashFlow != 100000+15000 {
		t.Errorf("december: %+v", dec.Totals)
	}
	var detail categoryDetail
	mustJSON(t, e.api.do("GET", "/api/v1/reports/monthly/transactions?month=2026-11&flow=spending&category_id="+itoa(e.categoryID("Travel")), e.tok, "").body, &detail)
	if detail.Total != 0 || len(detail.Transactions) != 1 {
		t.Errorf("travel detail: %+v", detail)
	}

	// Unlinking Lee frees the rest: the hotel is 650 paid back and Lee's 400 is
	// received money again.
	e.mustPatch(tx["POS lee"].ID, `{"payback_for_id":null}`)
	tx = paybackTxns(e)
	if tx["POS hotel"].PaidBack != 65000 || tx["POS lee"].Flow != "transfer_external" || tx["POS lee"].Payback != nil {
		t.Errorf("after unlink: hotel %+v, lee %+v", tx["POS hotel"], tx["POS lee"])
	}
	if nov := monthReport(e, "2026-11"); spendingOf(nov, "Travel") != 25000 {
		t.Errorf("november travel after unlink: %+v", nov.Spending)
	}
	if dec := monthReport(e, "2026-12"); dec.Totals.Received != 40000 {
		t.Errorf("december after unlink: %+v", dec.Totals)
	}

	// Hiding the purchase stops its paybacks from applying; they count as
	// received money again but stay linked.
	e.mustPatch(hotel, `{"hidden":true}`)
	tx = paybackTxns(e)
	if s := tx["POS sam"]; s.Flow != "transfer_external" || s.Payback == nil || s.Payback.For.ID != hotel || s.Payback.Applied != 0 || s.Counted != 30000 {
		t.Errorf("sam with hidden hotel: %+v %+v", s, s.Payback)
	}
	if dec := monthReport(e, "2026-12"); dec.Totals.Received != 105000 {
		t.Errorf("december with hidden hotel: %+v", dec.Totals)
	}
}

func TestPaybackValidation(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(
		plaidTxnAt("hotel", "acc-cc", "900.00", "2026-11-10", "Hilton", "TRAVEL", "TRAVEL_LODGING", false),
		plaidTxnAt("pay", "acc-chk", "-1000.00", "2026-11-01", "", "INCOME", "INCOME_SALARY", false),
		zelleIn("sam", "300.00", "2026-11-12"),
	)
	tx := paybackTxns(e)
	hotel, pay, sam := tx["POS hotel"].ID, tx["POS pay"].ID, tx["POS sam"].ID

	for _, c := range []struct {
		id         int64
		body, want string
	}{
		{hotel, `{"payback_for_id":` + itoa(pay) + `}`, "money received from people"}, // a purchase can't be a payback
		{pay, `{"payback_for_id":` + itoa(hotel) + `}`, "money received from people"},
		{sam, `{"payback_for_id":` + itoa(pay) + `}`, "purchase that counts as spending"},
		{sam, `{"payback_for_id":` + itoa(sam) + `}`, "itself"},
		{sam, `{"payback_for_id":99999}`, "no such transaction"},
		{sam, `{"payback_for_id":0}`, "transaction id or null"},
		{sam, `{"payback_tag":true}`, "requires a tag"},
		{sam, `{"payback_tag":"yes"}`, "boolean"},
		{sam, `{"payback_for_id":` + itoa(hotel) + `,"payback_tag":true}`, "purchase or for the tag"},
	} {
		r := e.patch(c.id, c.body)
		if r.status != http.StatusBadRequest || !strings.Contains(string(r.body), c.want) {
			t.Errorf("%s: %d %s", c.body, r.status, r.body)
		}
	}
	if tx := paybackTxns(e); tx["POS sam"].Payback != nil || tx["POS hotel"].PaidBack != 0 {
		t.Errorf("a refused edit changed something: %+v %+v", tx["POS sam"], tx["POS hotel"])
	}

	// The purchases offered for Sam's money: the hotel, with what's left.
	var targets struct {
		Targets []struct {
			Transaction struct {
				ID int64 `json:"id"`
			} `json:"transaction"`
			Remaining int64 `json:"remaining_cents"`
		} `json:"targets"`
	}
	mustJSON(t, e.api.do("GET", "/api/v1/transactions/"+itoa(sam)+"/payback-targets", e.tok, "").body, &targets)
	if len(targets.Targets) != 1 || targets.Targets[0].Transaction.ID != hotel || targets.Targets[0].Remaining != 90000 {
		t.Errorf("targets: %+v", targets)
	}
	e.mustPatch(sam, `{"payback_for_id":`+itoa(hotel)+`}`)
	mustJSON(t, e.api.do("GET", "/api/v1/transactions/"+itoa(sam)+"/payback-targets", e.tok, "").body, &targets)
	if len(targets.Targets) != 1 || targets.Targets[0].Remaining != 90000 { // its own share doesn't count
		t.Errorf("targets once linked: %+v", targets)
	}
	if r := e.api.do("GET", "/api/v1/transactions/"+itoa(hotel)+"/payback-targets", e.tok, ""); r.status != http.StatusBadRequest {
		t.Errorf("targets for a purchase: %d %s", r.status, r.body)
	}

	// Recategorizing the money as income ends the payback without an edit to it.
	e.mustPatch(sam, `{"category_id":`+itoa(e.categoryID("Income"))+`}`)
	if tx := paybackTxns(e); tx["POS sam"].Flow != "income" || tx["POS hotel"].PaidBack != 0 {
		t.Errorf("payback recategorized as income: %+v %+v", tx["POS sam"], tx["POS hotel"])
	}
}

func TestPaybackForTag(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(
		plaidTxnAt("hotel", "acc-cc", "300.00", "2026-11-10", "Hilton", "TRAVEL", "TRAVEL_LODGING", false),
		plaidTxnAt("dinner", "acc-cc", "100.00", "2026-11-11", "Joe's", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", false),
		plaidTxnAt("snack", "acc-cc", "9.00", "2026-12-03", "Kiosk", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", false),
		zelleIn("sam", "200.00", "2026-12-02"),
		zelleIn("ana", "500.00", "2026-12-04"),
	)
	tx := paybackTxns(e)
	for _, d := range []string{"POS hotel", "POS dinner", "POS sam", "POS ana"} {
		e.mustPatch(tx[d].ID, `{"tag_name":"Trip"}`)
	}
	// Tagging alone changes nothing: a payback is an explicit choice.
	if dec := monthReport(e, "2026-12"); dec.Totals.Received != 70000 || dec.Totals.Spending != 900 {
		t.Fatalf("tagged only: %+v", dec.Totals)
	}

	// Sam's 200 is split over the trip's spending (300 travel, 100 food) in
	// Sam's own month: 150 and 50.
	e.mustPatch(tx["POS sam"].ID, `{"payback_tag":true}`)
	sam := paybackTxns(e)["POS sam"]
	if sam.Flow != "payback" || sam.Payback == nil || !sam.Payback.Tag || sam.Payback.Applied != 20000 || sam.Counted != 0 ||
		len(sam.Payback.Parts) != 2 || sam.Payback.Parts[0].Category.Name != "Travel" || sam.Payback.Parts[0].Cents != 15000 ||
		sam.Payback.Parts[1].Category.Name != "Food & Drink" || sam.Payback.Parts[1].Cents != 5000 {
		t.Fatalf("sam: %+v %+v", sam, sam.Payback)
	}
	dec := monthReport(e, "2026-12")
	if dec.Totals.Spending != 900-20000 || spendingOf(dec, "Travel") != -15000 || spendingOf(dec, "Food & Drink") != 900-5000 || dec.Totals.Received != 50000 {
		t.Errorf("december: %+v %+v", dec.Totals, dec.Spending)
	}
	if nov := monthReport(e, "2026-11"); nov.Totals.Spending != 40000 {
		t.Errorf("november is unchanged: %+v", nov.Totals)
	}
	var detail categoryDetail
	mustJSON(t, e.api.do("GET", "/api/v1/reports/monthly/transactions?month=2026-12&flow=spending&category_id="+itoa(e.categoryID("Travel")), e.tok, "").body, &detail)
	if detail.Total != -15000 || len(detail.Transactions) != 1 || detail.Transactions[0].Description != "POS sam" {
		t.Errorf("travel detail: %+v", detail)
	}

	// Ana's 500 can only take the trip down to zero: 200 applies (150 travel,
	// 50 food), the other 300 stays received money.
	e.mustPatch(tx["POS ana"].ID, `{"payback_tag":true}`)
	ana := paybackTxns(e)["POS ana"]
	if ana.Payback.Applied != 20000 || ana.Counted != 30000 {
		t.Errorf("ana: %+v %+v", ana, ana.Payback)
	}
	if dec := monthReport(e, "2026-12"); dec.Totals.Received != 30000 || dec.Totals.Spending != 900-40000 {
		t.Errorf("december with ana: %+v", dec.Totals)
	}

	var rep struct {
		Spending   int64 `json:"spending_cents"`
		Total      int64 `json:"total_cents"`
		Categories []struct {
			Category *struct {
				Name string `json:"name"`
			} `json:"category"`
			Spending int64 `json:"spending_cents"`
		} `json:"categories"`
	}
	tagID := listTags(e)["Trip"].ID
	mustJSON(t, e.api.do("GET", "/api/v1/reports/tags/"+itoa(tagID), e.tok, "").body, &rep)
	if rep.Spending != 0 || rep.Total != 0 || len(rep.Categories) != 2 || rep.Categories[0].Spending != 0 || rep.Categories[1].Spending != 0 {
		t.Errorf("tag report: %+v", rep)
	}

	// Removing the tag from the money ends its tag payback.
	e.mustPatch(tx["POS ana"].ID, `{"tag_id":null}`)
	if ana := paybackTxns(e)["POS ana"]; ana.Payback != nil || ana.Flow != "transfer_external" {
		t.Errorf("ana untagged: %+v", ana)
	}
	// Switching Sam to a purchase payback clears the tag payback.
	e.mustPatch(tx["POS sam"].ID, `{"payback_for_id":`+itoa(tx["POS dinner"].ID)+`}`)
	if sam := paybackTxns(e)["POS sam"]; sam.Payback == nil || sam.Payback.Tag || sam.Payback.For == nil || sam.Payback.Applied != 10000 || sam.Counted != 10000 {
		t.Errorf("sam switched to dinner: %+v %+v", sam, sam.Payback)
	}
}

func TestPaybackSurvivesPosting(t *testing.T) {
	e := newRuleEnv(t)
	e.sync(
		plaidTxnAt("hotel-p", "acc-cc", "900.00", "2026-11-10", "Hilton", "TRAVEL", "TRAVEL_LODGING", true),
		plaidTxnAt("sam-p", "acc-chk", "-300.00", "2026-11-12", "", "TRANSFER_IN", "TRANSFER_IN_ACCOUNT_TRANSFER", true),
	)
	tx := paybackTxns(e)
	e.mustPatch(tx["POS sam-p"].ID, `{"payback_for_id":`+itoa(tx["POS hotel-p"].ID)+`}`)

	// Both post under new ids and the pending ones are removed.
	posted := func(id, pendingID, account, amount, date, primary, detailed, merchant string) string {
		s := plaidTxnAt(id, account, amount, date, merchant, primary, detailed, false)
		return strings.Replace(s, `"pending":false,`, `"pending":false,"pending_transaction_id":"`+pendingID+`",`, 1)
	}
	e.cursor++
	e.fake.Mu.Lock()
	e.fake.SyncPages = []string{plaidtest.SyncPage(
		"["+posted("hotel", "hotel-p", "acc-cc", "900.00", "2026-11-11", "TRAVEL", "TRAVEL_LODGING", "Hilton")+","+
			posted("sam", "sam-p", "acc-chk", "-300.00", "2026-11-13", "TRANSFER_IN", "TRANSFER_IN_ACCOUNT_TRANSFER", "")+"]",
		"", `[{"transaction_id":"hotel-p"},{"transaction_id":"sam-p"}]`, "", "c"+itoa(int64(e.cursor)), false)}
	e.fake.Mu.Unlock()
	if r := e.api.do("POST", "/api/v1/plaid/items/"+itoa(e.itemID)+"/sync", e.tok, ""); r.status != http.StatusOK {
		t.Fatalf("sync: %d %s", r.status, r.body)
	}

	tx = paybackTxns(e)
	hotel, sam := tx["POS hotel"], tx["POS sam"]
	if hotel.PaidBack != 30000 || sam.Payback == nil || sam.Payback.For == nil || sam.Payback.For.ID != hotel.ID || sam.Flow != "payback" {
		t.Errorf("posted: hotel %+v, sam %+v", hotel, sam)
	}
	if p := tx["POS sam-p"]; p.Flow != "excluded" || p.Payback == nil || p.Payback.Applied != 0 {
		t.Errorf("removed pending payback: %+v", p)
	}
	if nov := monthReport(e, "2026-11"); nov.Totals.Spending != 60000 || nov.Totals.Received != 0 {
		t.Errorf("november: %+v", nov.Totals)
	}
}
