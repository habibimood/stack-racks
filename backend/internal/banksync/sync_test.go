package banksync

import (
	"strings"
	"testing"
	"time"

	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/plaid/plaidtest"
	"personalfinance/backend/internal/transactions"
)

// ptxn builds a Plaid transaction JSON object. extra is appended verbatim
// (e.g. `,"pending":true`).
func ptxn(id, account, amount, primary, detailed, extra string) string {
	return `{"transaction_id":"` + id + `","account_id":"` + account + `","amount":` + amount +
		`,"iso_currency_code":"USD","date":"2026-11-10","authorized_date":"2026-11-09","name":"BANK DESC ` + id + `"` +
		`,"merchant_name":"Merchant ` + id + `","logo_url":"https://logo.example/` + id + `.png","pending":false` +
		`,"personal_finance_category":{"primary":"` + primary + `","detailed":"` + detailed + `","confidence_level":"HIGH"}` + extra + `}`
}

func arr(items ...string) string { return "[" + strings.Join(items, ",") + "]" }

func (h *harness) link(t *testing.T) int64 {
	t.Helper()
	item, err := h.svc.LinkSandboxItem(h.ctx, "")
	if err != nil {
		t.Fatalf("link: %v", err)
	}
	return item.ID
}

func (h *harness) queue(pages ...string) {
	h.fake.Mu.Lock()
	defer h.fake.Mu.Unlock()
	h.fake.SyncPages = append(h.fake.SyncPages, pages...)
}

func (h *harness) txns(t *testing.T, f transactions.ListFilter) map[string]transactions.Transaction {
	t.Helper()
	f.Limit = transactions.MaxLimit
	page, err := transactions.NewService(h.conn).List(h.ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]transactions.Transaction{}
	for _, tx := range page.Transactions {
		out[strings.TrimPrefix(tx.Description, "BANK DESC ")] = tx
	}
	return out
}

func (h *harness) cursor(t *testing.T, id int64) string {
	t.Helper()
	var c *string
	if err := h.conn.QueryRowContext(h.ctx, "SELECT transactions_cursor FROM plaid_items WHERE id = ?", id).Scan(&c); err != nil {
		t.Fatal(err)
	}
	if c == nil {
		return ""
	}
	return *c
}

