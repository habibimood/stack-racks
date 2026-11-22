// Package goals tracks savings goals funded by the linked savings account(s).
//
// Progress is never entered by hand: the savings balance fills completed goals
// first (their money stays set aside), then open goals in priority order. An
// open goal is completed (archived) automatically once it is fully funded.
// Money in and out of the savings accounts gives each month's contributions;
// interest raises the balance but is not a contribution, and a withdrawal is
// reported so the client can flag it.
package goals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/transactions"
)

// MaxTargetCents caps a goal at $10 million, so sums can never overflow.
const MaxTargetCents = 1_000_000_000

// MaxNameLength is the longest goal name, in characters.
const MaxNameLength = 100

// HistoryMonths is how many months of contributions the summary returns,
// this month included.
const HistoryMonths = 12

// PaceMonths is how many full months the average contribution covers.
const PaceMonths = 3

var ErrNotFound = errors.New("goal not found")

// ValidationError is safe to show to the client.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

// Goal is a savings goal and how far the balance gets it.
type Goal struct {
	ID          int64
	Name        string
	TargetCents int64
	TargetMonth *string // YYYY-MM
	Priority    int64
	CompletedAt *string // RFC 3339; nil while open
	// SavedCents is the part of the savings balance that goes to this goal.
	SavedCents     int64
	RemainingCents int64 // target - saved, never negative
	// MonthlyNeededCents is what an open goal with a target month needs each
	// month from the start of this month to get there.
	MonthlyNeededCents *int64
	// ProjectedMonth is when an open goal is reached at the average
	// contribution (nil when nothing was saved on average).
	ProjectedMonth *string
	// OnTrack says whether an open goal with a target month gets there in
	// time at the average contribution.
	OnTrack *bool
}

// Account is a savings account whose balance funds the goals.
type Account struct {
	ID               int64
	Name             string
	BalanceCents     *int64 // nil until the bank reports one
	BalanceUpdatedAt *string
}

// MonthFlow is the money in and out of the savings accounts in a month.
type MonthFlow struct {
	Month            reports.Month
	DepositsCents    int64 // money in, except interest
	WithdrawalsCents int64 // money out, positive
	InterestCents    int64
	// ContributedCents is deposits - withdrawals; negative when more came out.
	ContributedCents int64
}

type Summary struct {
	Month        reports.Month // this month
	BalanceCents int64
	Accounts     []Account
	Open         []Goal // by priority
	Completed    []Goal // oldest completion first
	ThisMonth    MonthFlow
	History      []MonthFlow // HistoryMonths months ending with this one, oldest first
	// AverageContributionCents is the mean contribution over the PaceMonths
	// full months before this one.
	AverageContributionCents int64
	// NeededThisMonthCents adds up the open goals' monthly needs.
	NeededThisMonthCents int64
}

// Input creates or changes a goal.
type Input struct {
	Name        string
	TargetCents int64
	TargetMonth *string
}

type Service struct {
	db   *sql.DB
	q    *db.Queries
	txns *transactions.Service
	now  func() time.Time
}

func NewService(conn *sql.DB, txns *transactions.Service) *Service {
	return &Service{db: conn, q: db.New(conn), txns: txns, now: time.Now}
}

// SetNow replaces the clock (tests).
func (s *Service) SetNow(now func() time.Time) { s.now = now }

func (s *Service) thisMonth() reports.Month {
	m, _ := reports.ParseMonth(s.now().Format("2006-01"))
	return m
}

// Summary returns every goal with its progress and the savings contributions.
// Open goals that the balance now covers are completed first.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	month := s.thisMonth()
	accts, err := s.q.ListSavingsAccounts(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("list savings accounts: %w", err)
	}
	ids := map[int64]bool{}
	for _, a := range accts {
		ids[a.ID] = true
	}
	var mine []transactions.Transaction
	if len(ids) > 0 {
		all, err := s.txns.Range(ctx, month.Add(-(HistoryMonths - 1)).FirstDay(), month.LastDay())
		if err != nil {
			return Summary{}, err
		}
		for _, t := range all {
			if ids[t.AccountID] {
				mine = append(mine, t)
			}
		}
	}

	for {
		rows, err := s.q.ListSavingsGoals(ctx)
		if err != nil {
			return Summary{}, fmt.Errorf("list savings goals: %w", err)
		}
		sum := build(month, rows, accts, mine)
		done := false
		for _, g := range sum.Open {
			if g.RemainingCents == 0 {
				now := database.FormatTimestamp(s.now())
				if err := s.q.CompleteSavingsGoal(ctx, db.CompleteSavingsGoalParams{Now: now, ID: g.ID}); err != nil {
					return Summary{}, fmt.Errorf("complete savings goal: %w", err)
				}
				done = true
			}
		}
		if !done {
			return sum, nil
		}
	}
}

