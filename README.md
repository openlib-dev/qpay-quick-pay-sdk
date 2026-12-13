# qpay-quick-pay-sdk

Go SDK for the **QPay Quick Pay (QuickQR) vendor API**: register sub-merchants
and issue QR invoices on their behalf. Standard library only.

```bash
go get github.com/openlib-dev/qpay-quick-pay-sdk
```

```go
import qpayquick "github.com/openlib-dev/qpay-quick-pay-sdk"

client, err := qpayquick.New(qpayquick.Config{
    BaseURL:     qpayquick.SandboxURL, // or qpayquick.ProductionURL
    Username:    os.Getenv("QPAY_USERNAME"),
    Password:    os.Getenv("QPAY_PASSWORD"),
    TerminalID:  os.Getenv("QPAY_TERMINAL_ID"), // required by /auth/token
    CallbackURL: "https://yourapp.example/qpay/callback", // default for invoices
})

// Optional: fail fast on bad credentials at start-up.
if _, err := client.Authenticate(ctx); err != nil { ... }
```

## Authentication

Handled inside the client; you never pass tokens around.

- `POST /v2/auth/token` with HTTP Basic auth and `{"terminal_id": ...}`.
- The token is cached and shared by all goroutines; concurrent callers trigger
  a single login.
- Expiry is read from the JWT `exp` claims (the body's `refresh_expires_in`
  actually carries the access-token expiry, so it is only a fallback). Tokens
  are renewed one minute early.
- When the access token expires, `POST /v2/auth/refresh` is used with the
  refresh token; if that fails, a full login is done.
- If any call gets HTTP 401, the cached token is dropped and the call is
  retried once with a new token.
- Credentials are sent only to `/auth/token`; they are never logged.

## API

| Method | Endpoint |
|---|---|
| `CreateCompany(ctx, CreateCompanyRequest)` | `POST /v2/merchant/company` |
| `CreatePerson(ctx, CreatePersonRequest)` | `POST /v2/merchant/person` |
| `UpdateCompany(ctx, id, UpdateCompanyRequest)` | `PUT /v2/merchant/company/:id` |
| `UpdatePerson(ctx, id, UpdatePersonRequest)` | `PUT /v2/merchant/person/:id` |
| `GetMerchant(ctx, id)` | `GET /v2/merchant/:id` |
| `DeleteMerchant(ctx, id)` | `DELETE /v2/merchant/:id` |
| `ListMerchants(ctx, ListMerchantsRequest)` | `POST /v2/merchant/list` |
| `FetchAimagHot(ctx)` | `GET /v2/aimaghot` |
| `FetchSumDuureg(ctx, aimagCode)` | `GET /v2/sumduureg/:code` |
| `CreateInvoice(ctx, CreateInvoiceRequest)` | `POST /v2/invoice` |
| `GetInvoice(ctx, id)` | `GET /v2/invoice/:id` |
| `CancelInvoice(ctx, id)` | `DELETE /v2/invoice/:id` |
| `CheckPayment(ctx, invoiceID)` | `POST /v2/payment/check` |

### Create an invoice

```go
inv, err := client.CreateInvoice(ctx, qpayquick.CreateInvoiceRequest{
    MerchantID:   merchantID,
    Amount:       15000,
    Currency:     "MNT",   // default MNT
    MCCCode:      "5812",
    Description:  "Order #1234",
    CustomerName: "Bat",
    BankAccounts: []qpayquick.BankAccount{{
        AccountBankCode: "050000", // 6 digits
        AccountNumber:   "5041323449",
        AccountName:     "ГАНЗУЛ ГАНТУЛГА", // as registered at the bank
        IsDefault:       true,
    }},
})
// inv.QRCode, inv.QRImage (base64 PNG), inv.URLs (bank-app deep links)

pc, err := client.CheckPayment(ctx, inv.ID)
if pc.Paid() { ... }
```

`customer_logo` is never sent. The request is checked before it is sent
(`*qpayquick.ValidationError`), because the API silently accepts several bad
inputs: an unknown currency, a 5-digit bank code, a missing `mcc_code` (stored
as `"0"`), or `amount: 0` (rejected with a misleading `MERCHANT_REQUIRED`).

## Reference data (no network)

Extracted from `docs/2026.03.17 QUICK PAY.xlsx` for building drop-downs:

```go
qpayquick.AimagHot()          // []Location   23 aimag/city codes
qpayquick.SumDuureg("11000")  // []Location   districts of one aimag/city
qpayquick.AllSumDuureg()      // map[string][]Location
qpayquick.MCCCodes()          // []MCCCode    245 merchant category codes
qpayquick.BankCodes()         // []BankCode   20 banks
qpayquick.Currencies()        // []Currency   MNT USD CNY JPY RUB EUR

qpayquick.IsValidAimagHot, IsValidSumDuureg, IsValidMCC, IsValidBankCode, IsValidCurrency
```

The Excel only lists Ulaanbaatar's districts, so the others were taken from the
live `/sumduureg/:code` API. See [docs/DATA.md](docs/DATA.md).

## Errors

API failures are `*qpayquick.Error` with `StatusCode`, `Code` (e.g.
`INVOICE_NOTFOUND`), `Message` and, for validation failures, `Fields`.

```go
var qe *qpayquick.Error
if errors.As(err, &qe) { log.Println(qe.Code, qe.Message, qe.Fields) }
qpayquick.IsNotFound(err)      // MERCHANT_NOTFOUND (422), INVOICE_NOTFOUND (400), CUSTOMER_NOTFOUND (422)
qpayquick.IsUnauthorized(err)  // HTTP 401
qpayquick.HasCode(err, qpayquick.CodeMerchantAlreadyRegistered)
```

## Where the live API differs from the documentation

Verified against the sandbox on 2026-12-13. The SDK follows the live API.

| Area | Documentation | Live API |
|---|---|---|
| Token `refresh_expires_in` | refresh-token expiry | equals the access-token expiry; the refresh JWT lives 4 h longer |
| Token `terminal_id` | must be valid | sandbox accepts any non-empty value; empty → 401 `TERMINAL_ID_NOTFOUND` |
| Invoice response | — | extra `enable_expiry`, `expiry_date` (create only); sending them has no effect |
| `GET /invoice/:id` | — | no `urls` (deep links come only from create) |
| Company `location_lat`/`location_lng` | response only | also accepted in create/update requests (optional) |
| Invoice `customer_logo` | string | `null` |
| Invoice `description` | required | optional; defaults to `"Төлбөр"` |
| Invoice `mcc_code` | required | optional; stored as `"0"` when missing (SDK requires it) |
| Invoice `currency` | valid code | any string accepted (SDK validates) |
| Not found | 422 `NOT_FOUND_ERROR` | merchants: 422 `MERCHANT_NOTFOUND` / `CUSTOMER_NOTFOUND`; invoices: **400** `INVOICE_NOTFOUND` |
| Validation errors | — | `{"error": {"field": {"type","message"}}, "message": {...}}` |
| Merchant list `g_business_direction_id`, `wechat_registered` | string / bool | often `null` |
| Cancel invoice | `{}` | `{}`; cancelling twice also succeeds |
| `payment/check` after cancel | — | still `OPEN`; `GET /invoice/:id` shows `CANCELLED` |

## Known sandbox issues

1. **Merchant create is broken.** `POST /merchant/person` and
   `/merchant/company` check the register number against the state registry
   (`INVALID_REGISTER_NUMBER` for made-up numbers, `MERCHANT_ALREADY_REGISTERED`
   for existing ones). For a valid, unregistered number they fail with
   `400 {"error":{"merchant_id":{"type":"STRING","message":"String required!"}}}`
   — a server-side error, since `merchant_id` is not a request field. So
   create → update → delete cannot be tested on the sandbox. The same SDK
   code passes create → get → update → get → delete → confirm for both
   person and company merchants on **production** (2026-12-13, `go test -tags prod -run Prod`), so this is a
   sandbox-only problem.
2. **Existing merchants cannot be read.** `GET /merchant/:id` returns
   `422 CUSTOMER_NOTFOUND` for every listed merchant, so update/delete of a
   real merchant cannot be tested either. Invoices for those merchants work.
3. **Merchant list ignores `page` and `limit`.** It always returns the same first 20
   rows (`count` is correct), so you cannot page past them. Accepted keys are
   checked (`offset` is rejected with `Invalid!`) but paging has no effect.

## Tests

```bash
go test -race ./...                          # unit tests (fake server)
go test -tags e2e -v -run E2E ./...          # sandbox, reads .env.sandbox
go test -tags prod -v -run Prod ./...        # PRODUCTION merchant flows, reads .env.prod + data/person.json / data/company.json
```

`.env.sandbox` holds `BASE_URL`, `USER_NAME`, `USER_PASSWORD` and
`TERMINAL_ID` (default `95000059`, the documented sandbox terminal). The
invoice test uses the first merchant returned by `ListMerchants`.