func TestSyncImportsTransactionsAcrossPages(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	id := h.link(t)

	h.queue(
		plaidtest.SyncPage(arr(
			ptxn("t1", "acc-chk", "12.34", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", ""),
			ptxn("t2", "acc-cc", "-25.00", "GENERAL_MERCHANDISE", "GENERAL_MERCHANDISE_ONLINE_MARKETPLACES", ""), // refund: money in
			ptxn("t3", "acc-cad", "5", "OTHER", "OTHER_OTHER", ""),                                               // account not imported (CAD)
			strings.Replace(ptxn("t4", "acc-chk", "9", "OTHER", "OTHER_OTHER", ""), `"USD"`, `"EUR"`, 1),         // non-USD txn
		), "", "", "", "c1", true),
		plaidtest.SyncPage(
			arr(ptxn("t5", "acc-sav", "1", "SOMETHING_NEW", "SOMETHING_NEW_X", "")),
			arr(ptxn("t1", "acc-chk", "12.35", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", "")),
			"",
			`[{"account_id":"acc-cc","name":"Plaid Credit Card","mask":"3333","type":"credit","subtype":"credit card",
			   "balances":{"available":1500,"current":500.00,"limit":2000,"iso_currency_code":"USD"}}]`,
			"c2", false),
	)

	res, err := h.svc.SyncItem(h.ctx, id)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if res != (SyncResult{Added: 3, Modified: 1, Removed: 0, Skipped: 2, Posted: 3}) {
		t.Fatalf("result = %+v", res)
	}

	got := h.txns(t, transactions.ListFilter{})
	if len(got) != 3 {
		t.Fatalf("transactions = %d, want 3", len(got))
	}
	t1 := got["t1"]
	if t1.AmountCents != -1235 || t1.Category == nil || t1.Category.Name != "Food & Drink" || t1.Name != "Merchant t1" ||
		t1.MerchantLogoURL == nil || *t1.PlaidCategoryDetailed != "FOOD_AND_DRINK_COFFEE" || t1.Date != "2026-11-10" {
		t.Errorf("t1 = %+v", t1)
	}
	if t2 := got["t2"]; t2.AmountCents != 2500 || t2.Category.Name != "General Merchandise" {
		t.Errorf("refund t2 amount=%d category=%v, want +2500 General Merchandise", t2.AmountCents, t2.Category)
	}
	if t5 := got["t5"]; t5.Category == nil || t5.Category.Name != "Other" {
		t.Errorf("unknown primary should map to Other: %+v", t5.Category)
	}

	if c := h.cursor(t, id); c != "c2" {
		t.Errorf("cursor = %q, want c2", c)
	}
	h.fake.Mu.Lock()
	cursors := append([]string(nil), h.fake.SyncCursors...)
	opts, _ := h.fake.Bodies["/transactions/sync"]["options"].(map[string]any)
	h.fake.Mu.Unlock()
	if strings.Join(cursors, ",") != ",c1" {
		t.Errorf("cursors sent = %q", cursors)
	}
	if opts["personal_finance_category_version"] != "v2" {
		t.Errorf("sync options = %v, want PFC v2", opts)
	}

	// Balances from the sync response are applied (credit card negated).
	list, _ := h.accounts.List(h.ctx, false)
	for _, a := range list {
		if a.Type == "credit_card" && *a.Balance.CurrentCents != -50000 {
			t.Errorf("card balance = %d, want -50000", *a.Balance.CurrentCents)
		}
	}
	item, _ := h.svc.GetItem(h.ctx, id)
	if item.Status != "ok" || item.LastSyncedAt == nil {
		t.Errorf("item after sync = %+v", item)
	}

	// The next sync resumes from the saved cursor.
	if _, err := h.svc.SyncItem(h.ctx, id); err != nil {
		t.Fatal(err)
	}
	h.fake.Mu.Lock()
	last := h.fake.SyncCursors[len(h.fake.SyncCursors)-1]
	h.fake.Mu.Unlock()
	if last != "c2" {
		t.Errorf("second sync cursor = %q, want c2", last)
	}

	if strings.Contains(h.logs.String(), fakeAccessToken) || strings.Contains(h.logs.String(), "Merchant") {
		t.Error("logs contain the access token or transaction details")
	}
}

func TestSyncPendingToPostedKeepsEditsAndFlagsRemoved(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	id := h.link(t)
	txSvc := transactions.NewService(h.conn)

	h.queue(plaidtest.SyncPage(arr(ptxn("p1", "acc-chk", "40.00", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", `,"pending":true`)), "", "", "", "c1", false))
	if res, err := h.svc.SyncItem(h.ctx, id); err != nil || res.Posted != 0 {
		t.Fatalf("pending sync = %+v, %v (pending is not posted yet)", res, err)
	}
	pending := h.txns(t, transactions.ListFilter{})["p1"]
	if !pending.Pending {
		t.Fatalf("p1 should be pending: %+v", pending)
	}

	// The user edits the pending transaction.
	cats, _ := txSvc.Categories(h.ctx)
	var travel int64
	for _, c := range cats {
		if c.Name == "Travel" {
			travel = c.ID
		}
	}
	name, notes, hidden := "Team dinner", "split with Sam", true
	if _, err := txSvc.Update(h.ctx, pending.ID, transactions.UpdateInput{
		SetCategory: true, CategoryID: &travel,
		SetDisplayName: true, DisplayName: &name,
		SetNotes: true, Notes: &notes,
		Hidden: &hidden,
	}); err != nil {
		t.Fatal(err)
	}

	// It posts: Plaid adds the posted txn and removes the pending one.
	h.queue(plaidtest.SyncPage(
		arr(ptxn("t1", "acc-chk", "45.00", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", `,"pending_transaction_id":"p1"`)),
		"", `[{"transaction_id":"p1","account_id":"acc-chk"}]`, "", "c2", false))
	res, err := h.svc.SyncItem(h.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 || res.Removed != 1 || res.Posted != 1 {
		t.Fatalf("result = %+v", res)
	}

	if n := len(h.txns(t, transactions.ListFilter{})); n != 0 {
		t.Errorf("default list should hide both (posted inherited hidden, pending removed): %d", n)
	}
	visible := h.txns(t, transactions.ListFilter{IncludeHidden: true})
	posted, ok := visible["t1"]
	if !ok || len(visible) != 1 {
		t.Fatalf("include_hidden list = %v", visible)
	}
	if posted.Name != "Team dinner" || *posted.Notes != notes || !posted.Hidden || posted.Category.Name != "Travel" ||
		!posted.CategoryOverridden || posted.BankCategory.Name != "Food & Drink" || posted.AmountCents != -4500 || posted.Pending {
		t.Errorf("posted = %+v", posted)
	}
	all := h.txns(t, transactions.ListFilter{IncludeHidden: true, IncludeRemoved: true})
	if p := all["p1"]; p.RemovedAt == nil {
		t.Errorf("pending should be kept and flagged removed: %+v", p)
	}

	// A later bank modification does not overwrite the user's edits.
	h.queue(plaidtest.SyncPage("", arr(ptxn("t1", "acc-chk", "46.00", "TRAVEL", "TRAVEL_FLIGHTS", "")), "", "", "c3", false))
	if _, err := h.svc.SyncItem(h.ctx, id); err != nil {
		t.Fatal(err)
	}
	after := h.txns(t, transactions.ListFilter{IncludeHidden: true})["t1"]
	if after.AmountCents != -4600 || after.Name != "Team dinner" || after.Category.Name != "Travel" || after.BankCategory.Name != "Travel" || !after.Hidden {
		t.Errorf("after bank update = %+v", after)
	}
}

func TestSyncRestartsAfterMutationDuringPagination(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	id := h.link(t)
	h.queue(plaidtest.SyncPage("", "", "", "", "c0", false))
	if _, err := h.svc.SyncItem(h.ctx, id); err != nil {
		t.Fatal(err)
	}

	h.queue(
		plaidtest.SyncPage(arr(ptxn("a", "acc-chk", "1", "OTHER", "OTHER_OTHER", "")), "", "", "", "c1", true),
		"ERROR:"+plaid.CodeSyncMutationDuringPagination,
		plaidtest.SyncPage(arr(ptxn("a", "acc-chk", "1", "OTHER", "OTHER_OTHER", "")), "", "", "", "c1", true),
		plaidtest.SyncPage(arr(ptxn("b", "acc-chk", "2", "OTHER", "OTHER_OTHER", "")), "", "", "", "c2", false),
	)
	res, err := h.svc.SyncItem(h.ctx, id)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if res.Added != 2 || res.Modified != 0 {
		t.Fatalf("result = %+v (the discarded attempt must not be applied twice)", res)
	}
	h.fake.Mu.Lock()
	cursors := strings.Join(h.fake.SyncCursors[1:], ",")
	h.fake.Mu.Unlock()
	if cursors != "c0,c1,c0,c1" {
		t.Errorf("cursors = %q, want restart from c0", cursors)
	}
	if c := h.cursor(t, id); c != "c2" {
		t.Errorf("cursor = %q", c)
	}
}

func TestSyncLoginRequiredMarksItemAndIsSkippedBySchedule(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	id := h.link(t)
	h.fake.Mu.Lock()
	h.fake.Fail["/transactions/sync"] = plaid.CodeItemLoginRequired
	h.fake.Mu.Unlock()

	if _, err := h.svc.SyncItem(h.ctx, id); plaid.ErrorCode(err) != plaid.CodeItemLoginRequired {
		t.Fatalf("err = %v", err)
	}
	item, _ := h.svc.GetItem(h.ctx, id)
	if item.Status != "login_required" || item.LastErrorCode == nil || *item.LastErrorCode != plaid.CodeItemLoginRequired || item.LastSyncedAt != nil {
		t.Fatalf("item = %+v", item)
	}

	before := h.fake.Called("/transactions/sync")
	h.svc.SyncDue(h.ctx, 24*time.Hour)
	if h.fake.Called("/transactions/sync") != before {
		t.Error("scheduler should skip items that need the user to log in")
	}
}

func TestSyncFailureStoresNothingAndKeepsCursor(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	id := h.link(t)
	h.queue(plaidtest.SyncPage(arr(
		ptxn("ok", "acc-chk", "1.00", "OTHER", "OTHER_OTHER", ""),
		ptxn("bad", "acc-chk", "1e3", "OTHER", "OTHER_OTHER", ""), // exponent: rejected by money.ParseCents
	), "", "", "", "c1", false))

	if _, err := h.svc.SyncItem(h.ctx, id); err == nil {
		t.Fatal("expected error")
	}
	if n := len(h.txns(t, transactions.ListFilter{IncludeHidden: true, IncludeRemoved: true})); n != 0 {
		t.Errorf("stored %d transactions from a failed sync", n)
	}
	if c := h.cursor(t, id); c != "" {
		t.Errorf("cursor advanced to %q after failure", c)
	}
	if item, _ := h.svc.GetItem(h.ctx, id); item.Status != "error" {
		t.Errorf("status = %q, want error", item.Status)
	}

	// The next sync succeeds and resets the status.
	h.queue(plaidtest.SyncPage(arr(ptxn("ok", "acc-chk", "1.00", "OTHER", "OTHER_OTHER", "")), "", "", "", "c1", false))
	if _, err := h.svc.SyncItem(h.ctx, id); err != nil {
		t.Fatal(err)
	}
	if item, _ := h.svc.GetItem(h.ctx, id); item.Status != "ok" || item.LastErrorCode != nil {
		t.Errorf("item after recovery = %+v", item)
	}
}

func TestSyncDueRespectsInterval(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	h.link(t)
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	h.svc.SetNow(func() time.Time { return now })
	runs := func() int {
		t.Helper()
		r, err := h.svc.SyncRunsSince(h.ctx, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		return len(r)
	}

	h.svc.SyncDue(h.ctx, 24*time.Hour) // never synced: due
	if n := h.fake.Called("/transactions/sync"); n != 1 {
		t.Fatalf("first SyncDue calls = %d, want 1", n)
	}
	if n := runs(); n != 1 {
		t.Fatalf("runs after first SyncDue = %d, want 1", n)
	}
	now = now.Add(23 * time.Hour)
	h.svc.SyncDue(h.ctx, 24*time.Hour)
	if n := h.fake.Called("/transactions/sync"); n != 1 {
		t.Fatalf("synced again after 23h: calls = %d", n)
	}
	if n := runs(); n != 1 {
		t.Fatalf("a check with nothing due recorded a run: %d", n)
	}
	now = now.Add(2 * time.Hour)
	h.svc.SyncDue(h.ctx, 24*time.Hour)
	if n := h.fake.Called("/transactions/sync"); n != 2 {
		t.Fatalf("not synced after 25h: calls = %d", n)
	}
	if n := runs(); n != 2 {
		t.Fatalf("runs after 25h = %d, want 2", n)
	}
}

func TestSyncRunsRecordPostedCounts(t *testing.T) {
	h := newHarness(t, plaid.EnvSandbox)
	id := h.link(t)
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	h.svc.SetNow(func() time.Time { return now })
	if r, _ := h.svc.SyncRunsSince(h.ctx, time.Time{}); len(r) != 0 {
		t.Fatalf("linking recorded a run: %+v", r)
	}

	// Scheduled: two posted, one pending.
	h.queue(plaidtest.SyncPage(arr(
		ptxn("t1", "acc-chk", "12.00", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", ""),
		ptxn("t2", "acc-chk", "8.00", "FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", ""),
		ptxn("p3", "acc-chk", "30.00", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", `,"pending":true`),
	), "", "", "", "c1", false))
	h.svc.SyncDue(h.ctx, 24*time.Hour)

	// Sync now, an hour later: the pending one posts in place (same id).
	now = now.Add(time.Hour)
	h.queue(plaidtest.SyncPage("[]",
		arr(ptxn("p3", "acc-chk", "31.00", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", "")), "", "", "c2", false))
	res, err := h.svc.SyncNow(h.ctx, id)
	if err != nil || res.Posted != 1 || res.Modified != 1 {
		t.Fatalf("sync now = %+v, %v", res, err)
	}

	got, err := h.svc.SyncRunsSince(h.ctx, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
	if err != nil || len(got) != 2 {
		t.Fatalf("runs = %+v, %v", got, err)
	}
	want := []SyncRun{
		{ID: got[0].ID, SyncedAt: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), Manual: false, BankCount: 1, PostedCount: 2},
		{ID: got[1].ID, SyncedAt: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Manual: true, BankCount: 1, PostedCount: 1},
	}
	if got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("runs = %+v, want %+v", got, want)
	}
	if later, _ := h.svc.SyncRunsSince(h.ctx, now.Add(time.Minute)); len(later) != 0 {
		t.Errorf("since filter: %+v", later)
	}
}
