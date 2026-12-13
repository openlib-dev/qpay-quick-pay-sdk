package qpayquick

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// FlexString decodes a JSON string, number or null into a string. QPay is
// inconsistent about these (e.g. amounts come as "100.00", ids as "1" or null).
type FlexString string

func (f *FlexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = FlexString(s)
		return nil
	}
	*f = FlexString(b) // number or bool literal, kept verbatim
	return nil
}

func (f FlexString) String() string { return string(f) }

// Float parses the value as a number (e.g. an amount "100.00" -> 100).
func (f FlexString) Float() (float64, error) { return strconv.ParseFloat(string(f), 64) }

// ---------------------------------------------------------------- auth

// TokenResponse is the body of POST /v2/auth/token and /v2/auth/refresh.
//
// ExpiresIn and RefreshExpiresIn are absolute unix timestamps, not durations.
// On the live API RefreshExpiresIn equals the access-token expiry; the client
// uses the JWT exp claims instead.
type TokenResponse struct {
	TokenType        string     `json:"token_type"`
	RefreshExpiresIn int64      `json:"refresh_expires_in"`
	RefreshToken     string     `json:"refresh_token"`
	AccessToken      string     `json:"access_token"`
	ExpiresIn        int64      `json:"expires_in"`
	Scope            string     `json:"scope"`
	NotBeforePolicy  FlexString `json:"not-before-policy"`
	SessionState     string     `json:"session_state"`
}

// ---------------------------------------------------------------- merchants

// Merchant types.
const (
	MerchantTypePerson  = "PERSON"
	MerchantTypeCompany = "COMPANY"
)

// CreateCompanyRequest is the body of POST /v2/merchant/company and
// PUT /v2/merchant/company/:id.
type CreateCompanyRequest struct {
	OwnerFirstName  string `json:"owner_first_name,omitempty"`  // owner's family name (овог)
	OwnerLastName   string `json:"owner_last_name,omitempty"`   // owner's given name (нэр)
	OwnerRegisterNo string `json:"owner_register_no,omitempty"` // owner's national register no.
	RegisterNumber  string `json:"register_number"`             // company register no. (7 digits), required
	CompanyName     string `json:"company_name"`                // required
	Name            string `json:"name"`                        // business name, required
	NameEng         string `json:"name_eng,omitempty"`
	MCCCode         string `json:"mcc_code"` // required, see MCCCodes()
	City            string `json:"city"`     // aimag/city code, required, see AimagHot()
	District        string `json:"district"` // sum/district code, required, see SumDuureg()
	Address         string `json:"address"`  // required
	Phone           string `json:"phone"`    // required
	Email           string `json:"email"`    // required
	// LocationLat and LocationLng are optional coordinates, as decimal strings
	// (e.g. "47.9254"). Not in the request docs, but stored and returned.
	LocationLat string `json:"location_lat,omitempty"`
	LocationLng string `json:"location_lng,omitempty"`
}

// UpdateCompanyRequest has the same shape as CreateCompanyRequest.
type UpdateCompanyRequest = CreateCompanyRequest

// CreatePersonRequest is the body of POST /v2/merchant/person and
// PUT /v2/merchant/person/:id.
type CreatePersonRequest struct {
	RegisterNumber  string `json:"register_number"` // national register no. (e.g. УЗ96021105), required
	FirstName       string `json:"first_name"`      // family name (овог), required
	LastName        string `json:"last_name"`       // given name (нэр), required
	BusinessName    string `json:"business_name"`   // required
	BusinessNameEng string `json:"business_name_eng,omitempty"`
	MCCCode         string `json:"mcc_code"` // required
	City            string `json:"city"`     // required
	District        string `json:"district"` // required
	Address         string `json:"address"`  // required
	Phone           string `json:"phone"`    // required
	Email           string `json:"email"`    // required
}

// UpdatePersonRequest has the same shape as CreatePersonRequest.
type UpdatePersonRequest = CreatePersonRequest

