package idarihakedis

// Avans iadesi avans tutarını aşamaz: hakedişlerdeki AVANS kesintilerinin
// toplamı, kayıtlı avansların toplamından büyük olamaz. Bu toplamı değiştiren
// her işlem proje kilidi altında denetlenir.

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const kurusPayi = 0.005

func avansKilidi(ctx context.Context, tx pgx.Tx, pid uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('idari_avans:'||$1::text, 0))`, pid.String())
	return err
}

// avansToplamlari — kayıtlı avans toplamı ve hakedişlerde kesilen toplam.
// haricAvans / haricHakedis verilen kayıtları toplam dışında bırakır.
func avansToplamlari(ctx context.Context, tx pgx.Tx, pid, haricAvans, haricHakedis uuid.UUID) (avans, kesilen float64, err error) {
	// Eski kayıtlarda kalemin kodu yoktur, yalnız adı vardır (bkz. kodFromAd).
	err = tx.QueryRow(ctx, `
		SELECT
		  (SELECT COALESCE(SUM(tutar),0)::float8 FROM idari_avanslar
		    WHERE project_id=$1 AND deleted_at IS NULL AND id<>$2),
		  (SELECT COALESCE(SUM((k->>'tutar')::numeric),0)::float8
		     FROM idari_hakedisler h
		    CROSS JOIN LATERAL jsonb_array_elements(
		          CASE WHEN jsonb_typeof(h.kesintiler)='array' THEN h.kesintiler ELSE '[]'::jsonb END) k
		    WHERE h.project_id=$1 AND h.deleted_at IS NULL AND h.id<>$3
		      AND (k->>'kod'='AVANS' OR (COALESCE(k->>'kod','')='' AND k->>'ad' ILIKE '%avans%')))`,
		pid, haricAvans, haricHakedis).Scan(&avans, &kesilen)
	return round2(avans), round2(kesilen), err
}

func avansKesintisi(ks []KesintiKalem) (toplam float64) {
	for _, k := range ks {
		if k.Kod == "AVANS" {
			toplam += k.Tutar
		}
	}
	return round2(toplam)
}

// mahsupHatasi — hakedişteki avans mahsubu kabul edilemiyorsa nedenini döner.
// eski: kaydın mevcut mahsubu; artırılmayan eski bir değer kaydı kilitlemez.
func mahsupHatasi(yeni, eski, avans, kesilenDiger float64) string {
	kalan := max(round2(avans-kesilenDiger), 0)
	switch {
	case yeni < 0:
		return "Avans mahsubu negatif olamaz."
	case yeni <= kalan+kurusPayi || (eski > 0 && yeni <= eski+kurusPayi):
		return ""
	case avans == 0:
		return "Bu projede avans kaydı yok; avans mahsubu girmek için önce Avans Girişi yapın."
	}
	return fmt.Sprintf("Avans mahsubu kalan avansı aşamaz. Kalan avans: %s TL, girilen: %s TL.", tl(kalan), tl(yeni))
}

// tl — tutarı Türkçe biçimde yazar (1.234.567,89).
func tl(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	if neg {
		whole = "-" + whole
	}
	return whole + "," + frac
}
