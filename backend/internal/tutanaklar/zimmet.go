package tutanaklar

// Zimmet kalemleri: her kalemde parasal değer zorunludur. Depodan seçilen
// ürün zimmetle stoktan düşer; taslak silme, ret ya da "depoya geri al"
// seçilen iadede stok geri yazılır.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const maxKalem = 50

type Kalem struct {
	ID         string  `json:"id,omitempty"`
	KKDID      *string `json:"kkd_id"`
	DepoItemID *string `json:"depo_item_id"`
	Ad         string  `json:"ad"`
	Miktar     float64 `json:"miktar"`
	Birim      string  `json:"birim"`
	BirimDeger float64 `json:"birim_deger"`
}

// kalemHatasi — stok yetersizliği gibi kullanıcıya gösterilecek hata.
type kalemHatasi struct{ msg string }

func (e kalemHatasi) Error() string { return e.msg }

func bosIse(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	v := strings.TrimSpace(*s)
	return &v
}

// kalemleriDenetle — kalemleri normalleştirir; hata yoksa "" döner.
func kalemleriDenetle(ks []Kalem) string {
	if len(ks) == 0 {
		return "en az bir zimmet kalemi girin"
	}
	if len(ks) > maxKalem {
		return "bir tutanakta en fazla " + strconv.Itoa(maxKalem) + " kalem olabilir"
	}
	for i := range ks {
		k := &ks[i]
		n := strconv.Itoa(i+1) + ". kalem: "
		k.Ad, k.Birim = strings.TrimSpace(k.Ad), strings.TrimSpace(k.Birim)
		k.KKDID, k.DepoItemID = bosIse(k.KKDID), bosIse(k.DepoItemID)
		if k.Birim == "" {
			k.Birim = "adet"
		}
		for _, id := range []*string{k.KKDID, k.DepoItemID} {
			if id != nil {
				if _, err := uuid.Parse(*id); err != nil {
					return n + "geçersiz seçim"
				}
			}
		}
		switch {
		case k.Ad == "":
			return n + "ürün adı zorunlu"
		case !(k.Miktar > 0) || k.Miktar > 1e6:
			return n + "miktar sıfırdan büyük olmalı"
		case !(math.Round(k.BirimDeger*100) > 0) || k.BirimDeger > 1e9:
			return n + "birim değer (TL) zorunlu"
		}
	}
	return ""
}

func kalemToplami(ks []Kalem) float64 {
	t := 0.0
	for _, k := range ks {
		t += math.Round(k.Miktar*k.BirimDeger*100) / 100
	}
	return math.Round(t*100) / 100
}

func kalemOzeti(ks []Kalem) string {
	parca := make([]string, len(ks))
	for i, k := range ks {
		parca[i] = fmt.Sprintf("%s (%s %s)", k.Ad, strconv.FormatFloat(k.Miktar, 'f', -1, 64), k.Birim)
	}
	return strings.Join(parca, ", ")
}

// kalemleriEkle — kalemleri yazar ve depo seçilenleri stoktan düşer.
func kalemleriEkle(ctx context.Context, tx pgx.Tx, pid, tutanakID uuid.UUID, tarih, kime string, ks []Kalem) error {
	for i, k := range ks {
		if k.KKDID != nil {
			var var_ bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kkd_katalog WHERE id=$1::uuid)`, *k.KKDID).Scan(&var_); err != nil {
				return err
			}
			if !var_ {
				return kalemHatasi{k.Ad + ": KKD listesinde bulunamadı"}
			}
		}
		dus := k.DepoItemID != nil
		if dus {
			var mevcut float64
			var ad, birim string
			err := tx.QueryRow(ctx, `SELECT mevcut_miktar::float8, malzeme_adi, birim FROM site_warehouse_items
				WHERE id=$1::uuid AND project_id=$2 FOR UPDATE`, *k.DepoItemID, pid).Scan(&mevcut, &ad, &birim)
			if errors.Is(err, pgx.ErrNoRows) {
				return kalemHatasi{k.Ad + ": depo kalemi bu projede yok"}
			}
			if err != nil {
				return err
			}
			if mevcut+1e-9 < k.Miktar {
				return kalemHatasi{fmt.Sprintf("Depoda yeterli stok yok: %s (mevcut %s %s)", ad,
					strconv.FormatFloat(mevcut, 'f', -1, 64), birim)}
			}
			if err := stokHareketi(ctx, tx, pid, *k.DepoItemID, "cikis", -k.Miktar, tarih, "Zimmet: "+kime); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO zimmet_kalemleri
			(tutanak_id, sira, kkd_id, depo_item_id, ad, miktar, birim, birim_deger, stok_dusuldu)
			VALUES ($1,$2,$3::uuid,$4::uuid,$5,$6,$7,$8,$9)`,
			tutanakID, i, k.KKDID, k.DepoItemID, k.Ad, k.Miktar, k.Birim, k.BirimDeger, dus); err != nil {
			return err
		}
	}
	return nil
}

func stokHareketi(ctx context.Context, tx pgx.Tx, pid uuid.UUID, itemID, tur string, fark float64, tarih, aciklama string) error {
	if _, err := tx.Exec(ctx, `UPDATE site_warehouse_items SET mevcut_miktar=mevcut_miktar+$3, updated_at=NOW()
		WHERE id=$1::uuid AND project_id=$2`, itemID, pid, fark); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO site_warehouse_movements (project_id, item_id, hareket_turu, miktar, tarih, aciklama)
		VALUES ($1,$2::uuid,$3,$4,$5::date,$6)`, pid, itemID, tur, math.Abs(fark), tarih, aciklama)
	return err
}

// stoguGeriYaz — tutanağın düşülmüş kalemlerini depoya "iade" hareketiyle geri alır.
func stoguGeriYaz(ctx context.Context, tx pgx.Tx, pid, tutanakID uuid.UUID, tarih, neden string) error {
	rows, err := tx.Query(ctx, `UPDATE zimmet_kalemleri SET stok_dusuldu=false
		WHERE tutanak_id=$1 AND stok_dusuldu RETURNING depo_item_id::text, miktar::float8`, tutanakID)
	if err != nil {
		return err
	}
	type geri struct {
		item   *string
		miktar float64
	}
	var liste []geri
	var g geri
	if _, err := pgx.ForEachRow(rows, []any{&g.item, &g.miktar}, func() error {
		liste = append(liste, g)
		return nil
	}); err != nil {
		return err
	}
	for _, g := range liste {
		if g.item == nil { // depo kalemi sonradan silinmiş
			continue
		}
		if err := stokHareketi(ctx, tx, pid, *g.item, "iade", g.miktar, tarih, neden); err != nil {
			return err
		}
	}
	return nil
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// kalemleriYukle — verilen tutanakların kalemlerini tek sorguda getirir.
func kalemleriYukle(ctx context.Context, q querier, ids []uuid.UUID) (map[uuid.UUID][]Kalem, error) {
	rows, err := q.Query(ctx, `SELECT tutanak_id, id::text, kkd_id::text, depo_item_id::text, ad,
		miktar::float8, birim, birim_deger::float8
		FROM zimmet_kalemleri WHERE tutanak_id = ANY($1) ORDER BY sira`, ids)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]Kalem{}
	var tid uuid.UUID
	var k Kalem
	_, err = pgx.ForEachRow(rows, []any{&tid, &k.ID, &k.KKDID, &k.DepoItemID, &k.Ad, &k.Miktar, &k.Birim, &k.BirimDeger}, func() error {
		out[tid] = append(out[tid], k)
		return nil
	})
	return out, err
}
