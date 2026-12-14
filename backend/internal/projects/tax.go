package projects

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

// VergiBilgisi — proje tanımındaki KDV / Stopaj / Damga Vergisi oranları ve
// muafiyetleri. Tek kaynak Ana Sözleşme kaydıdır (project_main_contracts);
// İdari Hakediş varsayılan oranlarını oradan okur.
type VergiBilgisi struct {
	KdvPct           float64 `json:"kdv_pct"`
	StopajPct        float64 `json:"stopaj_pct"`
	DamgaPct         float64 `json:"damga_pct"`
	KdvMuaf          bool    `json:"kdv_muaf"`
	StopajMuaf       bool    `json:"stopaj_muaf"`
	DamgaMuaf        bool    `json:"damga_muaf"`
	MuafiyetAciklama string  `json:"muafiyet_aciklama"`
}

// Normalize — muaf olan verginin oranını sıfırlar ve alanları doğrular.
// Boş map = geçerli.
func (v *VergiBilgisi) Normalize() map[string]string {
	if v.KdvMuaf {
		v.KdvPct = 0
	}
	if v.StopajMuaf {
		v.StopajPct = 0
	}
	if v.DamgaMuaf {
		v.DamgaPct = 0
	}
	v.MuafiyetAciklama = strings.TrimSpace(v.MuafiyetAciklama)
	if !v.KdvMuaf && !v.StopajMuaf && !v.DamgaMuaf {
		v.MuafiyetAciklama = ""
	}
	f := map[string]string{}
	for k, p := range map[string]float64{"kdv_pct": v.KdvPct, "stopaj_pct": v.StopajPct, "damga_pct": v.DamgaPct} {
		if p < 0 || p > 100 {
			f[k] = "0–100 aralığında olmalı"
		}
	}
	if utf8.RuneCountInString(v.MuafiyetAciklama) > 500 {
		f["muafiyet_aciklama"] = "en fazla 500 karakter"
	}
	return f
}

// saveTaxInfo — yalnızca vergi alanlarını yazar; Ana Sözleşme yoksa minimal
// bir satır açar (diğer alanlar varsayılanında kalır).
func saveTaxInfo(ctx context.Context, tx pgx.Tx, pid uuid.UUID, v VergiBilgisi, currency string, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO project_main_contracts (project_id, sozlesme_para_birimi,
			kdv_pct, stopaj_pct, damga_pct, kdv_muaf, stopaj_muaf, damga_muaf, muafiyet_aciklama,
			created_by, updated_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)
		ON CONFLICT (project_id) DO UPDATE SET
			kdv_pct = EXCLUDED.kdv_pct, stopaj_pct = EXCLUDED.stopaj_pct, damga_pct = EXCLUDED.damga_pct,
			kdv_muaf = EXCLUDED.kdv_muaf, stopaj_muaf = EXCLUDED.stopaj_muaf, damga_muaf = EXCLUDED.damga_muaf,
			muafiyet_aciklama = EXCLUDED.muafiyet_aciklama,
			updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		pid, currency, v.KdvPct, v.StopajPct, v.DamgaPct, v.KdvMuaf, v.StopajMuaf, v.DamgaMuaf,
		v.MuafiyetAciklama, uid)
	return err
}

// PutTaxInfo — PUT /projects/{projectID}/tax-info (contracts.edit_main).
func (h *Handler) PutTaxInfo(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	var v VergiBilgisi
	if !httpx.DecodeJSON(w, r, &v) {
		return
	}
	if fields := v.Normalize(); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	var currency string
	if err := tx.QueryRow(r.Context(),
		`SELECT currency FROM projects WHERE id=$1 AND deleted_at IS NULL`, pid).Scan(&currency); err != nil {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	if err := saveTaxInfo(r.Context(), tx, pid, v, currency, uid); err != nil {
		h.log.Error("vergi bilgisi kaydı", "err", err)
		httpx.Internal(w, r)
		return
	}
	m := audit.MetaFrom(r.Context())
	if err := h.rec.RecordTx(r.Context(), tx, audit.Entry{
		ActorID: m.ActorID, Entity: "projects", EntityID: pid.String(), Action: audit.ActionUpdate,
		After: map[string]interface{}{"vergi": v},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"vergi": v})
}
