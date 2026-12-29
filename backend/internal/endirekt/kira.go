// Kiralık makine maliyetinin endirekt "gerçekleşen"e tahakkuku. Fatura
// girilmese de aktif kiralama işler; fatura, kapsadığı günlerin yerine geçer.
package endirekt

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

const kiraKaynak = "makine_kira_faturasi"

type kira struct {
	Gecerli time.Time
	Tip     string // "aylik" | "gunluk"
	Ucret   float64
}

type donem struct{ Bas, Bit time.Time }

// kiraTahakkuk — [bas, son] günlerinden fatura dönemlerine girmeyenlerin kirası.
// Aylık anlaşmada tam ay tam ücret, eksik ay gün oranıyla. kiralar tarihe göre
// artan sıralı; ilk kayıttan önceki günlerde ilk anlaşma geçerlidir.
func kiraTahakkuk(kiralar []kira, bas, son time.Time, faturali []donem) float64 {
	if len(kiralar) == 0 || son.Before(bas) {
		return 0
	}
	toplam, i := 0.0, 0
gunler:
	for g := bas; !g.After(son); g = g.AddDate(0, 0, 1) {
		for i+1 < len(kiralar) && !kiralar[i+1].Gecerli.After(g) {
			i++
		}
		for _, d := range faturali {
			if !g.Before(d.Bas) && !g.After(d.Bit) {
				continue gunler
			}
		}
		if kiralar[i].Tip == "gunluk" {
			toplam += kiralar[i].Ucret
		} else {
			toplam += kiralar[i].Ucret / float64(time.Date(g.Year(), g.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day())
		}
	}
	return math.Round(toplam*100) / 100
}

type KiraFaturasi struct {
	ID          string  `json:"id"`
	DonemBas    string  `json:"donem_bas"`
	DonemBit    string  `json:"donem_bit"`
	Tutar       float64 `json:"tutar"`
	FaturaNo    string  `json:"fatura_no"`
	OdemeTarihi string  `json:"odeme_tarihi"`
}

type KiraSatiri struct {
	AtamaID      string         `json:"atama_id"`
	Ad           string         `json:"ad"`
	Tip          string         `json:"tip"`
	Plaka        string         `json:"plaka"`
	Tedarikci    string         `json:"tedarikci"`
	Baslangic    string         `json:"baslangic"`
	Bitis        string         `json:"bitis"`
	KalemID      string         `json:"kalem_id"`
	UcretTipi    string         `json:"ucret_tipi"`
	Ucret        float64        `json:"ucret"`
	GecerliTarih string         `json:"gecerli_tarih"` // boşsa makine kartındaki günlük ücret
	Toplam       float64        `json:"toplam"`
	Faturalar    []KiraFaturasi `json:"faturalar"`
}

// kiralar — projeye atanmış kiralık makineler ve bugüne kadarki maliyetleri.
func (h *Handler) kiralar(ctx context.Context, pid uuid.UUID, bugun time.Time) ([]KiraSatiri, error) {
	anlasma := map[string][]kira{}
	rows, err := h.pool.Query(ctx, `
		SELECT k.atama_id::text, k.gecerli_tarih, k.tip, k.ucret::float8
		FROM makine_kiralari k JOIN project_machines m ON m.id=k.atama_id
		WHERE m.project_id=$1 ORDER BY k.atama_id, k.gecerli_tarih`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var k kira
		if err := rows.Scan(&id, &k.Gecerli, &k.Tip, &k.Ucret); err != nil {
			rows.Close()
			return nil, err
		}
		anlasma[id] = append(anlasma[id], k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	faturalar := map[string][]KiraFaturasi{}
	rows, err = h.pool.Query(ctx, `
		SELECT f.atama_id::text, f.id::text, to_char(f.donem_bas,'YYYY-MM-DD'), to_char(f.donem_bit,'YYYY-MM-DD'),
		       f.tutar::float8, f.fatura_no, COALESCE(to_char(f.odeme_tarihi,'YYYY-MM-DD'),'')
		FROM makine_kira_faturalari f JOIN project_machines m ON m.id=f.atama_id
		WHERE m.project_id=$1 ORDER BY f.donem_bas`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var f KiraFaturasi
		if err := rows.Scan(&id, &f.ID, &f.DonemBas, &f.DonemBit, &f.Tutar, &f.FaturaNo, &f.OdemeTarihi); err != nil {
			rows.Close()
			return nil, err
		}
		faturalar[id] = append(faturalar[id], f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = h.pool.Query(ctx, `
		SELECT m.id::text, e.ad, e.tip, COALESCE(e.plaka,''), COALESCE(e.tedarikci,''),
		       COALESCE(m.kira_baslangic, m.teslim_alindi_tarihi, m.is_basi_tarihi, m.atanma_tarihi),
		       COALESCE(m.kira_bitis, m.ayrilma_tarihi),
		       COALESCE(m.endirekt_kalem_id::text, 'direkt:'||m.direkt_disiplin, ''), COALESCE(e.gunluk_ucret,0)::float8
		FROM project_machines m JOIN company_equipment e ON e.id=m.company_equipment_id
		WHERE m.project_id=$1 AND e.sahiplik='kiralik'
		ORDER BY m.ayrilma_tarihi IS NOT NULL, e.ad, m.atanma_tarihi`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []KiraSatiri{}
	for rows.Next() {
		var s KiraSatiri
		var bas time.Time
		var bit *time.Time
		var kartUcreti float64
		if err := rows.Scan(&s.AtamaID, &s.Ad, &s.Tip, &s.Plaka, &s.Tedarikci, &bas, &bit, &s.KalemID, &kartUcreti); err != nil {
			return nil, err
		}
		s.Baslangic = bas.Format(time.DateOnly)
		son := bugun
		if bit != nil {
			s.Bitis = bit.Format(time.DateOnly)
			if bit.Before(son) {
				son = *bit
			}
		}
		k := anlasma[s.AtamaID]
		if n := len(k); n > 0 {
			s.UcretTipi, s.Ucret, s.GecerliTarih = k[n-1].Tip, k[n-1].Ucret, k[n-1].Gecerli.Format(time.DateOnly)
		} else if kartUcreti > 0 {
			k = []kira{{bas, "gunluk", kartUcreti}}
			s.UcretTipi, s.Ucret = "gunluk", kartUcreti
		}
		s.Faturalar = faturalar[s.AtamaID]
		if s.Faturalar == nil {
			s.Faturalar = []KiraFaturasi{}
		}
		faturali, faturaToplam := []donem{}, 0.0
		for _, f := range s.Faturalar {
			b, _ := time.Parse(time.DateOnly, f.DonemBas)
			e, _ := time.Parse(time.DateOnly, f.DonemBit)
			faturali = append(faturali, donem{b, e})
			faturaToplam += f.Tutar
		}
		s.Toplam = math.Round((kiraTahakkuk(k, bas, son, faturali)+faturaToplam)*100) / 100
		list = append(list, s)
	}
	return list, rows.Err()
}

// Kiralar — kiralık makine listesi.
func (h *Handler) Kiralar(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	list, err := h.kiralar(r.Context(), pid, bugunUTC())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"makineler": list})
}

type kiraReq struct {
	KalemID      string   `json:"kalem_id"`
	Baslangic    string   `json:"baslangic"`
	Bitis        string   `json:"bitis"`
	Tip          string   `json:"tip"`
	Ucret        *float64 `json:"ucret"`
	GecerliTarih string   `json:"gecerli_tarih"`
}

func tarihMi(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// SaveKira — kalem, kira dönemi ve (verildiyse) anlaşma ücretini kaydeder.
func (h *Handler) SaveKira(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "atamaID")
	if !ok {
		return
	}
	var k kiraReq
	if !httpx.DecodeJSON(w, r, &k) {
		return
	}
	f := map[string]string{}
	kalem, disiplin, gecerli := GiderYeri(k.KalemID)
	if !gecerli {
		f["kalem_id"] = "geçersiz kalem"
	}
	if k.Baslangic != "" && !tarihMi(k.Baslangic) {
		f["baslangic"] = "geçerli bir tarih girin"
	}
	if k.Bitis != "" && !tarihMi(k.Bitis) {
		f["bitis"] = "geçerli bir tarih girin"
	}
	if len(f) == 0 && k.Baslangic != "" && k.Bitis != "" && k.Bitis < k.Baslangic {
		f["bitis"] = "bitiş tarihi başlangıçtan önce olamaz"
	}
	if k.Ucret != nil {
		if !(*k.Ucret >= 0) || *k.Ucret > 1e10 {
			f["ucret"] = "geçersiz tutar"
		}
		if k.Tip != "aylik" && k.Tip != "gunluk" {
			f["tip"] = "aylık ya da günlük seçin"
		}
		if !tarihMi(k.GecerliTarih) {
			f["gecerli_tarih"] = "geçerlilik tarihi girin"
		}
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	err := h.yaz(r.Context(), "makine_kiralari", id.String(), audit.ActionUpdate,
		map[string]interface{}{"kalem_id": k.KalemID, "tip": k.Tip, "ucret": k.Ucret, "bitis": k.Bitis},
		func(tx pgx.Tx) error {
			tag, err := tx.Exec(r.Context(), `
				UPDATE project_machines SET endirekt_kalem_id=$3, direkt_disiplin=$6,
				       kira_baslangic=NULLIF($4,'')::date, kira_bitis=NULLIF($5,'')::date
				WHERE id=$1 AND project_id=$2
				  AND ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM endirekt_kalemleri WHERE id=$3 AND project_id=$2))`,
				id, pid, kalem, k.Baslangic, k.Bitis, disiplin)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			if k.Ucret == nil {
				return nil
			}
			_, err = tx.Exec(r.Context(), `
				INSERT INTO makine_kiralari (atama_id, gecerli_tarih, tip, ucret, created_by)
				VALUES ($1,$2::date,$3,$4,$5)
				ON CONFLICT (atama_id, gecerli_tarih) DO UPDATE SET tip=EXCLUDED.tip, ucret=EXCLUDED.ucret`,
				id, k.GecerliTarih, k.Tip, *k.Ucret, uid)
			return err
		})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Makine ataması ya da kalem")
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

var errDonemCakisiyor = errors.New("fatura dönemi çakışıyor")

// CreateKiraFaturasi — kiralama faturası; dönemler çakışamaz (çift sayım olur).
func (h *Handler) CreateKiraFaturasi(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	atama, ok := parseID(w, r, "atamaID")
	if !ok {
		return
	}
	var g KiraFaturasi
	if !httpx.DecodeJSON(w, r, &g) {
		return
	}
	f := map[string]string{}
	if !tarihMi(g.DonemBas) {
		f["donem_bas"] = "dönem başlangıcı girin"
	}
	if !tarihMi(g.DonemBit) || g.DonemBit < g.DonemBas {
		f["donem_bit"] = "dönem sonu başlangıçtan önce olamaz"
	}
	if !(g.Tutar >= 0.01) || g.Tutar > 1e10 {
		f["tutar"] = "tutar sıfırdan büyük olmalı"
	}
	if g.OdemeTarihi != "" && !tarihMi(g.OdemeTarihi) {
		f["odeme_tarihi"] = "geçerli bir tarih girin"
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	id := uuid.New()
	err := h.yaz(r.Context(), "makine_kira_faturalari", id.String(), audit.ActionInsert,
		map[string]interface{}{"atama_id": atama, "tutar": g.Tutar, "donem_bas": g.DonemBas, "donem_bit": g.DonemBit},
		func(tx pgx.Tx) error {
			var ad string
			if err := tx.QueryRow(r.Context(), `
				SELECT e.ad FROM project_machines m JOIN company_equipment e ON e.id=m.company_equipment_id
				WHERE m.id=$1 AND m.project_id=$2 FOR UPDATE OF m`, atama, pid).Scan(&ad); err != nil {
				return err
			}
			var cakisan bool
			if err := tx.QueryRow(r.Context(), `
				SELECT EXISTS(SELECT 1 FROM makine_kira_faturalari
				WHERE atama_id=$1 AND donem_bas <= $3::date AND donem_bit >= $2::date)`,
				atama, g.DonemBas, g.DonemBit).Scan(&cakisan); err != nil {
				return err
			}
			if cakisan {
				return errDonemCakisiyor
			}
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO makine_kira_faturalari (id, atama_id, donem_bas, donem_bit, tutar, fatura_no, odeme_tarihi, created_by)
				VALUES ($1,$2,$3::date,$4::date,$5,$6,NULLIF($7,'')::date,$8)`,
				id, atama, g.DonemBas, g.DonemBit, g.Tutar, strings.TrimSpace(g.FaturaNo), g.OdemeTarihi, uid); err != nil {
				return err
			}
			if g.OdemeTarihi == "" {
				return nil
			}
			_, err := tx.Exec(r.Context(), `
				INSERT INTO cash_events (project_id, direction, source_entity, source_id, description, amount, event_date, created_by)
				VALUES ($1,'out',$2,$3,$4,$5,$6::date,$7)`,
				pid, kiraKaynak, id, "Makine kirası — "+ad, g.Tutar, g.OdemeTarihi, uid)
			return err
		})
	switch {
	case errors.Is(err, errDonemCakisiyor):
		httpx.ValidationFailed(w, r, map[string]string{"donem_bas": "bu dönemi kapsayan bir fatura zaten var"})
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Makine ataması")
	case err != nil:
		httpx.Internal(w, r)
	default:
		httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
	}
}

// DeleteKiraFaturasi — faturayı siler (nakit satırını tetikleyici siler).
func (h *Handler) DeleteKiraFaturasi(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "faturaID")
	if !ok {
		return
	}
	err := h.yaz(r.Context(), "makine_kira_faturalari", id.String(), audit.ActionDelete, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `
			DELETE FROM makine_kira_faturalari f USING project_machines m
			WHERE f.id=$1 AND m.id=f.atama_id AND m.project_id=$2`, id, pid)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Fatura")
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
