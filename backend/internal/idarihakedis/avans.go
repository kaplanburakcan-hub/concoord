package idarihakedis

// İdareden alınan avanslar. Burada yalnız avans kaydı ve tahsilatı tutulur;
// geri alınması hakedişlerin AVANS kesinti satırıyla yapılır (kalan bakiye =
// Σavans − Σ hakedişlerdeki AVANS kesintisi, ekranda hesaplanır).

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/httpx"
	kesinkabul "github.com/ipks/ipks/backend/internal/validate"
)

type Avans struct {
	ID                string  `json:"id"`
	AvansNo           int     `json:"avans_no"`
	Aciklama          string  `json:"aciklama"`
	AvansTarihi       *string `json:"avans_tarihi,omitempty"`
	Tutar             float64 `json:"tutar"`
	KdvPct            float64 `json:"kdv_pct"`
	StopajPct         float64 `json:"stopaj_pct"`
	NetTutar          float64 `json:"net_tutar"`
	KesintiSekli      string  `json:"kesinti_sekli"`
	KesintiOrani      float64 `json:"kesinti_orani"`
	TaksitSayisi      int     `json:"taksit_sayisi"`
	TaksitTutari      float64 `json:"taksit_tutari"`
	KesintiAciklamasi string  `json:"kesinti_aciklamasi"`
	FaturaNo          string  `json:"fatura_no"`
	GelenOdemeTarihi  *string `json:"gelen_odeme_tarihi,omitempty"`
	RowVersion        int     `json:"row_version"`
}

type avansBody struct {
	Avans
	AvansTarihi      string `json:"avans_tarihi"`
	GelenOdemeTarihi string `json:"gelen_odeme_tarihi"`
}

// avansNet — tahsil edilecek tutar: ana para + KDV − stopaj.
func avansNet(tutar, kdvPct, stopajPct float64) float64 {
	return round2(tutar + round2(tutar*kdvPct/100) - round2(tutar*stopajPct/100))
}

// validateAvans — alanları denetler ve seçilen kesinti şekline ait olmayanları sıfırlar.
func validateAvans(a *avansBody) map[string]string {
	f := map[string]string{}
	if a.AvansNo <= 0 {
		f["avans_no"] = "0'dan büyük olmalı"
	}
	if a.Tutar <= 0 {
		f["tutar"] = "0'dan büyük olmalı"
	}
	if a.KdvPct < 0 || a.KdvPct > 100 {
		f["kdv_pct"] = "0–100 aralığında olmalı"
	}
	if a.StopajPct < 0 || a.StopajPct > 100 {
		f["stopaj_pct"] = "0–100 aralığında olmalı"
	}
	for k, v := range map[string]string{"avans_tarihi": a.AvansTarihi, "gelen_odeme_tarihi": a.GelenOdemeTarihi} {
		if v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				f[k] = "geçerli bir tarih (YYYY-MM-DD) girin"
			}
		}
	}
	oran, taksit, sabit := a.KesintiOrani, a.TaksitSayisi, a.TaksitTutari
	a.KesintiOrani, a.TaksitSayisi, a.TaksitTutari = 0, 0, 0
	a.KesintiAciklamasi = strings.TrimSpace(a.KesintiAciklamasi)
	switch a.KesintiSekli {
	case "oran":
		if oran <= 0 || oran > 100 {
			f["kesinti_orani"] = "0'dan büyük, en çok 100 olmalı"
		}
		a.KesintiOrani = oran
	case "taksit":
		if taksit <= 0 || taksit > 600 {
			f["taksit_sayisi"] = "1–600 arasında olmalı"
		}
		a.TaksitSayisi = taksit
	case "sabit":
		if sabit <= 0 {
			f["taksit_tutari"] = "0'dan büyük olmalı"
		}
		a.TaksitTutari = sabit
	case "tek", "diger":
	default:
		f["kesinti_sekli"] = "kesinti şekli seçin"
	}
	return f
}

