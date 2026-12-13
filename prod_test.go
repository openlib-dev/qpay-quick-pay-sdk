//go:build prod

// Production check of the person merchant flow only:
// create -> get -> update -> get -> delete -> confirm deleted.
//
//	go test -tags prod -v -run Prod ./...
//
// Reads credentials from .env.prod and the person from data/person.json (both
// git-ignored). Nothing else is called in production.
package qpayquick

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func readEnvFile(t *testing.T, name string) map[string]string {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Skipf("%s not found", name)
	}
	defer f.Close()
	env := map[string]string{}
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
	return env
}

// person.json may use English names for city/district; the API takes codes.
var cityNames = map[string]string{"ulaanbaatar": "11000"}
var districtNames = map[string]string{
	"baganuur": "12000", "bagakhangai": "12300", "nalaikh": "12600",
	"bayanzurkh": "13000", "sukhbaatar": "14000", "chingeltei": "15000",
	"bayangol": "16000", "khan-uul": "17000", "songinokhairkhan": "18000",
}

func toCode(v string, names map[string]string) string {
	if c, ok := names[strings.ToLower(strings.TrimSpace(v))]; ok {
		return c
	}
	return v
}

func TestProdPersonMerchantFlow(t *testing.T) {
	env := readEnvFile(t, ".env.prod")
	if !strings.Contains(env["BASE_URL"], "quickqr.qpay.mn") || strings.Contains(env["BASE_URL"], "sandbox") {
		t.Fatalf("BASE_URL %q is not the production host", env["BASE_URL"])
	}
	raw, err := os.ReadFile("data/person.json")
	if err != nil {
		t.Skip("data/person.json not found")
	}
	var req CreatePersonRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("person.json: %v", err)
	}
	req.City = toCode(req.City, cityNames)
	req.District = toCode(req.District, districtNames)
	if req.BusinessName == "" {
		req.BusinessName = strings.TrimSpace(req.FirstName + " " + req.LastName)
	}

	c, err := New(Config{BaseURL: env["BASE_URL"], Username: env["USER_NAME"], Password: env["USER_PASSWORD"], TerminalID: env["TERMINAL_ID"]})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// 1. create
	m, err := c.CreatePerson(ctx, req)
	if err != nil {
		t.Fatalf("CreatePerson: %v", err)
	}
	t.Logf("created merchant id=%s type=%s", m.ID, m.Type)
	deleted := false
	t.Cleanup(func() {
		if !deleted {
			if err := c.DeleteMerchant(context.Background(), m.ID); err != nil {
				t.Errorf("CLEANUP FAILED, merchant %s still exists in production: %v", m.ID, err)
			}
		}
	})
	if m.ID == "" || m.Type != MerchantTypePerson || m.RegisterNumber != req.RegisterNumber {
		t.Errorf("create response: id=%q type=%q register=%q", m.ID, m.Type, m.RegisterNumber)
	}

	// 2. get
	got, err := c.GetMerchant(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetMerchant: %v", err)
	}
	if got.ID != m.ID || got.Type != MerchantTypePerson {
		t.Errorf("GetMerchant: id=%q type=%q", got.ID, got.Type)
	}

	// 3. update
	upd := req
	upd.BusinessName = req.BusinessName + " (updated)"
	u, err := c.UpdatePerson(ctx, m.ID, upd)
	if err != nil {
		t.Fatalf("UpdatePerson: %v", err)
	}
	if u.BusinessName != upd.BusinessName {
		t.Errorf("UpdatePerson response business_name=%q, want %q", u.BusinessName, upd.BusinessName)
	}

	// 4. get after update
	got, err = c.GetMerchant(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetMerchant after update: %v", err)
	}
	if got.BusinessName != upd.BusinessName && got.Name != upd.BusinessName {
		t.Errorf("update not visible: business_name=%q name=%q", got.BusinessName, got.Name)
	}

	// 5. delete
	if err := c.DeleteMerchant(ctx, m.ID); err != nil {
		t.Fatalf("DeleteMerchant: %v", err)
	}
	deleted = true

	// 6. confirm deleted
	if _, err := c.GetMerchant(ctx, m.ID); !IsNotFound(err) {
		t.Fatalf("GetMerchant after delete: want not found, got %v", err)
	}
	t.Log("person flow OK: create, get, update, get, delete, confirm")
}

