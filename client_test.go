package qpayquick

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fakeJWT(exp int64) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"HS256"}`)) + "." + enc([]byte(fmt.Sprintf(`{"exp":%d}`, exp))) + ".sig"
}

type fakeAPI struct {
	t           *testing.T
	now         func() time.Time
	logins      atomic.Int32
	refreshes   atomic.Int32
	calls       atomic.Int32
	reject401   atomic.Int32 // number of upcoming API calls to reject with 401
	mu          sync.Mutex
	validTokens map[string]bool
	seq         int
	lastBody    map[string]any
}

func (f *fakeAPI) issue(w http.ResponseWriter) {
	f.mu.Lock()
	f.seq++
	now := f.now().Unix()
	access := fakeJWT(now+3600) + fmt.Sprint(f.seq)
	refresh := fakeJWT(now + 7200)
	f.validTokens[access] = true
	f.mu.Unlock()
	json.NewEncoder(w).Encode(map[string]any{
		"token_type": "bearer", "access_token": access, "refresh_token": refresh,
		"expires_in": now + 3600, "refresh_expires_in": now + 3600,
		"scope": "get_token", "not-before-policy": "0", "session_state": "sandbox",
	})
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	body, _ := io.ReadAll(r.Body)
	switch r.URL.Path {
	case "/v2/auth/token":
		u, p, ok := r.BasicAuth()
		if !ok || u != "user" || p != "pass" {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"UnauthorizedError","message":"UnauthorizedError"}`)
			return
		}
		var b map[string]string
		json.Unmarshal(body, &b)
		if b["terminal_id"] == "" {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"TERMINAL_ID_NOTFOUND","message":"TERMINAL_ID_NOTFOUND"}`)
			return
		}
		f.logins.Add(1)
		f.issue(w)
		return
	case "/v2/auth/refresh":
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"NO_CREDENTIALS","message":"NO_CREDENTIALS"}`)
			return
		}
		f.refreshes.Add(1)
		f.issue(w)
		return
	}

	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	f.mu.Lock()
	ok := f.validTokens[tok]
	if len(body) > 0 {
		f.lastBody = map[string]any{}
		json.Unmarshal(body, &f.lastBody)
	}
	f.mu.Unlock()
	f.calls.Add(1)
	if !ok || f.reject401.Load() > 0 {
		if f.reject401.Load() > 0 {
			f.reject401.Add(-1)
		}
		w.WriteHeader(401)
		io.WriteString(w, `{"error":"UnauthorizedError","message":"UnauthorizedError"}`)
		return
	}
	switch {
	case r.URL.Path == "/v2/aimaghot":
		io.WriteString(w, `[{"code":"11000","name":"Улаанбаатар"}]`)
	case r.URL.Path == "/v2/invoice" && r.Method == http.MethodPost:
		io.WriteString(w, `{"id":"inv1","amount":"100.00","invoice_status":"OPEN","customer_logo":null,"expiry_date":null,"enable_expiry":false,"urls":[{"name":"Khan bank"}]}`)
	case r.URL.Path == "/v2/invoice/missing":
		w.WriteHeader(400)
		io.WriteString(w, `{"error":"INVOICE_NOTFOUND","message":"Нэхэмжлэл олдсонгүй!"}`)
	case r.URL.Path == "/v2/invoice/inv1" && r.Method == http.MethodDelete:
		io.WriteString(w, `{}`)
	case r.URL.Path == "/v2/merchant/person":
		w.WriteHeader(400)
		io.WriteString(w, `{"error":{"first_name":{"type":"REQUIRED","message":"Required!"}},"message":{"first_name":{"type":"REQUIRED","message":"Required!"}}}`)
	case r.URL.Path == "/v2/merchant/list":
		io.WriteString(w, `{"count":2,"rows":[{"id":"m1","type":"PERSON","g_business_direction_id":null,"wechat_registered":null},{"id":"m2","type":"COMPANY","g_business_direction_id":"1","location_lat":47.9}]}`)
	default:
		w.WriteHeader(404)
		io.WriteString(w, `{"error":"NOT_FOUND"}`)
	}
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

