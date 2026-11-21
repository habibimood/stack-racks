package transfers

import (
	"context"
	"database/sql"
	"testing"

	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/dbtest"
)

const ts = "2026-11-18T00:00:00Z"

type fixture struct {
	t    *testing.T
	conn *sql.DB
	q    *db.Queries
	n    int
}

func newFixture(t *testing.T) *fixture {
	conn := dbtest.New(t)
	return &fixture{t: t, conn: conn, q: db.New(conn)}
}

func (f *fixture) exec(query string, args ...any) sql.Result {
	f.t.Helper()
	res, err := f.conn.Exec(query, args...)
	if err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	return res
}

func (f *fixture) account(typ string) int64 {
	res := f.exec(`INSERT INTO accounts (name, type, created_at, updated_at) VALUES (?, ?, ?, ?)`, typ, typ, ts, ts)
	id, _ := res.LastInsertId()
	return id
}

// category returns the id of the category with the given name.
func (f *fixture) category(name string) int64 {
	f.t.Helper()
	var id int64
	if err := f.conn.QueryRow(`SELECT id FROM categories WHERE name = ?`, name).Scan(&id); err != nil {
		f.t.Fatalf("category %q: %v", name, err)
	}
	return id
}

func (f *fixture) txn(account int64, date string, cents int64, category string) int64 {
	f.n++
	res := f.exec(`INSERT INTO transactions (account_id, source, external_id, date, amount_cents, description,
		bank_category_id, created_at, updated_at) VALUES (?, 'plaid', ?, ?, ?, 'x', ?, ?, ?)`,
		account, "t"+string(rune('a'+f.n)), date, cents, f.category(category), ts, ts)
	id, _ := res.LastInsertId()
	return id
}

func (f *fixture) reconcile() {
	f.t.Helper()
	if err := Reconcile(context.Background(), f.q, ts); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) match(id int64) int64 {
	f.t.Helper()
	var m sql.NullInt64
	if err := f.conn.QueryRow(`SELECT transfer_match_id FROM transactions WHERE id = ?`, id).Scan(&m); err != nil {
		f.t.Fatal(err)
	}
	return m.Int64
}

func (f *fixture) wantPair(a, b int64) {
	f.t.Helper()
	if f.match(a) != b || f.match(b) != a {
		f.t.Fatalf("want %d<->%d paired, got %d->%d, %d->%d", a, b, a, f.match(a), b, f.match(b))
	}
}

func (f *fixture) wantUnpaired(ids ...int64) {
	f.t.Helper()
	for _, id := range ids {
		if m := f.match(id); m != 0 {
			f.t.Fatalf("transaction %d paired with %d, want unpaired", id, m)
		}
	}
}

func TestCreditCardPaymentPairs(t *testing.T) {
	f := newFixture(t)
	chk, cc := f.account("checking"), f.account("credit_card")
	out := f.txn(chk, "2026-11-01", -50000, "Credit Card Payment")
	in := f.txn(cc, "2026-11-03", 50000, "Credit Card Payment")
	f.reconcile()
	f.wantPair(out, in)

	// Idempotent: a second run changes nothing.
	f.reconcile()
	f.wantPair(out, in)
}

func TestCheckingToSavingsPairs(t *testing.T) {
	f := newFixture(t)
	chk, sav := f.account("checking"), f.account("savings")
	out := f.txn(chk, "2026-11-01", -20000, "Transfer Out")
	in := f.txn(sav, "2026-11-01", 20000, "Transfer In")
	f.reconcile()
	f.wantPair(out, in)
}

func TestZelleStaysUnpaired(t *testing.T) {
	f := newFixture(t)
	chk := f.account("checking")
	f.account("savings")
	z := f.txn(chk, "2026-11-01", -4000, "Transfer Out")
	f.reconcile()
	f.wantUnpaired(z)
}