// TestProdCompanyMerchantFlow runs the company flow only, from data/company.json:
//
//	go test -tags prod -v -run TestProdCompanyMerchantFlow ./...
func TestProdCompanyMerchantFlow(t *testing.T) {
	env := readEnvFile(t, ".env.prod")
	if !strings.Contains(env["BASE_URL"], "quickqr.qpay.mn") || strings.Contains(env["BASE_URL"], "sandbox") {
		t.Fatalf("BASE_URL %q is not the production host", env["BASE_URL"])
	}
	raw, err := os.ReadFile("data/company.json")
	if err != nil {
		t.Skip("data/company.json not found")
	}
	var req CreateCompanyRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("company.json: %v", err)
	}
	req.City = toCode(req.City, cityNames)
	req.District = toCode(req.District, districtNames)
	if req.CompanyName == "" {
		req.CompanyName = req.Name
	}

	c, err := New(Config{BaseURL: env["BASE_URL"], Username: env["USER_NAME"], Password: env["USER_PASSWORD"], TerminalID: env["TERMINAL_ID"]})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// 1. create
	m, err := c.CreateCompany(ctx, req)
	if err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	t.Logf("created merchant id=%s type=%s lat=%s lng=%s", m.ID, m.Type, m.LocationLat, m.LocationLng)
	deleted := false
	t.Cleanup(func() {
		if !deleted {
			if err := c.DeleteMerchant(context.Background(), m.ID); err != nil {
				t.Errorf("CLEANUP FAILED, merchant %s still exists in production: %v", m.ID, err)
			}
		}
	})
	if m.ID == "" || m.Type != MerchantTypeCompany || m.RegisterNumber != req.RegisterNumber {
		t.Errorf("create response: id=%q type=%q register=%q", m.ID, m.Type, m.RegisterNumber)
	}
	if m.LocationLat.String() != req.LocationLat || m.LocationLng.String() != req.LocationLng {
		t.Errorf("location not stored: got %s,%s want %s,%s", m.LocationLat, m.LocationLng, req.LocationLat, req.LocationLng)
	}

	// 2. get
	got, err := c.GetMerchant(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetMerchant: %v", err)
	}
	if got.ID != m.ID || got.Type != MerchantTypeCompany || got.Name != req.Name {
		t.Errorf("GetMerchant: id=%q type=%q name=%q", got.ID, got.Type, got.Name)
	}

	// 3. update
	upd := req
	upd.Name = req.Name + " (updated)"
	u, err := c.UpdateCompany(ctx, m.ID, upd)
	if err != nil {
		t.Fatalf("UpdateCompany: %v", err)
	}
	if u.Name != upd.Name {
		t.Errorf("UpdateCompany response name=%q, want %q", u.Name, upd.Name)
	}

	// 4. get after update
	got, err = c.GetMerchant(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetMerchant after update: %v", err)
	}
	if got.Name != upd.Name {
		t.Errorf("update not visible: name=%q", got.Name)
	}

	// 5. delete
	if err := c.DeleteMerchant(ctx, m.ID); err != nil {
		t.Fatalf("DeleteMerchant: %v", err)
	}
	deleted = true

	// 6. confirm deleted
	if _, err := c.GetMerchant(ctx, m.ID); !IsNotFound(err) {
		t.Fatalf("GetMerchant after delete: want not found, got %v", err)
	}
	t.Log("company flow OK: create, get, update, get, delete, confirm")
}
