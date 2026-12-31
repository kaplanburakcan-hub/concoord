package projects

import (
	"strings"
	"time"
)

// Saf doğrulama fonksiyonları — DB'siz, tam test edilebilir. Handler'lar bunları
// çağırır; testler doğrudan doğrular (Plan: kritik kurallar kod düzeyinde garanti).

// ProjectStatuses / MilestoneStatuses — izinli statü kümeleri (DB CHECK ile birebir).
var ProjectStatuses = map[string]bool{
	"Planning": true, "Active": true, "OnHold": true, "Closed": true, "Archived": true,
}

var MilestoneStatuses = map[string]bool{
	"Planned": true, "InProgress": true, "Completed": true, "Delayed": true,
}

// ContractCurrencies — proje tanımında seçilebilen sözleşme para birimleri.
var ContractCurrencies = map[string]bool{"TRY": true, "EUR": true, "USD": true}

// ActiveExtra — statü "Active" olduğunda künyede zorunlu olan ek alanlar.
type ActiveExtra struct {
	SiteHandoverDate string // yer teslim / iş başı tarihi (YYYY-MM-DD)
	ClientRepName    string // işveren proje sorumlusu
	SiteManagerName  string // şantiye şefi
}

// ValidateProject — proje künyesi alan doğrulaması. Boş map = geçerli.
// status "Active" ise extra'daki üç alan zorunlu hale gelir.
func ValidateProject(code, name, currency, status string, extra ActiveExtra) map[string]string {
	f := map[string]string{}
	if code == "" {
		f["code"] = "zorunlu"
	}
	if name == "" {
		f["name"] = "zorunlu"
	}
	if len(currency) != 3 {
		f["currency"] = "3 harfli ISO kodu olmalı (ör. TRY, USD, EUR)"
	}
	if !ProjectStatuses[status] {
		f["status"] = "geçersiz statü"
	}
	if status == "Active" {
		if strings.TrimSpace(extra.SiteHandoverDate) == "" {
			f["site_handover_date"] = "proje Aktif iken zorunlu"
		}
		if strings.TrimSpace(extra.ClientRepName) == "" {
			f["client_rep_name"] = "proje Aktif iken zorunlu"
		}
		if strings.TrimSpace(extra.SiteManagerName) == "" {
			f["site_manager_name"] = "proje Aktif iken zorunlu"
		}
	}
	return f
}

// ValidateAmounts — künye tutarları (Yapım Bütçesi, Sözleşme Bedeli) boş
// olabilir; girildiyse negatif olamaz. Boş map = geçerli.
func ValidateAmounts(budget, contract *float64) map[string]string {
	f := map[string]string{}
	if budget != nil && *budget < 0 {
		f["budget_total"] = "negatif olamaz"
	}
	if contract != nil && *contract < 0 {
		f["contract_amount"] = "negatif olamaz"
	}
	return f
}

// ValidateMilestone — milestone alan doğrulaması.
func ValidateMilestone(name, status string, weightPct *float64) map[string]string {
	f := map[string]string{}
	if name == "" {
		f["name"] = "zorunlu"
	}
	if !MilestoneStatuses[status] {
		f["status"] = "geçersiz statü"
	}
	if weightPct != nil && (*weightPct < 0 || *weightPct > 100) {
		f["weight_pct"] = "0–100 aralığında olmalı"
	}
	return f
}

// ValidateContractor — yüklenici (müteahhit firma) proje açılışında zorunludur.
// Boş map = geçerli.
func ValidateContractor(name string) map[string]string {
	f := map[string]string{}
	if strings.TrimSpace(name) == "" {
		f["contractor_name"] = "zorunlu"
	}
	return f
}

// ValidateDates — proje başlangıç ve bitiş tarihleri (YYYY-MM-DD; boş olabilir).
func ValidateDates(start, end string) map[string]string {
	f := map[string]string{}
	for alan, v := range map[string]string{"start_date": start, "end_date": end} {
		if _, err := time.Parse(time.DateOnly, v); v != "" && err != nil {
			f[alan] = "geçerli bir tarih girin"
		}
	}
	if len(f) == 0 && start != "" && end != "" && end < start {
		f["end_date"] = "bitiş tarihi başlangıçtan önce olamaz"
	}
	return f
}

// ValidateKesinTeminatOrani — kesin teminat oranı (%) proje künyesinde
// zorunludur ve 0 ile 100 arasında olmalıdır. Nil = eksik.
func ValidateKesinTeminatOrani(oran *float64) map[string]string {
	f := map[string]string{}
	if oran == nil {
		f["kesin_teminat_orani"] = "zorunlu (kesin teminat mektubu oranı %)"
	} else if *oran <= 0 || *oran > 100 {
		f["kesin_teminat_orani"] = "0 ile 100 arasında olmalı"
	}
	return f
}
