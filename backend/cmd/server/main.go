// Command server runs the personal finance API.
//
//	go run ./cmd/server                 start the API server
//	go run ./cmd/server set-password    set or replace the login password (reads stdin)
package main

import (
	"bufio"
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"personalfinance/backend/internal/accounts"
	"personalfinance/backend/internal/bills"
	"personalfinance/backend/internal/auth"
	"personalfinance/backend/internal/banksync"
	"personalfinance/backend/internal/budgets"
	"personalfinance/backend/internal/config"
	"personalfinance/backend/internal/database"
	"personalfinance/backend/internal/goals"
	"personalfinance/backend/internal/insights"
	"personalfinance/backend/internal/httpapi"
	"personalfinance/backend/internal/plaid"
	"personalfinance/backend/internal/reports"
	"personalfinance/backend/internal/secretbox"
	"personalfinance/backend/internal/settings"
	"personalfinance/backend/internal/transactions"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger, os.Args[1:]); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, args []string) error {
	// .env in the working directory (backend/) or the repo root; real env vars win.
	if _, err := config.LoadDotEnv(".env", filepath.Join("..", ".env")); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := openDB(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer conn.Close()

	authSvc := auth.NewService(conn, cfg.SessionTTL)
	authSvc.SetIdleTimeout(cfg.SessionIdle)

	switch {
	case len(args) == 0:
		return serve(ctx, logger, cfg, conn, authSvc)
	case args[0] == "set-password" && len(args) == 1:
		return setPassword(ctx, authSvc, os.Stdin, os.Stderr)
	default:
		return fmt.Errorf("usage: server [set-password]")
	}
}

func openDB(ctx context.Context, path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	conn, err := database.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := database.Migrate(ctx, conn); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func serve(ctx context.Context, logger *slog.Logger, cfg config.Config, conn *sql.DB, authSvc *auth.Service) error {
	bankSync, err := newBankSync(ctx, cfg.Plaid, conn, logger)
	if err != nil {
		return err
	}

	txnSvc := transactions.NewService(conn)
	reportSvc := reports.NewService(conn, txnSvc)
	budgetSvc := budgets.NewService(conn, txnSvc, reportSvc)
	handler := httpapi.NewRouter(httpapi.Deps{
		Auth:         authSvc,
		Limiter:      auth.NewLoginLimiter(),
		Accounts:     accounts.NewService(conn),
		Transactions: txnSvc,
		Reports:      reportSvc,
		Budgets:      budgetSvc,
		Insights:     insights.NewService(txnSvc, budgetSvc),
		Goals:        goals.NewService(conn, txnSvc),
		Bills:        bills.NewService(conn, txnSvc),
		Settings:     settings.NewService(conn),
		BankSync:     bankSync,
		Logger:       logger,
	})

	// Background sync: due Items at startup, then every PF_PLAID_SYNC_INTERVAL.
	// The scheduler is stopped (and awaited) on every return path.
	schedCtx, stopScheduler := context.WithCancel(ctx)
	schedulerDone := make(chan struct{})
	if bankSync != nil {
		go func() {
			defer close(schedulerDone)
			bankSync.RunScheduler(schedCtx, cfg.Plaid.SyncInterval)
		}()
	} else {
		close(schedulerDone)
	}
	defer func() {
		stopScheduler()
		<-schedulerDone
	}()

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.ListenAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newBankSync returns nil (Plaid endpoints disabled) when Plaid is not configured.
func newBankSync(ctx context.Context, cfg config.PlaidConfig, conn *sql.DB, logger *slog.Logger) (*banksync.Service, error) {
	if !cfg.Enabled() {
		logger.Info("plaid not configured; bank sync disabled")
		return nil, nil
	}
	box, err := secretbox.New(cfg.TokenKey)
	if err != nil {
		return nil, fmt.Errorf("PF_TOKEN_ENCRYPTION_KEY: %w", err)
	}
	client, err := plaid.New(cfg.Env, cfg.ClientID, cfg.Secret)
	if err != nil {
		return nil, err
	}
	client.SetLinkCustomization(cfg.LinkCustomization)
	svc := banksync.NewService(conn, client, box, logger)
	if err := svc.CheckEnvironment(ctx); err != nil {
		return nil, err
	}
	logger.Info("plaid enabled", "env", cfg.Env, "link_customization", cmp.Or(cfg.LinkCustomization, "default"))
	return svc, nil
}

// utf8BOM is U+FEFF, written as a rune so no invisible character lives in source.
var utf8BOM = string(rune(0xFEFF))

// setPassword reads the new password as one line from in. Input is echoed if
// typed at a terminal; piping it in avoids that (see Commands in CLAUDE.md).
func setPassword(ctx context.Context, authSvc *auth.Service, in io.Reader, prompt io.Writer) error {
	fmt.Fprintf(prompt, "New password (min %d characters): ", auth.MinPasswordLength)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read password: %w", err)
	}
	// Windows PowerShell 5.1 prefixes piped text with a UTF-8 BOM; drop it so the
	// stored password matches what the user actually typed.
	password := strings.TrimPrefix(line, utf8BOM)
	password = strings.TrimRight(password, "\r\n")
	if err := authSvc.SetPassword(ctx, password); err != nil {
		return err
	}
	fmt.Fprintln(prompt, "Password set. All existing sessions were signed out.")
	return nil
}
