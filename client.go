// Package qpayquick is a Go SDK for the QPay Quick Pay (QuickQR) vendor API.
//
// A vendor registers sub-merchants (persons or companies) and issues QR
// invoices on their behalf. Every call is authenticated with a bearer token
// that the client obtains, caches, refreshes and renews on its own.
package qpayquick

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// SandboxURL is the QPay Quick Pay sandbox host.
	SandboxURL = "https://sandbox-quickqr.qpay.mn"
	// ProductionURL is the QPay Quick Pay production host.
	ProductionURL = "https://quickqr.qpay.mn"

	apiPrefix      = "/v2"
	defaultTimeout = 30 * time.Second
	// expirySkew renews a token this long before it actually expires.
	expirySkew = time.Minute
)

// Config holds the credentials QPay issued to the vendor.
type Config struct {
	// BaseURL is SandboxURL or ProductionURL (with or without the /v2 suffix).
	BaseURL string
	// Username and Password are the vendor credentials (sent as HTTP Basic auth
	// to /auth/token only).
	Username string
	Password string
	// TerminalID is the card terminal code bound to the token. It is required:
	// the API answers TERMINAL_ID_NOTFOUND when it is missing.
	TerminalID string
	// CallbackURL is used for CreateInvoice when the request leaves
	// CallbackURL empty. Optional.
	CallbackURL string
}

// Option customises a Client.
type Option func(*Client)

// WithHTTPClient replaces the default *http.Client (30s timeout).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.http = hc
		}
	}
}

// WithClock overrides time.Now; intended for tests.
func WithClock(now func() time.Time) Option {
	return func(c *Client) {
		if now != nil {
			c.now = now
		}
	}
}

// Client is safe for concurrent use. Create one per set of credentials and
// reuse it: the token is cached inside.
type Client struct {
	cfg     Config
	baseURL string
	http    *http.Client
	now     func() time.Time

	mu    sync.Mutex // guards tok
	tok   *tokenState
	fetch sync.Mutex // serialises token fetches so concurrent callers share one
}

type tokenState struct {
	access        string
	accessExpiry  time.Time
	refresh       string
	refreshExpiry time.Time
	raw           TokenResponse
}

// New validates cfg and returns a Client. No network call is made; the first
// API call (or Authenticate) fetches the token.
func New(cfg Config, opts ...Option) (*Client, error) {
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	switch {
	case cfg.BaseURL == "":
		return nil, errors.New("qpayquick: Config.BaseURL is required")
	case cfg.Username == "" || cfg.Password == "":
		return nil, errors.New("qpayquick: Config.Username and Config.Password are required")
	case strings.TrimSpace(cfg.TerminalID) == "":
		return nil, errors.New("qpayquick: Config.TerminalID is required")
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	base = strings.TrimSuffix(base, apiPrefix)

	c := &Client{
		cfg:     cfg,
		baseURL: base + apiPrefix,
		http:    &http.Client{Timeout: defaultTimeout},
		now:     time.Now,
	}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// Authenticate fetches a token now (if the cached one is not usable) and
// returns it. Calling it is optional; use it to fail fast on bad credentials
// at start-up.
func (c *Client) Authenticate(ctx context.Context) (TokenResponse, error) {
	if _, err := c.accessToken(ctx); err != nil {
		return TokenResponse{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tok.raw, nil
}

// accessToken returns a valid access token, refreshing or re-authenticating
// when needed.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	if t, ok := c.cachedAccess(); ok {
		return t, nil
	}

	c.fetch.Lock()
	defer c.fetch.Unlock()

	// Another goroutine may have fetched while we waited.
	if t, ok := c.cachedAccess(); ok {
		return t, nil
	}

	c.mu.Lock()
	var refresh string
	if c.tok != nil && c.tok.refresh != "" && c.now().Before(c.tok.refreshExpiry.Add(-expirySkew)) {
		refresh = c.tok.refresh
	}
	c.mu.Unlock()

	var (
		st  *tokenState
		err error
	)
	if refresh != "" {
		st, err = c.doRefresh(ctx, refresh)
	}
	if st == nil {
		// No refresh token, or refresh failed: fall back to full login.
		st, err = c.doLogin(ctx)
	}
	if err != nil {
		return "", err
	}

	c.mu.Lock()
	c.tok = st
	c.mu.Unlock()
	return st.access, nil
}

func (c *Client) cachedAccess() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok == nil || c.tok.access == "" {
		return "", false
	}
	if !c.now().Before(c.tok.accessExpiry.Add(-expirySkew)) {
		return "", false
	}
	return c.tok.access, true
}

// invalidate drops the cached access token if it is still the given one, so
// the next call re-authenticates (the refresh token is kept).
func (c *Client) invalidate(access string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok != nil && c.tok.access == access {
		c.tok.access = ""
	}
}

func (c *Client) doLogin(ctx context.Context) (*tokenState, error) {
	var res TokenResponse
	err := c.send(ctx, http.MethodPost, "/auth/token", map[string]string{"terminal_id": c.cfg.TerminalID}, &res, authBasic, "")
	if err != nil {
		return nil, err
	}
	return c.newTokenState(res)
}

func (c *Client) doRefresh(ctx context.Context, refresh string) (*tokenState, error) {
	var res TokenResponse
	if err := c.send(ctx, http.MethodPost, "/auth/refresh", nil, &res, authBearer, refresh); err != nil {
		return nil, err
	}
	return c.newTokenState(res)
}

func (c *Client) newTokenState(res TokenResponse) (*tokenState, error) {
	if res.AccessToken == "" {
		return nil, errors.New("qpayquick: token response has no access_token")
	}
	now := c.now()
	st := &tokenState{access: res.AccessToken, refresh: res.RefreshToken, raw: res}

	// The JWT exp claim is authoritative. The body's expires_in is an absolute
	// unix time, and refresh_expires_in carries the *access* expiry on the
	// live API (the refresh JWT actually lives longer), so they are fallbacks.
	st.accessExpiry = firstTime(jwtExpiry(res.AccessToken), unixOrRelative(res.ExpiresIn, now), now.Add(5*time.Minute))
	st.refreshExpiry = firstTime(jwtExpiry(res.RefreshToken), unixOrRelative(res.RefreshExpiresIn, now), st.accessExpiry)
	return st, nil
}

func firstTime(ts ...time.Time) time.Time {
	for _, t := range ts {
		if !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}

// unixOrRelative interprets v as a unix timestamp, or as seconds from now
// when it is too small to be one.
func unixOrRelative(v int64, now time.Time) time.Time {
	switch {
	case v <= 0:
		return time.Time{}
	case v < 1_000_000_000:
		return now.Add(time.Duration(v) * time.Second)
	default:
		return time.Unix(v, 0)
	}
}
