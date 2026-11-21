// Package plaid is a minimal Plaid API client covering only the endpoints this
// project uses. Amounts and balances are decoded as json.Number (exact text)
// and converted to cents with money.ParseCents, never via float64.
//
// Reference: https://plaid.com/docs/api/
package plaid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Environment names and base URLs.
const (
	EnvSandbox    = "sandbox"
	EnvProduction = "production"
)

var baseURLs = map[string]string{
	EnvSandbox:    "https://sandbox.plaid.com",
	EnvProduction: "https://production.plaid.com",
}

// apiVersion pins the response format regardless of the Dashboard default.
const apiVersion = "2020-09-14"

const maxResponseBytes = 16 << 20

type Client struct {
	baseURL  string
	env      string
	clientID string
	secret   string
	http     *http.Client
	// linkCustomization names the Dashboard Link customization; "" uses "default".
	linkCustomization string
}

// New returns a client for env ("sandbox" or "production").
func New(env, clientID, secret string) (*Client, error) {
	base, ok := baseURLs[env]
	if !ok {
		return nil, fmt.Errorf("unknown Plaid environment %q", env)
	}
	if clientID == "" || secret == "" {
		return nil, errors.New("Plaid client ID and secret are required")
	}
	return &Client{
		baseURL:  base,
		env:      env,
		clientID: clientID,
		secret:   secret,
		http:     &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// NewWithBaseURL points the client at a fake server (tests only).
func NewWithBaseURL(baseURL, env string) *Client {
	return &Client{baseURL: baseURL, env: env, clientID: "test-client", secret: "test-secret", http: http.DefaultClient}
}

func (c *Client) Env() string { return c.env }

// SetLinkCustomization makes Link sessions use the named Link customization
// from the Plaid Dashboard instead of the one named "default".
func (c *Client) SetLinkCustomization(name string) { c.linkCustomization = name }

// Error is Plaid's error object. Error() includes only the type and code, so
// it is safe to log. Never put request bodies (which hold tokens) in errors.
type Error struct {
	HTTPStatus     int     `json:"-"`
	ErrorType      string  `json:"error_type"`
	ErrorCode      string  `json:"error_code"`
	ErrorMessage   string  `json:"error_message"`
	DisplayMessage *string `json:"display_message"`
	RequestID      string  `json:"request_id"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("plaid %s/%s (request %s)", e.ErrorType, e.ErrorCode, e.RequestID)
}

// ConfigDetail returns Plaid's error_message for errors about the request
// itself (INVALID_REQUEST, INVALID_INPUT: a bad field, a Dashboard setting such
// as a Link customization), and "" otherwise. Those messages describe our
// request, not the user's accounts, so they are safe to log; other types'
// messages may mention the bank or accounts and stay out of logs.
func (e *Error) ConfigDetail() string {
	switch e.ErrorType {
	case "INVALID_REQUEST", "INVALID_INPUT":
		return e.ErrorMessage
	}
	return ""
}

// Error codes this project reacts to.
const (
	CodeItemLoginRequired            = "ITEM_LOGIN_REQUIRED"
	CodeSyncMutationDuringPagination = "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION"
	CodeProductNotReady              = "PRODUCT_NOT_READY"
)

// ErrorCode returns the Plaid error code in err, or "".
func ErrorCode(err error) string {
	var pe *Error
	if errors.As(err, &pe) {
		return pe.ErrorCode
	}
	return ""
}

func (c *Client) post(ctx context.Context, path string, reqBody, respBody any) error {
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("plaid %s: encode request: %w", path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("plaid %s: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("PLAID-CLIENT-ID", c.clientID)
	req.Header.Set("PLAID-SECRET", c.secret)
	req.Header.Set("Plaid-Version", apiVersion)

	resp, err := c.http.Do(req)
	if err != nil {
		// net/http errors include the URL but not headers or body.
		return fmt.Errorf("plaid %s: request failed: %w", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("plaid %s: read response: %w", path, err)
	}

	if resp.StatusCode != http.StatusOK {
		pe := &Error{HTTPStatus: resp.StatusCode}
		if json.Unmarshal(raw, pe) != nil || pe.ErrorCode == "" {
			return fmt.Errorf("plaid %s: unexpected HTTP %d", path, resp.StatusCode)
		}
		return pe
	}
	if err := json.Unmarshal(raw, respBody); err != nil {
		return fmt.Errorf("plaid %s: decode response: %w", path, err)
	}
	return nil
}

// ---- Sandbox ---------------------------------------------------------------

// SandboxPublicTokenCreate creates a Sandbox Item without Link.
// daysRequested sets Transactions history length (max 730) and cannot be
// changed after the Item is created.
func (c *Client) SandboxPublicTokenCreate(ctx context.Context, institutionID string, daysRequested int) (string, error) {
	if c.env != EnvSandbox {
		return "", errors.New("sandbox endpoint called outside the sandbox environment")
	}
	req := map[string]any{
		"institution_id":   institutionID,
		"initial_products": []string{"transactions"},
		"options": map[string]any{
			"transactions": map[string]any{"days_requested": daysRequested},
		},
	}
	var resp struct {
		PublicToken string `json:"public_token"`
	}
	if err := c.post(ctx, "/sandbox/public_token/create", req, &resp); err != nil {
		return "", err
	}
	return resp.PublicToken, nil
}

// ---- Link ------------------------------------------------------------------

// ClientName is shown to the user inside Plaid Link (max 30 characters).
const ClientName = "Personal Finance"

// clientUserID identifies the (single) end user to Plaid. Must not be PII.
const clientUserID = "owner"

// LinkTokenRequest configures a Hosted Link session.
type LinkTokenRequest struct {
	// AccessToken switches to update mode (re-login for an existing Item).
	AccessToken string
	// DaysRequested is the Transactions history for a new Item (max 730).
	DaysRequested int
	// URLLifetime is how long hosted_link_url stays valid.
	URLLifetime time.Duration
}

type LinkToken struct {
	LinkToken     string
	HostedLinkURL string
	Expiration    *time.Time
}

// LinkTokenCreate starts a Hosted Link session: the user opens HostedLinkURL
// in a browser, and Plaid runs the whole flow, including OAuth redirects.
func (c *Client) LinkTokenCreate(ctx context.Context, r LinkTokenRequest) (LinkToken, error) {
	hosted := map[string]any{}
	if r.URLLifetime > 0 {
		hosted["url_lifetime_seconds"] = int(r.URLLifetime / time.Second)
	}
	req := map[string]any{
		"client_name":   ClientName,
		"language":      "en",
		"country_codes": []string{"US"},
		"user":          map[string]any{"client_user_id": clientUserID},
		"hosted_link":   hosted,
	}
	if c.linkCustomization != "" {
		req["link_customization_name"] = c.linkCustomization
	}
	if r.AccessToken != "" {
		req["access_token"] = r.AccessToken // update mode: products must be omitted
	} else {
		req["products"] = []string{"transactions"}
		req["transactions"] = map[string]any{"days_requested": r.DaysRequested}
	}
	var resp struct {
		LinkToken     string     `json:"link_token"`
		HostedLinkURL string     `json:"hosted_link_url"`
		Expiration    *time.Time `json:"expiration"`
	}
	if err := c.post(ctx, "/link/token/create", req, &resp); err != nil {
		return LinkToken{}, err
	}
	if resp.LinkToken == "" || resp.HostedLinkURL == "" {
		return LinkToken{}, errors.New("plaid /link/token/create: missing link token or hosted link URL")
	}
	return LinkToken{LinkToken: resp.LinkToken, HostedLinkURL: resp.HostedLinkURL, Expiration: resp.Expiration}, nil
}

// LinkError is the error a user hit before exiting Link.
type LinkError struct {
	ErrorType string `json:"error_type"`
	ErrorCode string `json:"error_code"`
}

type LinkInstitution struct {
	Name          string `json:"name"`
	InstitutionID string `json:"institution_id"`
}

type ItemAddResult struct {
	PublicToken string           `json:"public_token"`
	Institution *LinkInstitution `json:"institution"`
}

type LinkSession struct {
	LinkSessionID string     `json:"link_session_id"`
	StartedAt     *time.Time `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	Exit          *struct {
		Error    *LinkError `json:"error"`
		Metadata *struct {
			Status string `json:"status"`
		} `json:"metadata"`
	} `json:"exit"`
	Results *struct {
		ItemAddResults []ItemAddResult `json:"item_add_results"`
	} `json:"results"`
	// OnSuccess is deprecated by Plaid in favor of Results; read as a fallback.
	OnSuccess *struct {
		PublicToken string `json:"public_token"`
		Metadata    *struct {
			Institution *LinkInstitution `json:"institution"`
		} `json:"metadata"`
	} `json:"on_success"`
}

// ItemAdds returns the Items added in this session.
func (s LinkSession) ItemAdds() []ItemAddResult {
	if s.Results != nil && len(s.Results.ItemAddResults) > 0 {
		return s.Results.ItemAddResults
	}
	if s.OnSuccess != nil && s.OnSuccess.PublicToken != "" {
		r := ItemAddResult{PublicToken: s.OnSuccess.PublicToken}
		if s.OnSuccess.Metadata != nil {
			r.Institution = s.OnSuccess.Metadata.Institution
		}
		return []ItemAddResult{r}
	}
	return nil
}

// ExitCode describes why the user left Link without finishing: the Plaid
// error code if there was one, else the exit status, else "USER_EXITED".
func (s LinkSession) ExitCode() string {
	if s.Exit == nil {
		return ""
	}
	if s.Exit.Error != nil && s.Exit.Error.ErrorCode != "" {
		return s.Exit.Error.ErrorCode
	}
	return "USER_EXITED"
}

// LinkTokenGet returns the sessions started with a link token. Plaid keeps
// session results for six hours after a session ends.
func (c *Client) LinkTokenGet(ctx context.Context, linkToken string) ([]LinkSession, error) {
	var resp struct {
		LinkSessions []LinkSession `json:"link_sessions"`
	}
	if err := c.post(ctx, "/link/token/get", map[string]any{"link_token": linkToken}, &resp); err != nil {
		return nil, err
	}
	return resp.LinkSessions, nil
}

// ---- Items -----------------------------------------------------------------

// ExchangePublicToken trades a short-lived public token for an access token.
func (c *Client) ExchangePublicToken(ctx context.Context, publicToken string) (accessToken, itemID string, err error) {
	var resp struct {
		AccessToken string `json:"access_token"`
		ItemID      string `json:"item_id"`
	}
	if err := c.post(ctx, "/item/public_token/exchange", map[string]any{"public_token": publicToken}, &resp); err != nil {
		return "", "", err
	}
	if resp.AccessToken == "" || resp.ItemID == "" {
		return "", "", errors.New("plaid /item/public_token/exchange: empty token or item id")
	}
	return resp.AccessToken, resp.ItemID, nil
}

// RemoveItem revokes the access token. Required to stop Transactions billing.
func (c *Client) RemoveItem(ctx context.Context, accessToken string) error {
	var resp struct{}
	return c.post(ctx, "/item/remove", map[string]any{"access_token": accessToken}, &resp)
}

// ---- Accounts --------------------------------------------------------------

type Balances struct {
	Available       *json.Number `json:"available"`
	Current         *json.Number `json:"current"`
	Limit           *json.Number `json:"limit"`
	ISOCurrencyCode *string      `json:"iso_currency_code"`
}

type Account struct {
	AccountID    string   `json:"account_id"`
	Balances     Balances `json:"balances"`
	Mask         *string  `json:"mask"`
	Name         string   `json:"name"`
	OfficialName *string  `json:"official_name"`
	Type         string   `json:"type"`
	Subtype      *string  `json:"subtype"`
}

type Item struct {
	ItemID        string  `json:"item_id"`
	InstitutionID *string `json:"institution_id"`
}

// GetAccounts returns cached account data and balances (free endpoint).
func (c *Client) GetAccounts(ctx context.Context, accessToken string) ([]Account, Item, error) {
	var resp struct {
		Accounts []Account `json:"accounts"`
		Item     Item      `json:"item"`
	}
	if err := c.post(ctx, "/accounts/get", map[string]any{"access_token": accessToken}, &resp); err != nil {
		return nil, Item{}, err
	}
	return resp.Accounts, resp.Item, nil
}

// ---- Transactions ----------------------------------------------------------

// Transaction is one Plaid transaction. Amount is positive for money leaving
// the account (Plaid's convention); callers negate it.
type Transaction struct {
	TransactionID           string                   `json:"transaction_id"`
	AccountID               string                   `json:"account_id"`
	Amount                  json.Number              `json:"amount"`
	ISOCurrencyCode         *string                  `json:"iso_currency_code"`
	Date                    string                   `json:"date"`
	AuthorizedDate          *string                  `json:"authorized_date"`
	Name                    string                   `json:"name"`
	MerchantName            *string                  `json:"merchant_name"`
	LogoURL                 *string                  `json:"logo_url"`
	Pending                 bool                     `json:"pending"`
	PendingTransactionID    *string                  `json:"pending_transaction_id"`
	PersonalFinanceCategory *PersonalFinanceCategory `json:"personal_finance_category"`
}

type PersonalFinanceCategory struct {
	Primary  string `json:"primary"`
	Detailed string `json:"detailed"`
}

type RemovedTransaction struct {
	TransactionID string `json:"transaction_id"`
	AccountID     string `json:"account_id"`
}

// SyncPage is one /transactions/sync response.
type SyncPage struct {
	Added      []Transaction        `json:"added"`
	Modified   []Transaction        `json:"modified"`
	Removed    []RemovedTransaction `json:"removed"`
	Accounts   []Account            `json:"accounts"`
	NextCursor string               `json:"next_cursor"`
	HasMore    bool                 `json:"has_more"`
}

// SyncPageSize is Plaid's maximum page size for /transactions/sync.
const SyncPageSize = 500

// TransactionsSync fetches one page of changes after cursor ("" = from the
// beginning). Categories use the PFC v2 taxonomy.
func (c *Client) TransactionsSync(ctx context.Context, accessToken, cursor string) (SyncPage, error) {
	req := map[string]any{
		"access_token": accessToken,
		"count":        SyncPageSize,
		"options":      map[string]any{"personal_finance_category_version": "v2"},
	}
	if cursor != "" {
		req["cursor"] = cursor
	}
	var page SyncPage
	if err := c.post(ctx, "/transactions/sync", req, &page); err != nil {
		return SyncPage{}, err
	}
	return page, nil
}

// ---- Institutions ----------------------------------------------------------

// InstitutionName looks up an institution's display name.
func (c *Client) InstitutionName(ctx context.Context, institutionID string) (string, error) {
	var resp struct {
		Institution struct {
			Name string `json:"name"`
		} `json:"institution"`
	}
	req := map[string]any{"institution_id": institutionID, "country_codes": []string{"US"}}
	if err := c.post(ctx, "/institutions/get_by_id", req, &resp); err != nil {
		return "", err
	}
	return resp.Institution.Name, nil
}