func TestNoPairWhen(t *testing.T) {
	cases := []struct {
		name           string
		inDate         string
		inCents        int64
		sameAccount    bool
		inCategory     string
		outCategory    string
		inAccountType  string
		outAccountType string
	}{
		{name: "too far apart", inDate: "2026-11-07", inCents: 50000},
		{name: "amount differs", inDate: "2026-11-02", inCents: 49999},
		{name: "same account", inDate: "2026-11-02", inCents: 50000, sameAccount: true},
		{name: "inflow is income", inDate: "2026-11-02", inCents: 50000, inCategory: "Income"},
		{name: "loan payment into a checking account", inDate: "2026-11-02", inCents: 50000,
			outCategory: "Loan Payments", inCategory: "Transfer In", inAccountType: "savings"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			outType, inType := "checking", "credit_card"
			if c.outAccountType != "" {
				outType = c.outAccountType
			}
			if c.inAccountType != "" {
				inType = c.inAccountType
			}
			a := f.account(outType)
			b := f.account(inType)
			if c.sameAccount {
				b = a
			}
			outCat, inCat := "Transfer Out", "Transfer In"
			if c.outCategory != "" {
				outCat = c.outCategory
			}
			if c.inCategory != "" {
				inCat = c.inCategory
			}
			out := f.txn(a, "2026-11-01", -50000, outCat)
			in := f.txn(b, c.inDate, c.inCents, inCat)
			f.reconcile()
			f.wantUnpaired(out, in)
		})
	}
}

func TestWindowEdgeIsInclusive(t *testing.T) {
	f := newFixture(t)
	a, b := f.account("checking"), f.account("savings")
	out := f.txn(a, "2026-11-01", -100, "Transfer Out")
	in := f.txn(b, "2026-11-06", 100, "Transfer In")
	f.reconcile()
	f.wantPair(out, in)
}

func TestLoanPaymentPairsWithLoanAccount(t *testing.T) {
	f := newFixture(t)
	chk, loan := f.account("checking"), f.account("loan")
	out := f.txn(chk, "2026-11-01", -40000, "Loan Payments")
	in := f.txn(loan, "2026-11-02", 40000, "Loan Payments")
	f.reconcile()
	f.wantPair(out, in)
}

func TestClosestDateWinsAndEachSidePairsOnce(t *testing.T) {
	f := newFixture(t)
	chk, sav := f.account("checking"), f.account("savings")
	out1 := f.txn(chk, "2026-11-01", -1000, "Transfer Out")
	out2 := f.txn(chk, "2026-11-04", -1000, "Transfer Out")
	inFar := f.txn(sav, "2026-11-01", 1000, "Transfer In")
	inNear := f.txn(sav, "2026-11-04", 1000, "Transfer In")
	f.reconcile()
	f.wantPair(out1, inFar)
	f.wantPair(out2, inNear)
}

func TestPairBreaksWhenNoLongerValid(t *testing.T) {
	setup := func(t *testing.T) (*fixture, int64, int64) {
		f := newFixture(t)
		chk, sav := f.account("checking"), f.account("savings")
		out := f.txn(chk, "2026-11-01", -1000, "Transfer Out")
		in := f.txn(sav, "2026-11-01", 1000, "Transfer In")
		f.reconcile()
		f.wantPair(out, in)
		return f, out, in
	}
	t.Run("recategorized as spending", func(t *testing.T) {
		f, out, in := setup(t)
		f.exec(`UPDATE transactions SET category_id = ? WHERE id = ?`, f.category("Food & Drink"), out)
		f.reconcile()
		f.wantUnpaired(out, in)
	})
	t.Run("removed by the bank", func(t *testing.T) {
		f, out, in := setup(t)
		f.exec(`UPDATE transactions SET removed_at = ? WHERE id = ?`, ts, in)
		f.reconcile()
		f.wantUnpaired(out, in)
	})
	t.Run("amount corrected", func(t *testing.T) {
		f, out, in := setup(t)
		f.exec(`UPDATE transactions SET amount_cents = 999 WHERE id = ?`, in)
		f.reconcile()
		f.wantUnpaired(out, in)
	})
	t.Run("recategorized back re-pairs", func(t *testing.T) {
		f, out, in := setup(t)
		f.exec(`UPDATE transactions SET category_id = ? WHERE id = ?`, f.category("Food & Drink"), out)
		f.reconcile()
		f.exec(`UPDATE transactions SET category_id = NULL WHERE id = ?`, out)
		f.reconcile()
		f.wantPair(out, in)
	})
}

func TestPendingNotPaired(t *testing.T) {
	f := newFixture(t)
	chk, sav := f.account("checking"), f.account("savings")
	out := f.txn(chk, "2026-11-01", -1000, "Transfer Out")
	in := f.txn(sav, "2026-11-01", 1000, "Transfer In")
	f.exec(`UPDATE transactions SET pending = 1 WHERE id = ?`, in)
	f.reconcile()
	f.wantUnpaired(out, in)
}