func build(month reports.Month, rows []db.SavingsGoal, accts []db.ListSavingsAccountsRow, txns []transactions.Transaction) Summary {
	sum := Summary{Month: month, Accounts: make([]Account, 0, len(accts))}
	for _, a := range accts {
		acct := Account{ID: a.ID, Name: a.Name}
		if a.CurrentBalanceCents.Valid {
			b := a.CurrentBalanceCents.Int64
			acct.BalanceCents = &b
			sum.BalanceCents += b
		}
		if a.BalanceUpdatedAt.Valid {
			u := a.BalanceUpdatedAt.String
			acct.BalanceUpdatedAt = &u
		}
		sum.Accounts = append(sum.Accounts, acct)
	}

	sum.History = flows(month, txns)
	sum.ThisMonth = sum.History[len(sum.History)-1]
	var paced int64
	for _, f := range sum.History[len(sum.History)-1-PaceMonths : len(sum.History)-1] {
		paced += f.ContributedCents
	}
	sum.AverageContributionCents = paced / PaceMonths

	// Monthly needs come from the balance at the start of the month, so they
	// hold still while the month's deposits come in.
	t := sum.ThisMonth
	start := sum.BalanceCents - (t.ContributedCents + t.InterestCents)
	savedNow := allocate(sum.BalanceCents, rows)
	savedStart := allocate(start, rows)

	var ahead int64 // open goals' remaining amounts so far, in priority order
	for i, r := range rows {
		g := Goal{
			ID: r.ID, Name: r.Name, TargetCents: r.TargetCents, Priority: r.Priority,
			SavedCents: savedNow[i], RemainingCents: r.TargetCents - savedNow[i],
		}
		if r.TargetMonth.Valid {
			tm := r.TargetMonth.String
			g.TargetMonth = &tm
		}
		if r.CompletedAt.Valid {
			c := r.CompletedAt.String
			g.CompletedAt = &c
			sum.Completed = append(sum.Completed, g)
			continue
		}
		if g.TargetMonth != nil {
			left := monthsUntil(month, *g.TargetMonth) + 1
			if left < 1 {
				left = 1
			}
			need := ceilDiv(r.TargetCents-savedStart[i], int64(left))
			g.MonthlyNeededCents = &need
			sum.NeededThisMonthCents += need
		}
		ahead += g.RemainingCents
		if sum.AverageContributionCents > 0 {
			p := month.Add(int(ceilDiv(ahead, sum.AverageContributionCents))).String()
			g.ProjectedMonth = &p
		}
		if g.TargetMonth != nil {
			ok := g.ProjectedMonth != nil && *g.ProjectedMonth <= *g.TargetMonth
			g.OnTrack = &ok
		}
		sum.Open = append(sum.Open, g)
	}
	return sum
}

// allocate splits the balance over the goals in order: each takes up to its
// target from what is left.
func allocate(balance int64, rows []db.SavingsGoal) []int64 {
	out := make([]int64, len(rows))
	left := max(balance, 0)
	for i, r := range rows {
		out[i] = min(r.TargetCents, left)
		left -= out[i]
	}
	return out
}

// flows adds up the savings transactions by month for the HistoryMonths
// months ending with month. Removed transactions don't count; hidden ones do
// (the money still moved).
func flows(month reports.Month, txns []transactions.Transaction) []MonthFlow {
	first := month.Add(-(HistoryMonths - 1))
	out := make([]MonthFlow, HistoryMonths)
	for i := range out {
		out[i].Month = first.Add(i)
	}
	for _, t := range txns {
		if t.RemovedAt != nil || t.AmountCents == 0 {
			continue
		}
		i := monthsUntil(first, t.Date[:min(len(t.Date), 7)])
		if i < 0 || i >= HistoryMonths {
			continue
		}
		f := &out[i]
		switch {
		case t.AmountCents < 0:
			f.WithdrawalsCents -= t.AmountCents
		case isInterest(t):
			f.InterestCents += t.AmountCents
		default:
			f.DepositsCents += t.AmountCents
		}
	}
	for i := range out {
		out[i].ContributedCents = out[i].DepositsCents - out[i].WithdrawalsCents
	}
	return out
}

func isInterest(t transactions.Transaction) bool {
	return t.PlaidCategoryDetailed != nil && strings.HasPrefix(*t.PlaidCategoryDetailed, "INCOME_INTEREST")
}

