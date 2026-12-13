//go:build e2e

// End-to-end tests against the QPay Quick Pay sandbox.
//
//	go test -tags e2e -v -run E2E ./...
//
// Credentials come from .env.sandbox (BASE_URL, USER_NAME, USER_PASSWORD) or
// the environment. Optional: TERMINAL_ID (defaults to the documented sandbox
// terminal 95000059). Invoices use the first merchant from ListMerchants.
package qpayquick

import (
	"bufio"
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func loadEnv(t *testing.T) map[string]string {
	t.Helper()
	env := map[string]string{}
	if f, err := os.Open(".env.sandbox"); err == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			line := strings.TrimSpace(s.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if k, v, ok := strings.Cut(line, "="); ok {
				env[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
	}
	for _, k := range []string{"BASE_URL", "USER_NAME", "USER_PASSWORD", "TERMINAL_ID"} {
		if v := os.Getenv(k); v != "" {
			env[k] = v
		}
	}
	if env["BASE_URL"] == "" || env["USER_NAME"] == "" || env["USER_PASSWORD"] == "" {
		t.Skip("sandbox credentials not configured (.env.sandbox)")
	}
	if env["TERMINAL_ID"] == "" {
		env["TERMINAL_ID"] = "95000059"
	}
	return env
}

func e2eClient(t *testing.T) (*Client, map[string]string) {
	env := loadEnv(t)
	c, err := New(Config{
		BaseURL:     env["BASE_URL"],
		Username:    env["USER_NAME"],
		Password:    env["USER_PASSWORD"],
		TerminalID:  env["TERMINAL_ID"],
		CallbackURL: "https://example.com/qpay/callback",
	})
	if err != nil {
		t.Fatal(err)
	}
	return c, env
}

func e2eCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func TestE2EAuth(t *testing.T) {
	c, _ := e2eClient(t)
	ctx := e2eCtx(t)
	tok, err := c.Authenticate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" || tok.TokenType != "bearer" {
		t.Fatalf("unexpected token response: type=%q", tok.TokenType)
	}
	c.mu.Lock()
	st := *c.tok
	c.mu.Unlock()
	t.Logf("access expires %s, refresh expires %s", st.accessExpiry.Format(time.RFC3339), st.refreshExpiry.Format(time.RFC3339))
	if !st.accessExpiry.After(time.Now()) {
		t.Fatal("access token already expired")
	}

	// Force the refresh path.
	refreshed, err := c.doRefresh(ctx, st.refresh)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if refreshed.access == "" {
		t.Fatal("refresh returned no access token")
	}

	// Wrong password must surface as 401.
	bad, _ := New(Config{BaseURL: c.cfg.BaseURL, Username: c.cfg.Username, Password: "wrong", TerminalID: c.cfg.TerminalID})
	if _, err := bad.Authenticate(ctx); !IsUnauthorized(err) {
		t.Fatalf("bad password: want 401, got %v", err)
	}

	// A stale token is replaced transparently.
	c.mu.Lock()
	c.tok.access = "invalid.token.value"
	c.mu.Unlock()
	if _, err := c.FetchAimagHot(ctx); err != nil {
		t.Fatalf("401 retry: %v", err)
	}
}

func TestE2ELocationsMatchStaticData(t *testing.T) {
	c, _ := e2eClient(t)
	ctx := e2eCtx(t)
	live, err := c.FetchAimagHot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(live, AimagHot()) {
		t.Errorf("aimaghot differs from static data:\nlive=%v", live)
	}
	for _, a := range live {
		d, err := c.FetchSumDuureg(ctx, a.Code)
		if err != nil {
			t.Fatal(err)
		}
		want := SumDuureg(a.Code)
		if len(d) != len(want) || (len(d) > 0 && !reflect.DeepEqual(d, want)) {
			t.Errorf("sumduureg %s differs from static data", a.Code)
		}
	}
}

func TestE2EMerchants(t *testing.T) {
	c, _ := e2eClient(t)
	ctx := e2eCtx(t)

	list, err := c.ListMerchants(ctx, ListMerchantsRequest{Page: 1, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("merchant count=%d rows=%d", list.Count, len(list.Rows))
	if list.Count == 0 || len(list.Rows) == 0 {
		t.Fatal("no merchants listed")
	}

	_, err = c.GetMerchant(ctx, "00000000-0000-0000-0000-000000000000")
	if !HasCode(err, CodeMerchantNotFound) {
		t.Fatalf("GetMerchant(missing): want MERCHANT_NOTFOUND, got %v", err)
	}
	if err := c.DeleteMerchant(ctx, "00000000-0000-0000-0000-000000000000"); !IsNotFound(err) {
		t.Fatalf("DeleteMerchant(missing): want not found, got %v", err)
	}
}

// Full create -> get -> update -> get -> delete -> get cycle, for both
// merchant types. Each step fails the test with the API's own error.
func TestE2EPersonMerchantCRUD(t *testing.T) {
	c, _ := e2eClient(t)
	ctx := e2eCtx(t)
	req := CreatePersonRequest{
		RegisterNumber: "УЗ96021105", FirstName: "Тест", LastName: "СДК",
		BusinessName: "SDK e2e", BusinessNameEng: "SDK e2e", MCCCode: "5812",
		City: "11000", District: "17000", Address: "11-р хороо", Phone: "88614450", Email: "sdk@example.com",
	}
	m, err := c.CreatePerson(ctx, req)
	if err != nil {
		t.Fatalf("CreatePerson: %v", err)
	}
	t.Cleanup(func() { _ = c.DeleteMerchant(context.Background(), m.ID) })
	if m.ID == "" || m.Type != MerchantTypePerson || m.RegisterNumber != req.RegisterNumber {
		t.Errorf("create response: %+v", m)
	}
	req.BusinessName = "SDK e2e updated"
	upd, err := c.UpdatePerson(ctx, m.ID, req)
	if err != nil {
		t.Fatalf("UpdatePerson: %v", err)
	}
	if upd.BusinessName != req.BusinessName {
		t.Errorf("update not applied: business_name=%q", upd.BusinessName)
	}
	checkGetDelete(t, c, m.ID, MerchantTypePerson)
}

func TestE2ECompanyMerchantCRUD(t *testing.T) {
	c, _ := e2eClient(t)
	ctx := e2eCtx(t)
	req := CreateCompanyRequest{
		OwnerFirstName: "Тест", OwnerLastName: "СДК", OwnerRegisterNo: "УЗ96021105",
		RegisterNumber: "2064431", CompanyName: "SDK TEST LLC", Name: "SDK e2e", NameEng: "SDK E2E",
		MCCCode: "5311", City: "11000", District: "12000", Address: "6 хороо", Phone: "99112210", Email: "sdkco@example.com",
	}
	m, err := c.CreateCompany(ctx, req)
	if err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	t.Cleanup(func() { _ = c.DeleteMerchant(context.Background(), m.ID) })
	if m.ID == "" || m.Type != MerchantTypeCompany || m.RegisterNumber != req.RegisterNumber {
		t.Errorf("create response: %+v", m)
	}
	req.Name = "SDK e2e updated"
	upd, err := c.UpdateCompany(ctx, m.ID, req)
	if err != nil {
		t.Fatalf("UpdateCompany: %v", err)
	}
	if upd.Name != req.Name {
		t.Errorf("update not applied: name=%q", upd.Name)
	}
	checkGetDelete(t, c, m.ID, MerchantTypeCompany)
}

func checkGetDelete(t *testing.T, c *Client, id, typ string) {
	t.Helper()
	ctx := e2eCtx(t)
	got, err := c.GetMerchant(ctx, id)
	if err != nil {
		t.Fatalf("GetMerchant: %v", err)
	}
	if got.ID != id || got.Type != typ {
		t.Errorf("GetMerchant: id=%q type=%q", got.ID, got.Type)
	}
	if err := c.DeleteMerchant(ctx, id); err != nil {
		t.Fatalf("DeleteMerchant: %v", err)
	}
	if _, err := c.GetMerchant(ctx, id); !IsNotFound(err) {
		t.Fatalf("GetMerchant after delete: want not found, got %v", err)
	}
}

func TestE2EInvoiceLifecycle(t *testing.T) {
	c, _ := e2eClient(t)
	ctx := e2eCtx(t)

	// Invoices are issued for the first merchant of the vendor's list.
	list, err := c.ListMerchants(ctx, ListMerchantsRequest{Page: 1, Limit: 1})
	if err != nil {
		t.Fatalf("ListMerchants: %v", err)
	}
	if len(list.Rows) == 0 {
		t.Fatal("ListMerchants returned no merchants to invoice")
	}
	merchantID := list.Rows[0].ID
	t.Logf("using merchant %s (%s)", merchantID, list.Rows[0].Type)

	req := CreateInvoiceRequest{
		MerchantID:   merchantID,
		Amount:       100,
		CustomerName: "SDK e2e",
		MCCCode:      "5812",
		Description:  "sdk e2e invoice",
		BankAccounts: []BankAccount{{AccountBankCode: "050000", AccountNumber: "5041323449", AccountName: "test account", IsDefault: true}},
	}
	inv, err := c.CreateInvoice(ctx, req)
	if err != nil {
		t.Fatalf("CreateInvoice: %v", err)
	}
	t.Logf("invoice id=%s status=%s amount=%s urls=%d", inv.ID, inv.InvoiceStatus, inv.Amount, len(inv.URLs))
	if inv.ID == "" || inv.QRCode == "" || inv.QRImage == "" || inv.InvoiceStatus != InvoiceStatusOpen {
		t.Fatalf("incomplete invoice: %+v", inv)
	}
	if amt, _ := inv.Amount.Float(); amt != 100 {
		t.Errorf("amount = %s", inv.Amount)
	}
	if inv.Currency != "MNT" || inv.CallbackURL != "https://example.com/qpay/callback" || inv.CustomerLogo != "" {
		t.Errorf("defaults: currency=%q callback=%q logo=%q", inv.Currency, inv.CallbackURL, inv.CustomerLogo)
	}
	if len(inv.InvoiceBankAccounts) != 1 || inv.InvoiceBankAccounts[0].InvoiceID != inv.ID {
		t.Errorf("bank accounts: %+v", inv.InvoiceBankAccounts)
	}
	if len(inv.URLs) == 0 {
		t.Error("no deep links returned")
	}

	got, err := c.GetInvoice(ctx, inv.ID)
	if err != nil || got.ID != inv.ID || got.InvoiceStatus != InvoiceStatusOpen {
		t.Fatalf("GetInvoice: %+v %v", got, err)
	}

	pc, err := c.CheckPayment(ctx, inv.ID)
	if err != nil || pc.ID != inv.ID || pc.InvoiceStatus != InvoiceStatusOpen || pc.Paid() {
		t.Fatalf("CheckPayment: %+v %v", pc, err)
	}

	if err := c.CancelInvoice(ctx, inv.ID); err != nil {
		t.Fatalf("CancelInvoice: %v", err)
	}
	got, err = c.GetInvoice(ctx, inv.ID)
	if err != nil || got.InvoiceStatus != InvoiceStatusCancelled {
		t.Fatalf("after cancel: status=%q err=%v", got.InvoiceStatus, err)
	}
	if pc, err := c.CheckPayment(ctx, inv.ID); err == nil && pc.InvoiceStatus != InvoiceStatusCancelled {
		t.Logf("note: payment/check still reports %s after cancel (known API behaviour)", pc.InvoiceStatus)
	}

	if _, err := c.GetInvoice(ctx, "00000000-0000-0000-0000-000000000000"); !HasCode(err, CodeInvoiceNotFound) {
		t.Fatalf("GetInvoice(missing): %v", err)
	}
	if _, err := c.CheckPayment(ctx, "00000000-0000-0000-0000-000000000000"); !IsNotFound(err) {
		t.Fatalf("CheckPayment(missing): %v", err)
	}

	// Optional fields: branch code, decimal amount, second account, USD.
	req2 := req
	req2.BranchCode = "BRANCH_001"
	req2.Amount = 100.55
	req2.Currency = "USD"
	req2.BankAccounts = append(req2.BankAccounts, BankAccount{AccountBankCode: "150000", AccountNumber: "1105012345", AccountName: "acc2"})
	inv2, err := c.CreateInvoice(ctx, req2)
	if err != nil {
		t.Fatalf("CreateInvoice(variant): %v", err)
	}
	defer c.CancelInvoice(context.Background(), inv2.ID)
	if inv2.Amount != "100.55" || inv2.Currency != "USD" || len(inv2.InvoiceBankAccounts) != 2 {
		t.Errorf("variant invoice: amount=%s currency=%s accounts=%d", inv2.Amount, inv2.Currency, len(inv2.InvoiceBankAccounts))
	}

	// Merchant that does not exist.
	bad := req
	bad.MerchantID = "00000000-0000-0000-0000-000000000000"
	if _, err := c.CreateInvoice(ctx, bad); !HasCode(err, CodeMerchantNotFound) {
		t.Fatalf("CreateInvoice(bad merchant): %v", err)
	}
}