const avansCols = `id::text, avans_no, aciklama, to_char(avans_tarihi,'YYYY-MM-DD'),
	tutar::float8, kdv_pct::float8, stopaj_pct::float8, net_tutar::float8, kesinti_sekli,
	COALESCE(kesinti_orani,0)::float8, COALESCE(taksit_sayisi,0), COALESCE(taksit_tutari,0)::float8,
	COALESCE(kesinti_aciklamasi,''), COALESCE(fatura_no,''),
	to_char(gelen_odeme_tarihi,'YYYY-MM-DD'), row_version`

func (h *Handler) ListAvans(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT `+avansCols+`
		FROM idari_avanslar WHERE project_id=$1 AND deleted_at IS NULL ORDER BY avans_no`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	out := []Avans{}
	for rows.Next() {
		var a Avans
		if err := rows.Scan(&a.ID, &a.AvansNo, &a.Aciklama, &a.AvansTarihi, &a.Tutar, &a.KdvPct,
			&a.StopajPct, &a.NetTutar, &a.KesintiSekli, &a.KesintiOrani, &a.TaksitSayisi,
			&a.TaksitTutari, &a.KesintiAciklamasi, &a.FaturaNo, &a.GelenOdemeTarihi, &a.RowVersion); err != nil {
			httpx.Internal(w, r)
			return
		}
		out = append(out, a)
	}
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"avanslar": out})
}

// SaveAvans — POST yeni kayıt, PATCH güncelleme ({id} varsa).
func (h *Handler) SaveAvans(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	var req avansBody
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	update := r.Method == http.MethodPatch
	id := ""
	if update {
		parsed, ok := parseID(w, r, "id")
		if !ok {
			return
		}
		id = parsed.String()
		// Avans no kimlik alanıdır; güncellemede değişmez.
		req.AvansNo = 1
	}
	if f := validateAvans(&req); len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	if req.AvansTarihi != "" {
		t, _ := time.Parse("2006-01-02", req.AvansTarihi)
		errs, err := kesinkabul.NotAfterKesinKabul(r.Context(), h.pool, pid, t, "avans_tarihi")
		if err != nil {
			httpx.Internal(w, r)
			return
		}
		if len(errs) > 0 {
			httpx.ValidationFailed(w, r, errs)
			return
		}
	}
	aciklama := strings.TrimSpace(req.Aciklama)
	if aciklama == "" {
		aciklama = "Avans"
		if !update {
			aciklama = fmt.Sprintf("Avans No %d", req.AvansNo)
		}
	}
	net := avansNet(req.Tutar, req.KdvPct, req.StopajPct)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	args := []any{pid, aciklama, req.AvansTarihi, req.Tutar, req.KdvPct, req.StopajPct, net,
		req.KesintiSekli, req.KesintiOrani, req.TaksitSayisi, req.TaksitTutari,
		req.KesintiAciklamasi, strings.TrimSpace(req.FaturaNo), req.GelenOdemeTarihi}
	if err := avansKilidi(r.Context(), tx, pid); err != nil {
		httpx.Internal(w, r)
		return
	}
	if update {
		// Avans tutarı, hakedişlerde kesilmiş toplamın altına indirilemez.
		aid := uuid.MustParse(id)
		diger, kesilen, err := avansToplamlari(r.Context(), tx, pid, aid, uuid.Nil)
		if err != nil {
			httpx.Internal(w, r)
			return
		}
		var eski float64
		err = tx.QueryRow(r.Context(), `SELECT tutar::float8 FROM idari_avanslar
			WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL`, aid, pid).Scan(&eski)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			httpx.Internal(w, r)
			return
		}
		if req.Tutar < eski && diger+req.Tutar+kurusPayi < kesilen {
			httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, fmt.Sprintf(
				"Hakedişlerde %s TL avans kesildi; bu avans en az %s TL olmalı.", tl(kesilen), tl(kesilen-diger)), nil)
			return
		}
		ct, err := tx.Exec(r.Context(), `
			UPDATE idari_avanslar SET aciklama=$2, avans_tarihi=NULLIF($3,'')::date, tutar=$4,
				kdv_pct=$5, stopaj_pct=$6, net_tutar=$7, kesinti_sekli=$8, kesinti_orani=NULLIF($9::numeric,0),
				taksit_sayisi=NULLIF($10::int,0), taksit_tutari=NULLIF($11::numeric,0),
				kesinti_aciklamasi=NULLIF($12,''), fatura_no=NULLIF($13,''),
				gelen_odeme_tarihi=NULLIF($14,'')::date, updated_at=now(), row_version=row_version+1
			WHERE project_id=$1 AND id=$15 AND deleted_at IS NULL AND row_version=$16`,
			append(args, id, req.RowVersion)...)
		if err != nil {
			httpx.Internal(w, r)
			return
		}
		if ct.RowsAffected() == 0 {
			httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
				"Kayıt bulunamadı ya da başka biri tarafından güncellenmiş (sayfayı yenileyin).", nil)
			return
		}
	} else {
		err := tx.QueryRow(r.Context(), `
			INSERT INTO idari_avanslar (project_id, aciklama, avans_tarihi, tutar, kdv_pct, stopaj_pct,
				net_tutar, kesinti_sekli, kesinti_orani, taksit_sayisi, taksit_tutari,
				kesinti_aciklamasi, fatura_no, gelen_odeme_tarihi, avans_no, created_by)
			VALUES ($1,$2,NULLIF($3,'')::date,$4,$5,$6,$7,$8,NULLIF($9::numeric,0),NULLIF($10::int,0),
				NULLIF($11::numeric,0),NULLIF($12,''),NULLIF($13,''),NULLIF($14,'')::date,$15,$16)
			RETURNING id::text`, append(args, req.AvansNo, uid)...).Scan(&id)
		if err != nil {
			if isUniqueViolation(err) {
				httpx.ValidationFailed(w, r, map[string]string{"avans_no": "bu avans no zaten kullanılıyor"})
				return
			}
			httpx.Internal(w, r)
			return
		}
	}
	// Nakit akışı satırı: her zaman sil, tahsil tarihi doluysa yeniden yaz.
	if _, err := tx.Exec(r.Context(),
		`DELETE FROM cash_events WHERE source_entity='idari_avans' AND source_id=$1`, id); err != nil {
		httpx.Internal(w, r)
		return
	}
	if req.GelenOdemeTarihi != "" {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO cash_events (project_id, direction, source_entity, source_id, description, amount, event_date, created_by)
			VALUES ($1,'in','idari_avans',$2,$3,$4,$5::date,$6)`,
			pid, id, "İdari Avans — "+aciklama, net, req.GelenOdemeTarihi, uid); err != nil {
			httpx.Internal(w, r)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	status := http.StatusCreated
	if update {
		status = http.StatusOK
	}
	httpx.JSON(w, status, map[string]string{"id": id})
}

func (h *Handler) DeleteAvans(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	if err := avansKilidi(r.Context(), tx, pid); err != nil {
		httpx.Internal(w, r)
		return
	}
	var got string
	err = tx.QueryRow(r.Context(), `UPDATE idari_avanslar SET deleted_at=now()
		WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL RETURNING id::text`, id, pid).Scan(&got)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Kayıt bulunamadı.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	// Kalan avanslar, hakedişlerde kesilmiş toplamı karşılamalı.
	avansTop, kesilen, err := avansToplamlari(r.Context(), tx, pid, uuid.Nil, uuid.Nil)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if kesilen > avansTop+kurusPayi {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, fmt.Sprintf(
			"Silinemiyor: hakedişlerde %s TL avans kesildi, kalan avanslar %s TL. Önce hakedişlerdeki mahsubu düzeltin.",
			tl(kesilen), tl(avansTop)), nil)
		return
	}
	if _, err := tx.Exec(r.Context(),
		`DELETE FROM cash_events WHERE source_entity='idari_avans' AND source_id=$1`, id); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
