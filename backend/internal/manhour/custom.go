package manhour

// Kullanıcının kendi normları (source='kullanici') ve poz analizi araması.
// Yüklenmiş firma verisi ile hazır kütüphane buradan değiştirilemez.

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

type normReq struct {
	Kategori string  `json:"kategori"`
	Imalat   string  `json:"imalat_aciklamasi"`
	Birim    string  `json:"birim"`
	AdamSaat float64 `json:"ortalama_adam_saat"`
	PozNo    string  `json:"poz_no"`
}

func readNorm(w http.ResponseWriter, r *http.Request) (normReq, bool) {
	var req normReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"body": "istek çözümlenemedi"})
		return req, false
	}
	if errs := req.check(); len(errs) > 0 {
		httpx.ValidationFailed(w, r, errs)
		return req, false
	}
	return req, true
}

// check — alanları kırpar, varsayılanı uygular ve hataları döner. Keşif
// tanımları uzun olabildiği için ad sınırı 2000 bayttır.
func (req *normReq) check() map[string]string {
	req.Kategori = strings.TrimSpace(req.Kategori)
	req.Imalat = strings.TrimSpace(req.Imalat)
	req.Birim = strings.TrimSpace(req.Birim)
	req.PozNo = strings.TrimSpace(req.PozNo)
	if req.Kategori == "" {
		req.Kategori = "KENDİ NORMLARIM"
	}
	errs := map[string]string{}
	if req.Imalat == "" || len(req.Imalat) > 2000 {
		errs["imalat_aciklamasi"] = "imalat açıklaması zorunlu (en çok 2000 karakter)"
	}
	if req.Birim == "" || len(req.Birim) > 20 {
		errs["birim"] = "birim zorunlu"
	}
	if !(req.AdamSaat > 0 && req.AdamSaat <= 100000) {
		errs["ortalama_adam_saat"] = "birim adam-saat sıfırdan büyük olmalı"
	}
	return errs
}

// POST /manhour/norms
func (h *Handler) CreateNorm(w http.ResponseWriter, r *http.Request) {
	req, ok := readNorm(w, r)
	if !ok {
		return
	}
	var createdBy *uuid.UUID
	if uid, ok := auth.UserIDFrom(r.Context()); ok {
		createdBy = &uid
	}
	var id uuid.UUID
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO manhour_norms (kategori, imalat_aciklamasi, birim, ortalama_adam_saat, sort_order, source, poz_no, created_by)
		VALUES ($1,$2,$3,$4,0,'kullanici',NULLIF($5,''),$6) RETURNING id`,
		req.Kategori, req.Imalat, req.Birim, req.AdamSaat, req.PozNo, createdBy).Scan(&id)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

// PUT /manhour/norms/{id}
func (h *Handler) UpdateNorm(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"id": "geçersiz"})
		return
	}
	req, ok := readNorm(w, r)
	if !ok {
		return
	}
	tag, err := h.db.Exec(r.Context(), `
		UPDATE manhour_norms SET kategori=$2, imalat_aciklamasi=$3, birim=$4, ortalama_adam_saat=$5, poz_no=NULLIF($6,'')
		WHERE id=$1 AND source='kullanici'`, id, req.Kategori, req.Imalat, req.Birim, req.AdamSaat, req.PozNo)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "kendi normlarınız arasında böyle bir kayıt yok", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id})
}

// DELETE /manhour/norms/{id}
func (h *Handler) DeleteNorm(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"id": "geçersiz"})
		return
	}
	tag, err := h.db.Exec(r.Context(), `DELETE FROM manhour_norms WHERE id=$1 AND source='kullanici'`, id)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "kendi normlarınız arasında böyle bir kayıt yok", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type PozNorm struct {
	PozNo    string  `json:"poz_no"`
	Tanim    string  `json:"tanim"`
	Birim    string  `json:"birim"`
	AdamSaat float64 `json:"adam_saat"`
}

// GET /manhour/poz-norms?q= — poz numarası ya da tanımda arar (en çok 100).
func (h *Handler) SearchPozNorms(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
	rows, err := h.db.Query(r.Context(), `
		SELECT poz_no, tanim, birim, adam_saat::float8, count(*) OVER ()
		FROM manhour_poz_norms WHERE poz_no ILIKE $1 OR tanim ILIKE $1
		ORDER BY poz_no LIMIT 100`, like)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	out := []PozNorm{}
	total := 0
	for rows.Next() {
		var p PozNorm
		if err := rows.Scan(&p.PozNo, &p.Tanim, &p.Birim, &p.AdamSaat, &total); err != nil {
			httpx.Internal(w, r)
			return
		}
		out = append(out, p)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}
