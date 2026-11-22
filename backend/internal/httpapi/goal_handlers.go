package httpapi

import (
	"errors"
	"net/http"

	"personalfinance/backend/internal/goals"
)

type goalJSON struct {
	ID                 int64   `json:"id"`
	Name               string  `json:"name"`
	TargetCents        int64   `json:"target_cents"`
	TargetMonth        *string `json:"target_month"`
	Priority           int64   `json:"priority"`
	CompletedAt        *string `json:"completed_at"`
	SavedCents         int64   `json:"saved_cents"`
	RemainingCents     int64   `json:"remaining_cents"`
	MonthlyNeededCents *int64  `json:"monthly_needed_cents"`
	ProjectedMonth     *string `json:"projected_month"`
	OnTrack            *bool   `json:"on_track"`
}

type savingsAccountJSON struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	BalanceCents     *int64  `json:"balance_cents"`
	BalanceUpdatedAt *string `json:"balance_updated_at"`
}

type savingsFlowJSON struct {
	Month            string `json:"month"`
	DepositsCents    int64  `json:"deposits_cents"`
	WithdrawalsCents int64  `json:"withdrawals_cents"`
	InterestCents    int64  `json:"interest_cents"`
	ContributedCents int64  `json:"contributed_cents"`
}

type goalsJSON struct {
	Month                    string               `json:"month"`
	BalanceCents             int64                `json:"balance_cents"`
	Accounts                 []savingsAccountJSON `json:"accounts"`
	Goals                    []goalJSON           `json:"goals"`
	Completed                []goalJSON           `json:"completed"`
	ThisMonth                savingsFlowJSON      `json:"this_month"`
	History                  []savingsFlowJSON    `json:"history"`
	AverageContributionCents int64                `json:"average_contribution_cents"`
	NeededThisMonthCents     int64                `json:"needed_this_month_cents"`
}

func toGoalJSON(g goals.Goal) goalJSON {
	return goalJSON{
		ID: g.ID, Name: g.Name, TargetCents: g.TargetCents, TargetMonth: g.TargetMonth, Priority: g.Priority,
		CompletedAt: g.CompletedAt, SavedCents: g.SavedCents, RemainingCents: g.RemainingCents,
		MonthlyNeededCents: g.MonthlyNeededCents, ProjectedMonth: g.ProjectedMonth, OnTrack: g.OnTrack,
	}
}

func toSavingsFlowJSON(f goals.MonthFlow) savingsFlowJSON {
	return savingsFlowJSON{
		Month: f.Month.String(), DepositsCents: f.DepositsCents, WithdrawalsCents: f.WithdrawalsCents,
		InterestCents: f.InterestCents, ContributedCents: f.ContributedCents,
	}
}

func toGoalsJSON(s goals.Summary) goalsJSON {
	out := goalsJSON{
		Month:                    s.Month.String(),
		BalanceCents:             s.BalanceCents,
		Accounts:                 make([]savingsAccountJSON, 0, len(s.Accounts)),
		Goals:                    make([]goalJSON, 0, len(s.Open)),
		Completed:                make([]goalJSON, 0, len(s.Completed)),
		ThisMonth:                toSavingsFlowJSON(s.ThisMonth),
		History:                  make([]savingsFlowJSON, 0, len(s.History)),
		AverageContributionCents: s.AverageContributionCents,
		NeededThisMonthCents:     s.NeededThisMonthCents,
	}
	for _, a := range s.Accounts {
		out.Accounts = append(out.Accounts, savingsAccountJSON{
			ID: a.ID, Name: a.Name, BalanceCents: a.BalanceCents, BalanceUpdatedAt: a.BalanceUpdatedAt,
		})
	}
	for _, g := range s.Open {
		out.Goals = append(out.Goals, toGoalJSON(g))
	}
	for _, g := range s.Completed {
		out.Completed = append(out.Completed, toGoalJSON(g))
	}
	for _, f := range s.History {
		out.History = append(out.History, toSavingsFlowJSON(f))
	}
	return out
}

// writeGoals answers with the whole summary, so a change shows its effect on
// every goal at once.
func (s *server) writeGoals(w http.ResponseWriter, r *http.Request, status int) {
	sum, err := s.Goals.Summary(r.Context())
	if err != nil {
		s.goalError(w, r, err)
		return
	}
	writeJSON(w, status, toGoalsJSON(sum))
}

func (s *server) listGoals(w http.ResponseWriter, r *http.Request) {
	s.writeGoals(w, r, http.StatusOK)
}

type goalInputJSON struct {
	Name        *string `json:"name"`
	TargetCents *int64  `json:"target_cents"`
	TargetMonth *string `json:"target_month"`
}

func decodeGoal(w http.ResponseWriter, r *http.Request) (goals.Input, bool) {
	var in goalInputJSON
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return goals.Input{}, false
	}
	if in.Name == nil || in.TargetCents == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "name and target_cents are required")
		return goals.Input{}, false
	}
	return goals.Input{Name: *in.Name, TargetCents: *in.TargetCents, TargetMonth: in.TargetMonth}, true
}

func (s *server) createGoal(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeGoal(w, r)
	if !ok {
		return
	}
	if _, err := s.Goals.Create(r.Context(), in); err != nil {
		s.goalError(w, r, err)
		return
	}
	s.writeGoals(w, r, http.StatusCreated)
}

func (s *server) updateGoal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "goalId", "goal not found")
	if !ok {
		return
	}
	in, ok := decodeGoal(w, r)
	if !ok {
		return
	}
	if err := s.Goals.Update(r.Context(), id, in); err != nil {
		s.goalError(w, r, err)
		return
	}
	s.writeGoals(w, r, http.StatusOK)
}

func (s *server) deleteGoal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "goalId", "goal not found")
	if !ok {
		return
	}
	if err := s.Goals.Delete(r.Context(), id); err != nil {
		s.goalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) reorderGoals(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GoalIDs *[]int64 `json:"goal_ids"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if in.GoalIDs == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "goal_ids is required")
		return
	}
	if err := s.Goals.Reorder(r.Context(), *in.GoalIDs); err != nil {
		s.goalError(w, r, err)
		return
	}
	s.writeGoals(w, r, http.StatusOK)
}

func (s *server) goalError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *goals.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, ve.Error())
	case errors.Is(err, goals.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "goal not found")
	default:
		s.internalError(w, r, err)
	}
}
