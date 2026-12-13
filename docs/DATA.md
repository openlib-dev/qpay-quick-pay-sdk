`data.go` is generated from `docs/2026.03.17 QUICK PAY.xlsx`
(sheets `get_aimaghot`, `get_district`, `mcc_code`, `bank_code`, `currency_code`).

The Excel `get_district` sheet only lists Ulaanbaatar (11000). The remaining
sum/district lists were fetched from the sandbox `GET /v2/sumduureg/:code` for
every aimag code; the Ulaanbaatar list and the aimag list were checked to be
identical to the Excel sheets.
