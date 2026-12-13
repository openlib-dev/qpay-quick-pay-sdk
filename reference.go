package qpayquick

import "slices"

// Static reference data extracted from the QPay Quick Pay documentation
// (docs/2026.03.17 QUICK PAY.xlsx). Use it to build drop-downs in a backend
// without calling the API. Each function returns a fresh copy, so callers may
// modify the result freely.

// AimagHot returns the aimag/city codes (sheet get_aimaghot).
func AimagHot() []Location { return slices.Clone(aimagHot) }

// SumDuureg returns the sum/district codes of one aimag/city (sheet
// get_district for Ulaanbaatar, the API for the rest). It returns nil for an
// unknown aimag code.
func SumDuureg(aimagCode string) []Location { return slices.Clone(sumDuureg[aimagCode]) }

// AllSumDuureg returns every sum/district list keyed by aimag/city code.
func AllSumDuureg() map[string][]Location {
	out := make(map[string][]Location, len(sumDuureg))
	for k, v := range sumDuureg {
		out[k] = slices.Clone(v)
	}
	return out
}

// MCCCodes returns the merchant category codes (sheet mcc_code).
func MCCCodes() []MCCCode { return slices.Clone(mccCodes) }

// BankCodes returns the bank codes (sheet bank_code).
func BankCodes() []BankCode { return slices.Clone(bankCodes) }

// Currencies returns the supported invoice currencies (sheet currency_code).
func Currencies() []Currency { return slices.Clone(currencyCodes) }

// IsValidAimagHot reports whether code is a known aimag/city code.
func IsValidAimagHot(code string) bool {
	_, ok := sumDuureg[code]
	return ok
}

// IsValidSumDuureg reports whether district belongs to the aimag/city.
func IsValidSumDuureg(aimagCode, district string) bool {
	return slices.ContainsFunc(sumDuureg[aimagCode], func(l Location) bool { return l.Code == district })
}

// IsValidMCC reports whether code is in the documented MCC list.
func IsValidMCC(code string) bool {
	return slices.ContainsFunc(mccCodes, func(m MCCCode) bool { return m.Code == code })
}

// IsValidBankCode reports whether code is in the documented bank list.
func IsValidBankCode(code string) bool {
	return slices.ContainsFunc(bankCodes, func(b BankCode) bool { return b.Code == code })
}

// IsValidCurrency reports whether code is a supported invoice currency.
func IsValidCurrency(code string) bool {
	return slices.ContainsFunc(currencyCodes, func(c Currency) bool { return c.Code == code })
}