// monthsUntil counts the months from a to b (YYYY-MM); negative when b is
// earlier, and a large negative number when b is not a month.
func monthsUntil(a reports.Month, b string) int {
	m, err := reports.ParseMonth(b)
	if err != nil {
		return -1 << 30
	}
	as, bs := a.String(), m.String()
	ay, am := atoi(as[:4]), atoi(as[5:])
	by, bm := atoi(bs[:4]), atoi(bs[5:])
	return (by-ay)*12 + (bm - am)
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func ceilDiv(a, n int64) int64 {
	if a <= 0 {
		return 0
	}
	return (a + n - 1) / n
}

// Create adds an open goal after the others.
func (s *Service) Create(ctx context.Context, in Input) (int64, error) {
	in, err := s.validate(in, nil)
	if err != nil {
		return 0, err
	}
	now := database.FormatTimestamp(s.now())
	id, err := s.q.InsertSavingsGoal(ctx, db.InsertSavingsGoalParams{
		Name: in.Name, TargetCents: in.TargetCents, TargetMonth: nullString(in.TargetMonth), Now: now,
	})
	if err != nil {
		return 0, fmt.Errorf("insert savings goal: %w", err)
	}
	return id, nil
}

// Update changes an open goal. Completed goals can only be deleted.
func (s *Service) Update(ctx context.Context, id int64, in Input) error {
	cur, err := s.q.GetSavingsGoal(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get savings goal: %w", err)
	}
	if cur.CompletedAt.Valid {
		return &ValidationError{"goal", "a completed goal can't be changed; delete it to free its money"}
	}
	var keep *string
	if cur.TargetMonth.Valid {
		keep = &cur.TargetMonth.String
	}
	if in, err = s.validate(in, keep); err != nil {
		return err
	}
	err = s.q.UpdateSavingsGoal(ctx, db.UpdateSavingsGoalParams{
		Name: in.Name, TargetCents: in.TargetCents, TargetMonth: nullString(in.TargetMonth),
		Now: database.FormatTimestamp(s.now()), ID: id,
	})
	if err != nil {
		return fmt.Errorf("update savings goal: %w", err)
	}
	return nil
}

// Delete removes a goal, open or completed; its money goes back to the others.
func (s *Service) Delete(ctx context.Context, id int64) error {
	n, err := s.q.DeleteSavingsGoal(ctx, id)
	if err != nil {
		return fmt.Errorf("delete savings goal: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Reorder sets the priority of the open goals: ids lists every open goal
// once, first to fill first.
func (s *Service) Reorder(ctx context.Context, ids []int64) error {
	rows, err := s.q.ListSavingsGoals(ctx)
	if err != nil {
		return fmt.Errorf("list savings goals: %w", err)
	}
	open := map[int64]bool{}
	for _, r := range rows {
		if !r.CompletedAt.Valid {
			open[r.ID] = true
		}
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if !open[id] || seen[id] {
			return &ValidationError{"goal_ids", "must list every open goal exactly once"}
		}
		seen[id] = true
	}
	if len(seen) != len(open) {
		return &ValidationError{"goal_ids", "must list every open goal exactly once"}
	}
	now := database.FormatTimestamp(s.now())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	q := s.q.WithTx(tx)
	for i, id := range ids {
		if err := q.SetSavingsGoalPriority(ctx, db.SetSavingsGoalPriorityParams{Priority: int64(i + 1), Now: now, ID: id}); err != nil {
			return fmt.Errorf("set savings goal priority: %w", err)
		}
	}
	return tx.Commit()
}

// validate trims and checks a goal. keep is the goal's current target month,
// which may stay even once it is in the past.
func (s *Service) validate(in Input, keep *string) (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, &ValidationError{"name", "is required"}
	}
	if len([]rune(in.Name)) > MaxNameLength {
		return in, &ValidationError{"name", fmt.Sprintf("must be at most %d characters", MaxNameLength)}
	}
	if in.TargetCents <= 0 || in.TargetCents > MaxTargetCents {
		return in, &ValidationError{"target_cents", fmt.Sprintf("must be between 1 and %d", int64(MaxTargetCents))}
	}
	if in.TargetMonth != nil {
		m, err := reports.ParseMonth(*in.TargetMonth)
		if err != nil {
			return in, &ValidationError{"target_month", "must be a month in YYYY-MM format"}
		}
		unchanged := keep != nil && *keep == m.String()
		if !unchanged && m.String() < s.thisMonth().String() {
			return in, &ValidationError{"target_month", "must be this month or later"}
		}
	}
	return in, nil
}

func nullString(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}