// Merchant is a registered sub-merchant. It covers the create, update, get
// and list responses for both PERSON and COMPANY merchants; fields that do
// not apply to a type are empty.
type Merchant struct {
	ID          string `json:"id"`
	VendorID    string `json:"vendor_id"`
	Type        string `json:"type"` // PERSON | COMPANY
	CreatedDate string `json:"created_date"`

	RegisterNumber string `json:"register_number"`
	Name           string `json:"name"`
	NameEng        string `json:"name_eng"`

	// COMPANY
	CompanyName     string `json:"company_name"`
	OwnerRegisterNo string `json:"owner_register_no"`
	OwnerFirstName  string `json:"owner_first_name"`
	OwnerLastName   string `json:"owner_last_name"`

	// PERSON
	FirstName       string `json:"first_name"`
	LastName        string `json:"last_name"`
	BusinessName    string `json:"business_name"`
	BusinessNameEng string `json:"business_name_eng"`

	GBusinessDirectionID FlexString `json:"g_business_direction_id"`
	MCCCode              string     `json:"mcc_code"`
	City                 string     `json:"city"`
	District             string     `json:"district"`
	Address              string     `json:"address"`
	Phone                string     `json:"phone"`
	Email                string     `json:"email"`
	LocationLat          FlexString `json:"location_lat"`
	LocationLng          FlexString `json:"location_lng"`

	WechatRegistered bool       `json:"wechat_registered"`
	WechatTerminalID FlexString `json:"wechat_terminal_id"`
}

// ListMerchantsRequest is the body of POST /v2/merchant/list.
type ListMerchantsRequest struct {
	Page  int `json:"page"`  // 1..100
	Limit int `json:"limit"` // 1..1000
}

// MerchantList is the response of POST /v2/merchant/list.
type MerchantList struct {
	Count int        `json:"count"` // total merchants of the vendor
	Rows  []Merchant `json:"rows"`
}

// ---------------------------------------------------------------- invoices

// Invoice statuses.
const (
	InvoiceStatusOpen      = "OPEN"
	InvoiceStatusPaid      = "PAID"
	InvoiceStatusClosed    = "CLOSED"
	InvoiceStatusCancelled = "CANCELLED"
)

// Payment statuses.
const (
	PaymentStatusSuccess = "SUCCESS"
	PaymentStatusFailed  = "FAILED"
	PaymentStatusPending = "PENDING"
)

// BankAccount is a settlement account that receives the invoice payment.
type BankAccount struct {
	AccountBankCode string `json:"account_bank_code"` // 6 digits, e.g. "050000"; see BankCodes()
	AccountNumber   string `json:"account_number"`
	// AccountName must match the name the bank holds, or inter-bank transfers
	// can fail.
	AccountName string `json:"account_name"`
	IsDefault   bool   `json:"is_default"`
}

// CreateInvoiceRequest is the body of POST /v2/invoice.
//
// customer_logo is intentionally not sent.
type CreateInvoiceRequest struct {
	MerchantID   string        `json:"merchant_id"`           // required
	BranchCode   string        `json:"branch_code,omitempty"` // optional
	Amount       float64       `json:"amount"`                // required, > 0
	Currency     string        `json:"currency"`              // required, see Currencies(); defaults to MNT
	CustomerName string        `json:"customer_name,omitempty"`
	MCCCode      string        `json:"mcc_code"`               // required (the API stores "0" when omitted)
	CallbackURL  string        `json:"callback_url,omitempty"` // defaults to Config.CallbackURL
	Description  string        `json:"description,omitempty"`  // API defaults to "Төлбөр"
	BankAccounts []BankAccount `json:"bank_accounts"`          // required, at least one
}

// InvoiceBankAccount is a bank account as stored on an invoice.
type InvoiceBankAccount struct {
	ID              string `json:"id"`
	AccountBankCode string `json:"account_bank_code"`
	AccountNumber   string `json:"account_number"`
	AccountName     string `json:"account_name"`
	IsDefault       bool   `json:"is_default"`
	InvoiceID       string `json:"invoice_id"`
}

// DeepLink opens the invoice in a bank or wallet app.
type DeepLink struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Logo        string `json:"logo"`
	Link        string `json:"link"`
}

