package qpayquick

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strings"
)

// ---------------------------------------------------------------- merchants

// CreateCompany registers a merchant as a company. POST /v2/merchant/company
func (c *Client) CreateCompany(ctx context.Context, req CreateCompanyRequest) (*Merchant, error) {
	if err := validateCompany(req); err != nil {
		return nil, err
	}
	var out Merchant
	if err := c.do(ctx, http.MethodPost, "/merchant/company", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreatePerson registers a merchant as an individual. POST /v2/merchant/person
func (c *Client) CreatePerson(ctx context.Context, req CreatePersonRequest) (*Merchant, error) {
	if err := validatePerson(req); err != nil {
		return nil, err
	}
	var out Merchant
	if err := c.do(ctx, http.MethodPost, "/merchant/person", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateCompany updates a company merchant. PUT /v2/merchant/company/:id
func (c *Client) UpdateCompany(ctx context.Context, merchantID string, req UpdateCompanyRequest) (*Merchant, error) {
	if err := requireID("merchantID", merchantID); err != nil {
		return nil, err
	}
	if err := validateCompany(req); err != nil {
		return nil, err
	}
	var out Merchant
	if err := c.do(ctx, http.MethodPut, "/merchant/company/"+url.PathEscape(merchantID), req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdatePerson updates an individual merchant. PUT /v2/merchant/person/:id
func (c *Client) UpdatePerson(ctx context.Context, merchantID string, req UpdatePersonRequest) (*Merchant, error) {
	if err := requireID("merchantID", merchantID); err != nil {
		return nil, err
	}
	if err := validatePerson(req); err != nil {
		return nil, err
	}
	var out Merchant
	if err := c.do(ctx, http.MethodPut, "/merchant/person/"+url.PathEscape(merchantID), req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetMerchant returns one merchant. GET /v2/merchant/:id
func (c *Client) GetMerchant(ctx context.Context, merchantID string) (*Merchant, error) {
	if err := requireID("merchantID", merchantID); err != nil {
		return nil, err
	}
	var out Merchant
	if err := c.do(ctx, http.MethodGet, "/merchant/"+url.PathEscape(merchantID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteMerchant removes a merchant. DELETE /v2/merchant/:id
func (c *Client) DeleteMerchant(ctx context.Context, merchantID string) error {
	if err := requireID("merchantID", merchantID); err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, "/merchant/"+url.PathEscape(merchantID), nil, nil)
}

// ListMerchants lists the vendor's merchants. POST /v2/merchant/list
//
// Page and Limit default to 1 and 20. Note: the sandbox currently ignores
// both and always returns the same first rows.
func (c *Client) ListMerchants(ctx context.Context, req ListMerchantsRequest) (*MerchantList, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.Limit <= 0 {
		req.Limit = 20
	}
	var v validator
	if req.Page > 100 {
		v.add("page must be between 1 and 100")
	}
	if req.Limit > 1000 {
		v.add("limit must be between 1 and 1000")
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	var out MerchantList
	if err := c.do(ctx, http.MethodPost, "/merchant/list", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------------------------------------------------------------- locations (live)

// FetchAimagHot returns the aimag/city list from the API. GET /v2/aimaghot
// For a static copy that needs no network call, use AimagHot().
func (c *Client) FetchAimagHot(ctx context.Context) ([]Location, error) {
	var out []Location
	if err := c.do(ctx, http.MethodGet, "/aimaghot", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FetchSumDuureg returns the sum/district list of an aimag/city from the API.
// GET /v2/sumduureg/:code. An unknown code yields an empty list.
// For a static copy, use SumDuureg().
func (c *Client) FetchSumDuureg(ctx context.Context, aimagCode string) ([]Location, error) {
	if err := requireID("aimagCode", aimagCode); err != nil {
		return nil, err
	}
	var out []Location
	if err := c.do(ctx, http.MethodGet, "/sumduureg/"+url.PathEscape(aimagCode), nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------- invoices

// CreateInvoice creates a QR invoice for a merchant. POST /v2/invoice
//
// Currency defaults to MNT and CallbackURL to Config.CallbackURL. The request
// is checked before sending because the API silently accepts some bad values
// (unknown currency, 5-digit bank codes, missing mcc_code).
func (c *Client) CreateInvoice(ctx context.Context, req CreateInvoiceRequest) (*Invoice, error) {
	if req.Currency == "" {
		req.Currency = "MNT"
	}
	if req.CallbackURL == "" {
		req.CallbackURL = c.cfg.CallbackURL
	}
	if err := validateInvoice(req); err != nil {
		return nil, err
	}
	var out Invoice
	if err := c.do(ctx, http.MethodPost, "/invoice", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetInvoice returns an invoice. GET /v2/invoice/:id
// The response has no deep-link URLs; those come only from CreateInvoice.
func (c *Client) GetInvoice(ctx context.Context, invoiceID string) (*Invoice, error) {
	if err := requireID("invoiceID", invoiceID); err != nil {
		return nil, err
	}
	var out Invoice
	if err := c.do(ctx, http.MethodGet, "/invoice/"+url.PathEscape(invoiceID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CancelInvoice cancels an invoice. DELETE /v2/invoice/:id
// Cancelling an already-cancelled invoice also succeeds.
func (c *Client) CancelInvoice(ctx context.Context, invoiceID string) error {
	if err := requireID("invoiceID", invoiceID); err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, "/invoice/"+url.PathEscape(invoiceID), nil, nil)
}

// CheckPayment returns the payment state of an invoice. POST /v2/payment/check
//
// Note: after CancelInvoice this endpoint still reports OPEN on the sandbox;
// use GetInvoice to see CANCELLED.
func (c *Client) CheckPayment(ctx context.Context, invoiceID string) (*PaymentCheck, error) {
	if err := requireID("invoiceID", invoiceID); err != nil {
		return nil, err
	}
	var out PaymentCheck
	body := map[string]string{"invoice_id": invoiceID}
	if err := c.do(ctx, http.MethodPost, "/payment/check", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------------------------------------------------------------- validation

func requireID(name, v string) error {
	if strings.TrimSpace(v) == "" {
		return &ValidationError{Problems: []string{name + " is required"}}
	}
	return nil
}

func validateLocation(v *validator, city, district string) {
	v.required("city", city)
	v.required("district", district)
	if city != "" && district != "" && IsValidAimagHot(city) && !IsValidSumDuureg(city, district) {
		v.add("district %q does not belong to city %q", district, city)
	}
	if city != "" && !IsValidAimagHot(city) {
		v.add("city %q is not a known aimag/city code", city)
	}
}

func validatePerson(r CreatePersonRequest) error {
	var v validator
	v.required("register_number", r.RegisterNumber)
	v.required("first_name", r.FirstName)
	v.required("last_name", r.LastName)
	v.required("business_name", r.BusinessName)
	v.required("mcc_code", r.MCCCode)
	validateLocation(&v, r.City, r.District)
	v.required("address", r.Address)
	v.required("phone", r.Phone)
	v.required("email", r.Email)
	return v.err()
}

func validateCompany(r CreateCompanyRequest) error {
	var v validator
	v.required("register_number", r.RegisterNumber)
	v.required("company_name", r.CompanyName)
	v.required("name", r.Name)
	v.required("mcc_code", r.MCCCode)
	validateLocation(&v, r.City, r.District)
	v.required("address", r.Address)
	v.required("phone", r.Phone)
	v.required("email", r.Email)
	return v.err()
}

func validateInvoice(r CreateInvoiceRequest) error {
	var v validator
	v.required("merchant_id", r.MerchantID)
	if !(r.Amount > 0) || math.IsInf(r.Amount, 0) {
		v.add("amount must be greater than 0")
	}
	if !IsValidCurrency(r.Currency) {
		v.add("currency %q is not supported (see Currencies())", r.Currency)
	}
	v.required("mcc_code", r.MCCCode)
	if len(r.BankAccounts) == 0 {
		v.add("bank_accounts must have at least one account")
	}
	defaults := 0
	for i, a := range r.BankAccounts {
		if !isSixDigits(a.AccountBankCode) {
			v.add("bank_accounts[%d].account_bank_code %q must be 6 digits, e.g. 050000", i, a.AccountBankCode)
		}
		if strings.TrimSpace(a.AccountNumber) == "" {
			v.add("bank_accounts[%d].account_number is required", i)
		}
		if strings.TrimSpace(a.AccountName) == "" {
			v.add("bank_accounts[%d].account_name is required", i)
		}
		if a.IsDefault {
			defaults++
		}
	}
	if len(r.BankAccounts) > 0 && defaults != 1 {
		v.add("exactly one bank account must have is_default=true (got %d)", defaults)
	}
	return v.err()
}

func isSixDigits(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
