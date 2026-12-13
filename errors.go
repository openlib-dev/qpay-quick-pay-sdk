package qpayquick

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Error codes seen on the live API. The list is not exhaustive: compare
// Error.Code against these or against any other code QPay returns.
const (
	CodeUnauthorized              = "UnauthorizedError"
	CodeNoCredentials             = "NO_CREDENTIALS"
	CodeTerminalIDNotFound        = "TERMINAL_ID_NOTFOUND"
	CodeSystemBusy                = "SYSTEM_BUSY"
	CodeValidation                = "VALIDATION_ERROR" // set by the SDK when the API returns field errors
	CodeInvalidRegisterNumber     = "INVALID_REGISTER_NUMBER"
	CodeMerchantAlreadyRegistered = "MERCHANT_ALREADY_REGISTERED"
	CodeMerchantNotFound          = "MERCHANT_NOTFOUND"
	CodeMerchantRequired          = "MERCHANT_REQUIRED"
	CodeCustomerNotFound          = "CUSTOMER_NOTFOUND"
	CodeInvoiceNotFound           = "INVOICE_NOTFOUND"
	CodeBadTransactionData        = "BAD_TRANSACTION_DATA"
)

// FieldError is one entry of a validation error, e.g.
// {"first_name": {"type": "REQUIRED", "message": "Required!"}}.
type FieldError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// Error is a non-2xx answer from the QPay API.
//
// The API sends {"error": "...", "message": "..."} for most failures, and
// {"error": {"field": {...}}, "message": {...}} for validation failures; both
// are decoded here.
type Error struct {
	StatusCode int
	Method     string
	Path       string
	Code       string                // e.g. INVOICE_NOTFOUND
	Message    string                // human-readable message (often Mongolian)
	Fields     map[string]FieldError // set for validation failures
	Body       []byte                // raw response body
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "qpayquick: %s %s: HTTP %d", e.Method, e.Path, e.StatusCode)
	if e.Code != "" {
		b.WriteString(" ")
		b.WriteString(e.Code)
	}
	if e.Message != "" && e.Message != e.Code {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if len(e.Fields) > 0 {
		keys := make([]string, 0, len(e.Fields))
		for k := range e.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s=%s", k, e.Fields[k].Message))
		}
		b.WriteString(" [")
		b.WriteString(strings.Join(parts, ", "))
		b.WriteString("]")
	}
	return b.String()
}

// IsNotFound reports whether err says a merchant or invoice does not exist.
// QPay answers 422 for merchants and 400 for invoices, so match on the code.
func IsNotFound(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	switch e.Code {
	case CodeMerchantNotFound, CodeInvoiceNotFound, CodeCustomerNotFound:
		return true
	}
	return false
}

// IsUnauthorized reports whether err is an authentication failure.
func IsUnauthorized(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.StatusCode == 401
}

// HasCode reports whether err is an *Error with the given code.
func HasCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

func asError(err error, target **Error) bool { return errors.As(err, target) }

func newError(method, path string, status int, body []byte) *Error {
	e := &Error{StatusCode: status, Method: method, Path: path, Body: body}
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message json.RawMessage `json:"message"`
	}
	if json.Unmarshal(body, &env) != nil {
		e.Message = strings.TrimSpace(string(body))
		return e
	}
	var s string
	if json.Unmarshal(env.Error, &s) == nil {
		e.Code = s
	} else {
		var fields map[string]FieldError
		if json.Unmarshal(env.Error, &fields) == nil && len(fields) > 0 {
			e.Code = CodeValidation
			e.Fields = fields
		}
	}
	if json.Unmarshal(env.Message, &s) == nil {
		e.Message = s
	}
	return e
}

// ValidationError is returned before any request is sent when the input is
// missing something the API needs or would silently accept wrong data
// (e.g. an unknown currency).
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return "qpayquick: invalid request: " + strings.Join(e.Problems, "; ")
}

type validator struct{ problems []string }

func (v *validator) add(format string, args ...any) {
	v.problems = append(v.problems, fmt.Sprintf(format, args...))
}

func (v *validator) required(name, value string) {
	if strings.TrimSpace(value) == "" {
		v.add("%s is required", name)
	}
}

func (v *validator) err() error {
	if len(v.problems) == 0 {
		return nil
	}
	return &ValidationError{Problems: v.problems}
}
