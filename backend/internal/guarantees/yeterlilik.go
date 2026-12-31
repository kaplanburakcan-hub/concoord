package guarantees

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/httpx"
)

// Yeterlilik kuralı (KDV hariç tutarlar):
//
//	gerekli = (Sözleşme Bedeli + Fiyat Farkı Bedeli) × Kesin Teminat Oranı / 100
//	mevcut  = aktif "kesin" mektupların toplamı + aktif "fiyat_farki" mektupların toplamı
//	mevcut >= gerekli  → yeterli; aksi halde eksik (uyarı).
//
// Sözleşme bedeli: proje künyesindeki contract_amount (Ana Sözleşme ile
// senkron; zeyilname/iş artışı revizyonları buradan geçer).
// Fiyat farkı: idari hakedişlerde fiyat_farki_tutari kümülatiftir (hesap
// c − önceki toplam ile yapılır), bu yüzden en son hakedişin değeri alınır.

const tolerans = 0.005

type Sonuc struct {
	Durum                   string   `json:"durum"` // yeterli | eksik | veri_eksik
	KesinTeminatOrani       *float64 `json:"kesin_teminat_orani"`
	SozlesmeBedeli          *float64 `json:"sozlesme_bedeli"`
	FiyatFarki              float64  `json:"fiyat_farki"`
	Gerekli                 float64  `json:"gerekli"`
	KesinToplam             float64  `json:"kesin_toplam"`
	FiyatFarkiTeminatToplam float64  `json:"fiyat_farki_teminat_toplam"`
	MevcutToplam            float64  `json:"mevcut_toplam"`
	Eksik                   float64  `json:"eksik"`
	Uyarilar                []string `json:"uyarilar"`
}

// Degerlendir — saf hesap (DB'siz, testlenebilir).
func Degerlendir(oran, sozlesme *float64, fiyatFarki, kesin, fiyatFarkiTeminat float64, paraBirimiFarkli bool) Sonuc {
	s := Sonuc{
		KesinTeminatOrani:       oran,
		SozlesmeBedeli:          sozlesme,
		FiyatFarki:              fiyatFarki,
		KesinToplam:             kesin,
		FiyatFarkiTeminatToplam: fiyatFarkiTeminat,
		MevcutToplam:            kesin + fiyatFarkiTeminat,
		Uyarilar:                []string{},
	}
	if oran == nil {
		s.Uyarilar = append(s.Uyarilar, "Proje künyesinde kesin teminat oranı girilmemiş.")
	}
	if sozlesme == nil {
		s.Uyarilar = append(s.Uyarilar, "Sözleşme bedeli girilmemiş; teminat yeterliliği hesaplanamadı.")
	}
	if oran == nil || sozlesme == nil {
		s.Durum = "veri_eksik"
		return s
	}
	s.Gerekli = round2((*sozlesme + fiyatFarki) * *oran / 100)
	s.Eksik = round2(math.Max(0, s.Gerekli-s.MevcutToplam))
	if s.Eksik > tolerans {
		s.Durum = "eksik"
		s.Uyarilar = append(s.Uyarilar, fmt.Sprintf(
			"Kesin teminat yetersiz: gerekli %.2f, mevcut %.2f, eksik %.2f.", s.Gerekli, s.MevcutToplam, s.Eksik))
	} else {
		s.Durum = "yeterli"
	}
	if paraBirimiFarkli {
		s.Uyarilar = append(s.Uyarilar, "Teminat mektubu para birimi proje para birimiyle farklı; kur dönüşümü yapılmadı.")
	}
	return s
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// Hesapla — veritabanından güncel verilerle yeterlilik sonucunu hesaplar.
func Hesapla(ctx context.Context, pool *pgxpool.Pool, pid string) (Sonuc, error) {
	var oran, sozlesme *float64
	var projeParaBirimi string
	if err := pool.QueryRow(ctx,
		`SELECT kesin_teminat_orani::float8, contract_amount::float8, currency
		   FROM projects WHERE id=$1 AND deleted_at IS NULL`, pid).
		Scan(&oran, &sozlesme, &projeParaBirimi); err != nil {
		return Sonuc{}, err
	}

	var ff float64
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(fiyat_farki_tutari::float8, 0) FROM idari_hakedisler
		WHERE project_id=$1 AND deleted_at IS NULL
		ORDER BY hakedis_tarihi DESC NULLS LAST, created_at DESC LIMIT 1`, pid).Scan(&ff); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Sonuc{}, err
	}

	var kesin, ffTem float64
	var farkli bool
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(tutar) FILTER (WHERE tur='kesin'), 0)::float8,
		       COALESCE(SUM(tutar) FILTER (WHERE tur='fiyat_farki'), 0)::float8,
		       COALESCE(BOOL_OR(para_birimi <> $2), false)
		  FROM teminat_mektuplari
		 WHERE project_id=$1 AND durum='aktif' AND deleted_at IS NULL`, pid, projeParaBirimi).
		Scan(&kesin, &ffTem, &farkli); err != nil {
		return Sonuc{}, err
	}
	return Degerlendir(oran, sozlesme, ff, kesin, ffTem, farkli), nil
}

// GET /projects/{projectID}/guarantee-check
func (h *Handler) Check(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	res, err := Hesapla(r.Context(), h.pool, pid.String())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
