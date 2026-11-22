// Package settings stores app-wide preferences shared by the web and Android
// apps (one row; single user).
package settings

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/db"
)

// Report views: the monthly report's default chart.
const (
	ReportViewPie     = "pie"
	ReportViewTreemap = "treemap"
)

// ValidationError is safe to show to the client.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

type Settings struct {
	ReportView         string
	BudgetAlertPercent int64
	// DisplayName is the owner's name for the dashboard greeting; "" = not set.
	DisplayName string
	UpdatedAt   time.Time
}

// MaxDisplayNameLength is the longest display name, in characters.
const MaxDisplayNameLength = 40

// Update changes the given fields; nil fields are left unchanged.
type Update struct {
	ReportView         *string
	BudgetAlertPercent *int64
	DisplayName        *string
}

type Service struct {
	db  *sql.DB
	q   *db.Queries
	now func() time.Time
}

func NewService(conn *sql.DB) *Service {
	return &Service{db: conn, q: db.New(conn), now: time.Now}
}

func (s *Service) Get(ctx context.Context) (Settings, error) {
	return get(ctx, s.q)
}

func (s *Service) Update(ctx context.Context, in Update) (Settings, error) {
	if in.ReportView != nil {
		v := *in.ReportView
		if v != ReportViewPie && v != ReportViewTreemap {
			return Settings{}, &ValidationError{"report_view", "must be pie or treemap"}
		}
		if err := s.q.SetReportView(ctx, db.SetReportViewParams{
			ReportView: v, Now: database.FormatTimestamp(s.now()),
		}); err != nil {
			return Settings{}, fmt.Errorf("set report view: %w", err)
		}
	}
	if in.BudgetAlertPercent != nil {
		p := *in.BudgetAlertPercent
		if p < 1 || p > 99 {
			return Settings{}, &ValidationError{"budget_alert_percent", "must be between 1 and 99"}
		}
		if err := s.q.SetBudgetAlertPercent(ctx, db.SetBudgetAlertPercentParams{
			BudgetAlertPercent: p, Now: database.FormatTimestamp(s.now()),
		}); err != nil {
			return Settings{}, fmt.Errorf("set budget alert percent: %w", err)
		}
	}
	if in.DisplayName != nil {
		// Trimmed; blank clears it.
		name := strings.TrimSpace(*in.DisplayName)
		if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxDisplayNameLength {
			return Settings{}, &ValidationError{"display_name", fmt.Sprintf("must be at most %d characters", MaxDisplayNameLength)}
		}
		if err := s.q.SetDisplayName(ctx, db.SetDisplayNameParams{
			DisplayName: name, Now: database.FormatTimestamp(s.now()),
		}); err != nil {
			return Settings{}, fmt.Errorf("set display name: %w", err)
		}
	}
	return get(ctx, s.q)
}

func get(ctx context.Context, q *db.Queries) (Settings, error) {
	r, err := q.GetSettings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("get settings: %w", err)
	}
	updated, err := database.ParseTimestamp(r.UpdatedAt)
	if err != nil {
		return Settings{}, fmt.Errorf("parse settings timestamp: %w", err)
	}
	return Settings{ReportView: r.ReportView, BudgetAlertPercent: r.BudgetAlertPercent, DisplayName: r.DisplayName, UpdatedAt: updated}, nil
}