// Invoice is the response of POST /v2/invoice and GET /v2/invoice/:id.
type Invoice struct {
	ID                  string               `json:"id"`
	TerminalID          string               `json:"terminal_id"`
	Amount              FlexString           `json:"amount"` // e.g. "100.00"
	QRCode              string               `json:"qr_code"`
	QRImage             string               `json:"qr_image"` // base64 PNG
	Description         string               `json:"description"`
	InvoiceStatus       string               `json:"invoice_status"` // OPEN | PAID | CLOSED | CANCELLED
	InvoiceStatusDate   string               `json:"invoice_status_date"`
	CallbackURL         string               `json:"callback_url"`
	CustomerName        string               `json:"customer_name"`
	CustomerLogo        string               `json:"customer_logo"`
	Currency            string               `json:"currency"`
	MCCCode             string               `json:"mcc_code"`
	LegacyID            string               `json:"legacy_id"`
	VendorID            string               `json:"vendor_id"`
	ProcessCodeID       string               `json:"process_code_id"`
	InvoiceBankAccounts []InvoiceBankAccount `json:"invoice_bank_accounts"`
	// URLs are bank-app deep links; only returned by CreateInvoice.
	URLs []DeepLink `json:"urls"`
	// EnableExpiry and ExpiryDate are only returned by CreateInvoice
	// (undocumented; the API ignores them in the request).
	EnableExpiry bool       `json:"enable_expiry"`
	ExpiryDate   FlexString `json:"expiry_date"`
}

// ---------------------------------------------------------------- payments

// PaymentCheck is the response of POST /v2/payment/check.
type PaymentCheck struct {
	ID                string    `json:"id"`             // invoice id
	InvoiceStatus     string    `json:"invoice_status"` // OPEN | PAID | ...
	InvoiceStatusDate string    `json:"invoice_status_date"`
	Payments          []Payment `json:"payments"` // empty until paid
}

// Paid reports whether the invoice is paid and at least one payment succeeded.
func (p PaymentCheck) Paid() bool {
	if p.InvoiceStatus != InvoiceStatusPaid {
		return false
	}
	for _, pm := range p.Payments {
		if pm.PaymentStatus == PaymentStatusSuccess {
			return true
		}
	}
	return false
}

// Payment is one payment made against an invoice.
type Payment struct {
	ID                 string        `json:"id"`
	TerminalID         string        `json:"terminal_id"`
	WalletCustomerID   string        `json:"wallet_customer_id"`
	Amount             FlexString    `json:"amount"`
	EbarimtCustomerNo  string        `json:"ebarimt_customer_no"`
	Currency           string        `json:"currency"`
	PaymentName        string        `json:"payment_name"`
	PaymentDescription string        `json:"payment_description"`
	PaidBy             string        `json:"paid_by"` // P2P | CARD
	Note               string        `json:"note"`
	PaymentStatus      string        `json:"payment_status"` // SUCCESS | FAILED | PENDING
	PaymentStatusDate  string        `json:"payment_status_date"`
	Transactions       []Transaction `json:"transactions"`
}

// Transaction is a settlement transfer of a payment to a bank account.
type Transaction struct {
	ID                  string     `json:"id"`
	Description         string     `json:"description"`
	TransactionBankCode string     `json:"transaction_bank_code"`
	AccountBankCode     string     `json:"account_bank_code"`
	AccountBankName     string     `json:"account_bank_name"`
	AccountNumber       string     `json:"account_number"`
	Status              string     `json:"status"`
	Amount              FlexString `json:"amount"`
	Currency            string     `json:"currency"`
}

// ---------------------------------------------------------------- reference data

// Location is an aimag/city or sum/district code.
type Location struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// MCCCode is a merchant category code with its Mongolian name.
type MCCCode struct {
	Code string `json:"mcc_code"`
	Name string `json:"name_mon"`
}

// BankCode is a Mongolian bank code.
type BankCode struct {
	Code   string `json:"code"`
	NameEN string `json:"name_en"`
	NameMN string `json:"name_mn"`
}

// Currency is a currency accepted by invoices.
type Currency struct {
	Code string `json:"code"`
	Name string `json:"name"`
}
