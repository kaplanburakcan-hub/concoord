// Package guarantees — Teminat Mektupları: idareye verilen banka teminat
// mektuplarının proje bazlı takibi (Avans, Kesin, Kesin-Fiyat Farkı).
// Onay süreci yok; kayıt doğrudan girilir. PDF'ler bu pakette tutulmaz,
// polimorfik documents motorunda entity_type="teminat_mektubu" ile
// saklanır (frontend yükler ve görüntüler).
package guarantees

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

var validTurler = map[string]bool{"avans": true, "kesin": true, "fiyat_farki": true}
var validDurumlar = map[string]bool{
	"aktif": true, "iade_edildi": true, "nakde_cevrildi": true, "iptal": true,
}

type Letter struct {
	ID            uuid.UUID `json:"id"`
	ProjectID     uuid.UUID `json:"project_id"`
	Tur           string    `json:"tur"`
	Banka         string    `json:"banka"`
	MektupNo      string    `json:"mektup_no"`
	Tutar         *float64  `json:"tutar,omitempty"`
	ParaBirimi    string    `json:"para_birimi"`
	VerilisTarihi *string   `json:"verilis_tarihi,omitempty"`
	VadeTarihi    *string   `json:"vade_tarihi,omitempty"`
	Durum         string    `json:"durum"`
	IadeTarihi    *string   `json:"iade_tarihi,omitempty"`
	Aciklama      string    `json:"aciklama"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	RowVersion    int       `json:"row_version"`
}

const listCols = `
	t.id, t.project_id, t.tur, t.banka, t.mektup_no,
	t.tutar::float8, t.para_birimi,
	to_char(t.verilis_tarihi,'YYYY-MM-DD'), to_char(t.vade_tarihi,'YYYY-MM-DD'),
	t.durum, to_char(t.iade_tarihi,'YYYY-MM-DD'), COALESCE(t.aciklama,''),
	COALESCE(u.full_name,''), t.created_at, t.row_version`

func scanRow(row pgx.Row, t *Letter) error {
	return row.Scan(&t.ID, &t.ProjectID, &t.Tur, &t.Banka, &t.MektupNo,
		&t.Tutar, &t.ParaBirimi,
		&t.VerilisTarihi, &t.VadeTarihi,
		&t.Durum, &t.IadeTarihi, &t.Aciklama,
		&t.CreatedByName, &t.CreatedAt, &t.RowVersion)
}

func parseID(w http.ResponseWriter, r *http.Request, key string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz ID.", nil)
		return uuid.Nil, false
	}
	return id, true
}

func requireUser(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	uid, ok := auth.UserIDFrom(r.Context())
	if !ok {
		httpx.Error(w, r, http.StatusUnauthorized, httpx.CodeUnauthorized, "Kimlik doğrulama gerekli.", nil)
		return uuid.Nil, false
	}
	return uid, true
}

// ── List ─────────────────────────────────────────────────────────────────

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT `+listCols+`
		FROM teminat_mektuplari t
		LEFT JOIN users u ON u.id = t.created_by
		WHERE t.project_id=$1 AND t.deleted_at IS NULL
		ORDER BY t.vade_tarihi ASC NULLS LAST, t.created_at DESC`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	out := []Letter{}
	for rows.Next() {
		var t Letter
		if err := scanRow(rows, &t); err != nil {
			httpx.Internal(w, r)
			return
		}
		out = append(out, t)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"letters": out})
}

// ── Create / Update gövdesi ───────────────────────────────────────────────

type reqBody struct {
	Tur           string   `json:"tur"`
	Banka         string   `json:"banka"`
	MektupNo      string   `json:"mektup_no"`
	Tutar         *float64 `json:"tutar"`
	ParaBirimi    string   `json:"para_birimi"`
	VerilisTarihi *string  `json:"verilis_tarihi"`
	VadeTarihi    *string  `json:"vade_tarihi"`
	Durum         string   `json:"durum"`
	IadeTarihi    *string  `json:"iade_tarihi"`
	Aciklama      string   `json:"aciklama"`
	RowVersion    int      `json:"row_version"`
}

func validate(b reqBody) map[string]string {
	f := map[string]string{}
	if !validTurler[b.Tur] {
		f["tur"] = "Geçerli bir teminat türü seçin."
	}
	if strings.TrimSpace(b.Banka) == "" {
		f["banka"] = "Banka zorunlu."
	}
	if strings.TrimSpace(b.MektupNo) == "" {
		f["mektup_no"] = "Mektup no zorunlu."
	}
	if b.Durum != "" && !validDurumlar[b.Durum] {
		f["durum"] = "Geçerli bir durum seçin."
	}
	for key, s := range map[string]*string{
		"verilis_tarihi": b.VerilisTarihi, "vade_tarihi": b.VadeTarihi, "iade_tarihi": b.IadeTarihi,
	} {
		if v := strDeref(s); v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				f[key] = "Geçerli bir tarih girin."
			}
		}
	}
	if b.Tutar != nil && *b.Tutar < 0 {
		f["tutar"] = "0 veya daha büyük olmalı."
	}
	return f
}

// ── Create ───────────────────────────────────────────────────────────────

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	var body reqBody
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	if f := validate(body); len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	durum := body.Durum
	if durum == "" {
		durum = "aktif"
	}

	var id uuid.UUID
	if err := h.pool.QueryRow(r.Context(), `
		INSERT INTO teminat_mektuplari
			(project_id, tur, banka, mektup_no, tutar, para_birimi,
			 verilis_tarihi, vade_tarihi, durum, iade_tarihi, aciklama, created_by)
		VALUES ($1,$2,$3,$4,$5, COALESCE(NULLIF($6,''),'TRY'),
		        NULLIF($7,'')::date, NULLIF($8,'')::date, $9, NULLIF($10,'')::date, $11, $12)
		RETURNING id`,
		pid, body.Tur, strings.TrimSpace(body.Banka), strings.TrimSpace(body.MektupNo),
		body.Tutar, body.ParaBirimi,
		strDeref(body.VerilisTarihi), strDeref(body.VadeTarihi),
		durum, strDeref(body.IadeTarihi), body.Aciklama, uid,
	).Scan(&id); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

// ── Update ───────────────────────────────────────────────────────────────

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var body reqBody
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	if f := validate(body); len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	durum := body.Durum
	if durum == "" {
		durum = "aktif"
	}

	ct, err := h.pool.Exec(r.Context(), `
		UPDATE teminat_mektuplari SET
			tur=$3, banka=$4, mektup_no=$5, tutar=$6,
			para_birimi=COALESCE(NULLIF($7,''),'TRY'),
			verilis_tarihi=NULLIF($8,'')::date, vade_tarihi=NULLIF($9,'')::date,
			durum=$10, iade_tarihi=NULLIF($11,'')::date, aciklama=$12,
			updated_at=now(), row_version=row_version+1
		WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL AND row_version=$13`,
		id, pid, body.Tur, strings.TrimSpace(body.Banka), strings.TrimSpace(body.MektupNo), body.Tutar,
		body.ParaBirimi, strDeref(body.VerilisTarihi), strDeref(body.VadeTarihi),
		durum, strDeref(body.IadeTarihi), body.Aciklama, body.RowVersion)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if ct.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Kayıt bulunamadı ya da başka biri tarafından güncellenmiş (sayfayı yenileyin).", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// ── Delete (soft) ────────────────────────────────────────────────────────

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	ct, err := h.pool.Exec(r.Context(), `
		UPDATE teminat_mektuplari SET deleted_at=now()
		WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL`, id, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if ct.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Kayıt bulunamadı.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func strDeref(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
