// Package httpapi exposes the services over HTTP. Handlers stay thin: parse,
// validate shape, call a service, encode. See docs/openapi.yaml.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/bills"
	"personalfinance/backend/internal/auth"
	"personalfinance/backend/internal/banksync"
	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/goals"
	"personalfinance/backend/internal/insights"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/settings"
	"personalfinance/backend/internal/transactions"
)

type Deps struct {
	Auth         *auth.Service
	Limiter      *auth.LoginLimiter
	Accounts     *accounts.Service
	Transactions *transactions.Service
	Reports      *reports.Service
	Budgets      *budgets.Service
	Goals        *goals.Service
	Bills        *bills.Service
	Insights     *insights.Service
	Settings     *settings.Service
	BankSync     *banksync.Service // nil when Plaid is not configured
	Logger       *slog.Logger
}

type server struct{ Deps }

func NewRouter(d Deps) http.Handler {
	s := &server{d}
	r := chi.NewRouter()
	r.Use(s.recoverer, s.requestLogger, securityHeaders)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, codeNotFound, "not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, codeMethodNotAllowed, "method not allowed")
	})

	r.Get("/healthz", s.health)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/login", s.login)

		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)
			r.Post("/auth/logout", s.logout)
			r.Post("/auth/logout-all", s.logoutAll)
			r.Get("/auth/session", s.session)

			r.Get("/accounts", s.listAccounts)
			r.Post("/accounts", s.createAccount)
			r.Get("/accounts/{accountId}", s.getAccount)
			r.Patch("/accounts/{accountId}", s.updateAccount)

			r.Get("/categories", s.listCategories)
			r.Post("/categories", s.createCategory)
			r.Patch("/categories/{categoryId}", s.updateCategory)
			r.Delete("/categories/{categoryId}", s.deleteCategory)
			r.Get("/rules", s.listRules)
			r.Patch("/rules/{ruleId}", s.updateRule)
			r.Delete("/rules/{ruleId}", s.deleteRule)
			r.Get("/tags", s.listTags)
			r.Post("/tags", s.createTag)
			r.Patch("/tags/{tagId}", s.updateTag)
			r.Delete("/tags/{tagId}", s.deleteTag)
			r.Post("/tags/{tagId}/cash-entries", s.createCashEntry)
			r.Get("/transactions/{transactionId}/cash-entries", s.listWithdrawalCash)
			r.Post("/transactions/{transactionId}/cash-entries", s.createCashLine)
			r.Patch("/cash-entries/{cashEntryId}", s.updateCashEntry)
			r.Delete("/cash-entries/{cashEntryId}", s.deleteCashEntry)

			r.Get("/reports/monthly", s.monthlyReport)
			r.Get("/reports/monthly/transactions", s.monthlyCategoryTransactions)
			r.Get("/reports/tags/{tagId}", s.tagReport)
			r.Get("/budgets", s.monthBudget)
			r.Get("/budgets/history", s.budgetHistory)
			r.Get("/budgets/builder", s.budgetBuilder)
			r.Put("/budgets/builder", s.saveBudgetBuilder)
			r.Put("/budgets/{categoryId}", s.setBudgetDefault)
			r.Delete("/budgets/{categoryId}", s.clearBudgetDefault)
			r.Put("/budgets/{categoryId}/months/{month}", s.setBudgetOverride)
			r.Delete("/budgets/{categoryId}/months/{month}", s.clearBudgetOverride)
			r.Get("/goals", s.listGoals)
			r.Post("/goals", s.createGoal)
			r.Put("/goals/order", s.reorderGoals)
			r.Put("/goals/{goalId}", s.updateGoal)
			r.Delete("/goals/{goalId}", s.deleteGoal)
			r.Get("/insights", s.getInsights)
			r.Get("/recurring", s.listRecurring)
			r.Get("/alerts", s.listAlerts)
			r.Put("/recurring/bills/{billId}/dismissal", s.dismissBill)
			r.Delete("/recurring/bills/{billId}/dismissal", s.restoreBill)
			r.Get("/settings", s.getSettings)
			r.Patch("/settings", s.updateSettings)
			r.Get("/transactions", s.listTransactions)
			r.Post("/transactions/bulk", s.bulkUpdateTransactions)
			r.Get("/transactions/{transactionId}", s.getTransaction)
			r.Patch("/transactions/{transactionId}", s.updateTransaction)
			r.Get("/transactions/{transactionId}/payback-targets", s.listPaybackTargets)

			r.Route("/plaid", func(r chi.Router) {
				r.Use(s.requirePlaid)
				r.Get("/items", s.listPlaidItems)
				r.Delete("/items/{itemId}", s.deletePlaidItem)
				r.Post("/items/{itemId}/sync", s.syncPlaidItem)
				r.Post("/items/{itemId}/link", s.startRelink)
				r.Post("/link", s.startLink)
				r.Post("/link/{sessionId}/complete", s.completeLink)
				r.Post("/sandbox/items", s.createSandboxItem)
			})
		})
	})
	return r
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// internalError logs the error server-side and returns a generic message.
// Service errors never include tokens, passwords, or financial values.
func (s *server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.Logger.ErrorContext(r.Context(), "internal error", "route", routePattern(r), "err", err)
	writeError(w, http.StatusInternalServerError, codeInternal, "internal server error")
}

// securityHeaders keeps API responses (financial data) out of caches and stops browsers
// guessing content types. Browser-page headers (CSP and friends) belong in nginx (step 5b).
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// requestLogger logs method, route pattern, status, and duration only.
// It never logs headers, query strings, or bodies.
func (s *server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		s.Logger.InfoContext(r.Context(), "request",
			"method", r.Method,
			"route", routePattern(r),
			"status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (s *server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				s.Logger.ErrorContext(r.Context(), "panic", "route", routePattern(r), "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, codeInternal, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		if p := rc.RoutePattern(); p != "" {
			return p
		}
	}
	return "unmatched"
}

type ctxKey int

const authKey ctxKey = iota

// authInfo is attached to the request context by requireSession.
type authInfo struct {
	token   string
	session auth.Session
}

func authFrom(r *http.Request) authInfo {
	info, _ := r.Context().Value(authKey).(authInfo)
	return info
}

func (s *server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, codeUnauthorized, "missing or malformed bearer token")
			return
		}
		sess, err := s.Auth.Authenticate(r.Context(), token)
		if err != nil {
			if errors.Is(err, auth.ErrInvalidSession) {
				writeError(w, http.StatusUnauthorized, codeUnauthorized, "invalid or expired session")
				return
			}
			s.internalError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), authKey, authInfo{token: token, session: sess})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

// clientAddr is the direct peer address. X-Forwarded-For is deliberately
// ignored. Behind nginx (Docker Compose) every request comes from nginx, so
// the login limiter counts all failed logins together, which is fine for one user.
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
