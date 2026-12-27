package reportpdf

import (
	"fmt"
	"time"
)

// ZimmetFormKalem — teslim formunda bir satır.
type ZimmetFormKalem struct {
	Ad         string
	Miktar     float64
	Birim      string
	BirimDeger float64
}

// ZimmetFormData — zimmet teslim formunun girdisi.
type ZimmetFormData struct {
	ProjeAd, ProjeKod      string
	Tarih, Baslik          string
	Personel, Gorev, Firma string
	TeslimEden             string
	Kalemler               []ZimmetFormKalem
	Toplam                 float64
	GeneratedAt            time.Time
}

// BuildZimmetForm — imza alanlı zimmet teslim tutanağı PDF'i.
func BuildZimmetForm(in ZimmetFormData) []byte {
	if in.GeneratedAt.IsZero() {
		in.GeneratedAt = time.Now()
	}
	p := newPage("ZİMMET TESLİM FORMU", "ConCoord · Zimmet Teslim Formu · "+in.ProjeKod, "Zimmet · "+in.ProjeKod)
	p.bigHeader("ZİMMET TESLİM FORMU", in.Personel, 20, in.Tarih, fmt.Sprintf("%s · %s", in.ProjeAd, in.ProjeKod))

	p.section("Teslim alan", "")
	p.table(fillCols([]col{{Title: "Ad Soyad", W: 180}, {Title: "Görev", W: 110}, {Title: "Firma", W: -1}}, cW),
		[][]string{{in.Personel, in.Gorev, in.Firma}}, true)
	p.y += 8

	p.section("Teslim edilen kalemler", in.Baslik)
	cols := fillCols([]col{
		{Title: "Ürün", W: -1}, {Title: "Miktar", W: 80, Right: true},
		{Title: "Birim değer (TL)", W: 90, Right: true}, {Title: "Tutar (TL)", W: 90, Right: true},
	}, cW)
	var rows [][]string
	for _, k := range in.Kalemler {
		rows = append(rows, []string{k.Ad, Qty(k.Miktar) + " " + k.Birim, Num(k.BirimDeger, 2), Num(k.Miktar*k.BirimDeger, 2)})
	}
	rows = append(rows, []string{"TOPLAM", "", "", Num(in.Toplam, 2)})
	p.table(cols, rows, true)
	p.y += 14

	// İmza bloğu bölünmesin.
	p.need(120)
	y := p.y
	h := p.noteBox(mL, y, cW, "Taahhüt",
		"Yukarıda dökümü yapılan malzemeleri eksiksiz ve sağlam olarak teslim aldım. Talimatlara uygun kullanacağımı, "+
			"koruyacağımı ve işten ayrılışımda ya da istendiğinde iade edeceğimi kabul ederim.")
	p.y = y + h + 14
	p.table(fillCols([]col{{Title: "Teslim eden", W: cW / 2}, {Title: "Teslim alan", W: -1}}, cW),
		[][]string{{in.TeslimEden, in.Personel}, {"İmza:", "İmza:"}, {" ", " "}, {" ", " "}}, false)
	return p.finish(in.GeneratedAt)
}
