package reportpdf

import "testing"

func TestBuildZimmetForm(t *testing.T) {
	pdf := BuildZimmetForm(ZimmetFormData{
		ProjeAd: "Örnek Proje", ProjeKod: "DEMO", Tarih: "27.12.2026", Baslik: "KKD teslimi",
		Personel: "Deneme Kişi", Gorev: "İşçi", Firma: "Ana Yüklenici", TeslimEden: "Depo Sorumlusu",
		Kalemler: []ZimmetFormKalem{
			{Ad: "Baret", Miktar: 1, Birim: "adet", BirimDeger: 250.5},
			{Ad: "İş ayakkabısı (S3)", Miktar: 1, Birim: "çift", BirimDeger: 1450},
		},
		Toplam: 1700.5,
	})
	if len(pdf) < 1000 || string(pdf[:5]) != "%PDF-" {
		t.Fatal("PDF üretilmedi")
	}
	dumpPDF(t, "zimmet.pdf", pdf)
}