func TestFlow(t *testing.T) {
	cases := []struct {
		name string
		in   FlowInput
		want string
	}{
		{"purchase", FlowInput{AmountCents: -1000, CategoryKind: KindExpense, AccountType: "credit_card"}, FlowSpending},
		{"refund on card offsets spending", FlowInput{AmountCents: 1000, CategoryKind: KindExpense, AccountType: "credit_card"}, FlowSpending},
		{"uncategorized", FlowInput{AmountCents: -1000, AccountType: "checking"}, FlowSpending},
		{"paycheck", FlowInput{AmountCents: 1000, CategoryKind: KindIncome, AccountType: "checking"}, FlowIncome},
		{"income into a card is not income", FlowInput{AmountCents: 1000, CategoryKind: KindIncome, AccountType: "credit_card"}, FlowTransferInternal},
		{"zelle sent is spending", FlowInput{AmountCents: -4000, CategoryKind: KindTransfer, AccountType: "checking"}, FlowSpending},
		{"transfer out of a card, other side not linked", FlowInput{AmountCents: -4000, CategoryKind: KindTransfer, AccountType: "credit_card"}, FlowTransferInternal},
		{"zelle received", FlowInput{AmountCents: 4000, CategoryKind: KindTransfer, AccountType: "savings"}, FlowTransferExternal},
		{"paired transfer out", FlowInput{AmountCents: -4000, CategoryKind: KindTransfer, AccountType: "checking", Matched: true, MatchAccountType: "savings"}, FlowTransferInternal},
		{"paired transfer in", FlowInput{AmountCents: 4000, CategoryKind: KindTransfer, AccountType: "savings", Matched: true, MatchAccountType: "checking"}, FlowTransferInternal},
		{"card payment, card not linked, is spending", FlowInput{AmountCents: -50000, CategoryKind: KindTransfer, CategoryPlaidDetailed: creditCardPaymentDetailed, AccountType: "checking"}, FlowSpending},
		{"card payment, card linked and paired", FlowInput{AmountCents: -50000, CategoryKind: KindTransfer, CategoryPlaidDetailed: creditCardPaymentDetailed, AccountType: "checking", Matched: true, MatchAccountType: "credit_card"}, FlowTransferInternal},
		{"card payment reversed into checking", FlowInput{AmountCents: 50000, CategoryKind: KindTransfer, CategoryPlaidDetailed: creditCardPaymentDetailed, AccountType: "checking"}, FlowTransferInternal},
		{"card payment received, bank not linked", FlowInput{AmountCents: 50000, CategoryKind: KindTransfer, AccountType: "credit_card"}, FlowTransferInternal},
		{"car payment, loan not linked", FlowInput{AmountCents: -40000, CategoryKind: KindExpense, AccountType: "checking"}, FlowSpending},
		{"car payment, paired", FlowInput{AmountCents: -40000, CategoryKind: KindExpense, AccountType: "checking", Matched: true, MatchAccountType: "loan"}, FlowSpending},
		// Loan payments are spending even when Plaid calls the paying side a transfer.
		{"car payment labelled transfer, paired with loan", FlowInput{AmountCents: -40000, CategoryKind: KindTransfer, AccountType: "checking", Matched: true, MatchAccountType: "loan"}, FlowSpending},
		{"loan side of car payment", FlowInput{AmountCents: 40000, CategoryKind: KindExpense, AccountType: "loan", Matched: true, MatchAccountType: "checking"}, FlowTransferInternal},
		{"loan credit, payer not linked", FlowInput{AmountCents: 40000, CategoryKind: KindExpense, AccountType: "loan"}, FlowTransferInternal},
		{"hidden", FlowInput{AmountCents: -1000, CategoryKind: KindExpense, Hidden: true}, FlowExcluded},
		{"removed", FlowInput{AmountCents: -1000, CategoryKind: KindTransfer, Removed: true}, FlowExcluded},
	}
	for _, c := range cases {
		if got := Flow(c.in); got != c.want {
			t.Errorf("%s: Flow = %q, want %q", c.name, got, c.want)
		}
	}
}