func newTestClient(t *testing.T) (*Client, *fakeAPI, *clock) {
	t.Helper()
	clk := &clock{t: time.Unix(1_800_000_000, 0)}
	api := &fakeAPI{t: t, now: clk.Now, validTokens: map[string]bool{}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	c, err := New(Config{BaseURL: srv.URL + "/v2/", Username: "user", Password: "pass", TerminalID: "95000059", CallbackURL: "https://cb.example/x"}, WithClock(clk.Now))
	if err != nil {
		t.Fatal(err)
	}
	return c, api, clk
}

var ctx = context.Background()

func TestNewValidatesConfig(t *testing.T) {
	for _, cfg := range []Config{
		{Username: "u", Password: "p", TerminalID: "1"},
		{BaseURL: SandboxURL, Password: "p", TerminalID: "1"},
		{BaseURL: SandboxURL, Username: "u", Password: "p"},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("New(%+v) succeeded, want error", cfg)
		}
	}
}

func TestTokenIsCachedAndShared(t *testing.T) {
	c, api, _ := newTestClient(t)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.FetchAimagHot(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := api.logins.Load(); n != 1 {
		t.Fatalf("logins = %d, want 1", n)
	}
}

func TestRefreshWhenAccessExpires(t *testing.T) {
	c, api, clk := newTestClient(t)
	if _, err := c.FetchAimagHot(ctx); err != nil {
		t.Fatal(err)
	}
	clk.Add(59*time.Minute + 30*time.Second) // inside the 1 minute skew
	if _, err := c.FetchAimagHot(ctx); err != nil {
		t.Fatal(err)
	}
	if api.logins.Load() != 1 || api.refreshes.Load() != 1 {
		t.Fatalf("logins=%d refreshes=%d, want 1/1", api.logins.Load(), api.refreshes.Load())
	}
	clk.Add(3 * time.Hour) // both tokens expired -> full login
	if _, err := c.FetchAimagHot(ctx); err != nil {
		t.Fatal(err)
	}
	if api.logins.Load() != 2 {
		t.Fatalf("logins=%d, want 2", api.logins.Load())
	}
}

func TestRetryOnceOn401(t *testing.T) {
	c, api, _ := newTestClient(t)
	if _, err := c.FetchAimagHot(ctx); err != nil {
		t.Fatal(err)
	}
	api.reject401.Store(1)
	if _, err := c.FetchAimagHot(ctx); err != nil {
		t.Fatalf("want retry to succeed, got %v", err)
	}
	api.reject401.Store(5)
	_, err := c.FetchAimagHot(ctx)
	if !IsUnauthorized(err) {
		t.Fatalf("want unauthorized after one retry, got %v", err)
	}
}

func TestBadCredentials(t *testing.T) {
	c, _, _ := newTestClient(t)
	c.cfg.Password = "wrong"
	_, err := c.Authenticate(ctx)
	if !IsUnauthorized(err) {
		t.Fatalf("want 401, got %v", err)
	}
}

func TestCreateInvoiceBodyAndDefaults(t *testing.T) {
	c, api, _ := newTestClient(t)
	inv, err := c.CreateInvoice(ctx, CreateInvoiceRequest{
		MerchantID: "m1", Amount: 100, MCCCode: "5812", Description: "x",
		BankAccounts: []BankAccount{{AccountBankCode: "050000", AccountNumber: "1", AccountName: "a", IsDefault: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if inv.ID != "inv1" || inv.Amount != "100.00" || len(inv.URLs) != 1 {
		t.Fatalf("unexpected invoice %+v", inv)
	}
	b := api.lastBody
	if _, has := b["customer_logo"]; has {
		t.Error("customer_logo must never be sent")
	}
	if b["currency"] != "MNT" || b["callback_url"] != "https://cb.example/x" {
		t.Errorf("defaults not applied: %v", b)
	}
	if _, has := b["branch_code"]; has {
		t.Error("empty branch_code should be omitted")
	}
}

func TestInvoiceValidation(t *testing.T) {
	c, api, _ := newTestClient(t)
	good := CreateInvoiceRequest{MerchantID: "m", Amount: 1, MCCCode: "5812",
		BankAccounts: []BankAccount{{AccountBankCode: "050000", AccountNumber: "1", AccountName: "a", IsDefault: true}}}
	cases := map[string]func(r *CreateInvoiceRequest){
		"zero amount":  func(r *CreateInvoiceRequest) { r.Amount = 0 },
		"bad currency": func(r *CreateInvoiceRequest) { r.Currency = "XXX" },
		"no mcc":       func(r *CreateInvoiceRequest) { r.MCCCode = "" },
		"no merchant":  func(r *CreateInvoiceRequest) { r.MerchantID = "" },
		"no accounts":  func(r *CreateInvoiceRequest) { r.BankAccounts = nil },
		"5-digit bank": func(r *CreateInvoiceRequest) { r.BankAccounts[0].AccountBankCode = "50000" },
		"no default":   func(r *CreateInvoiceRequest) { r.BankAccounts[0].IsDefault = false },
		"no acct name": func(r *CreateInvoiceRequest) { r.BankAccounts[0].AccountName = "" },
	}
	for name, mut := range cases {
		r := good
		r.BankAccounts = append([]BankAccount(nil), good.BankAccounts...)
		mut(&r)
		_, err := c.CreateInvoice(ctx, r)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: want ValidationError, got %v", name, err)
		}
	}
	if api.calls.Load() != 0 {
		t.Errorf("invalid requests reached the API %d times", api.calls.Load())
	}
}

func TestErrorDecoding(t *testing.T) {
	c, _, _ := newTestClient(t)
	_, err := c.GetInvoice(ctx, "missing")
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeInvoiceNotFound || e.StatusCode != 400 || !IsNotFound(err) {
		t.Fatalf("got %#v", err)
	}
	_, err = c.CreatePerson(ctx, CreatePersonRequest{RegisterNumber: "УЗ96021105", FirstName: "a", LastName: "b", BusinessName: "c", MCCCode: "5812", City: "11000", District: "17000", Address: "x", Phone: "1", Email: "e"})
	if !errors.As(err, &e) || e.Code != CodeValidation || e.Fields["first_name"].Type != "REQUIRED" {
		t.Fatalf("got %#v", err)
	}
	if !strings.Contains(err.Error(), "first_name=Required!") {
		t.Errorf("error text: %s", err)
	}
}

func TestMerchantListFlexibleTypes(t *testing.T) {
	c, _, _ := newTestClient(t)
	l, err := c.ListMerchants(ctx, ListMerchantsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if l.Count != 2 || l.Rows[1].GBusinessDirectionID != "1" || l.Rows[1].LocationLat != "47.9" {
		t.Fatalf("%+v", l)
	}
}

func TestCancelInvoice(t *testing.T) {
	c, _, _ := newTestClient(t)
	if err := c.CancelInvoice(ctx, "inv1"); err != nil {
		t.Fatal(err)
	}
	var ve *ValidationError
	if err := c.CancelInvoice(ctx, " "); !errors.As(err, &ve) {
		t.Fatalf("want validation error, got %v", err)
	}
}

func TestPersonLocationValidation(t *testing.T) {
	r := CreatePersonRequest{RegisterNumber: "x", FirstName: "a", LastName: "b", BusinessName: "c", MCCCode: "5812", City: "11000", District: "21001", Address: "x", Phone: "1", Email: "e"}
	if err := validatePerson(r); err == nil {
		t.Fatal("district outside city accepted")
	}
	r.District = "17000"
	if err := validatePerson(r); err != nil {
		t.Fatal(err)
	}
}

func TestTokenExpiryFallbacks(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := &Client{now: func() time.Time { return now }}
	st, err := c.newTokenState(TokenResponse{AccessToken: "opaque", ExpiresIn: 3600})
	if err != nil || !st.accessExpiry.Equal(now.Add(time.Hour)) {
		t.Fatalf("relative expires_in: %v %v", st.accessExpiry, err)
	}
	st, _ = c.newTokenState(TokenResponse{AccessToken: fakeJWT(now.Unix() + 60), ExpiresIn: now.Unix() + 9999})
	if !st.accessExpiry.Equal(now.Add(time.Minute)) {
		t.Fatalf("jwt exp should win: %v", st.accessExpiry)
	}
}
