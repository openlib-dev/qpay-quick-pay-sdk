package qpayquick

import "testing"

func TestReferenceData(t *testing.T) {
	if n := len(AimagHot()); n != 23 {
		t.Errorf("AimagHot: %d entries, want 23", n)
	}
	if n := len(SumDuureg("11000")); n != 9 {
		t.Errorf("SumDuureg(11000): %d entries, want 9", n)
	}
	for _, a := range AimagHot() {
		if len(SumDuureg(a.Code)) == 0 && a.Code != "99999" {
			t.Errorf("aimag %s has no districts", a.Code)
		}
	}
	if n := len(MCCCodes()); n != 245 {
		t.Errorf("MCCCodes: %d entries, want 245", n)
	}
	if n := len(BankCodes()); n != 20 {
		t.Errorf("BankCodes: %d entries, want 20", n)
	}
	if n := len(Currencies()); n != 6 {
		t.Errorf("Currencies: %d entries, want 6", n)
	}
	if !IsValidBankCode("050000") || IsValidBankCode("50000") {
		t.Error("IsValidBankCode")
	}
	if !IsValidMCC("5812") || !IsValidCurrency("MNT") || IsValidCurrency("XXX") {
		t.Error("IsValidMCC / IsValidCurrency")
	}
	// Returned slices are copies.
	a := AimagHot()
	a[0].Name = "changed"
	if AimagHot()[0].Name == "changed" {
		t.Error("AimagHot returned shared backing array")
	}
}
