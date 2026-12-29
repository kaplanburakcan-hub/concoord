package manhour

// Kendi normlarının Excel'den toplu yüklenmesi. Dosya tarayıcıda okunur,
// buraya satır listesi gelir. Aynı kategori + poz + ad + birim güncellenir.

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

const maxBulk = 5000

// POST /manhour/norms/bulk
func (h *Handler) BulkNorms(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []normReq `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"body": "istek çözümlenemedi"})
		return
	}
	if len(req.Items) == 0 || len(req.Items) > maxBulk {
		httpx.ValidationFailed(w, r, map[string]string{"items": fmt.Sprintf("1–%d satır olmalı", maxBulk)})
		return
	}
	for i := range req.Items {
		if errs := req.Items[i].check(); len(errs) > 0 {
			for _, msg := range errs {
				httpx.ValidationFailed(w, r, map[string]string{"items": fmt.Sprintf("%d. norm: %s", i+1, msg)})
				return
			}
		}
	}
	var createdBy *uuid.UUID
	if uid, ok := auth.UserIDFrom(r.Context()); ok {
		createdBy = &uid
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx)
	added, updated := 0, 0
	for _, n := range req.Items {
		tag, err := tx.Exec(ctx, `
			UPDATE manhour_norms SET ortalama_adam_saat=$5
			WHERE source='kullanici' AND kategori=$1 AND imalat_aciklamasi=$2 AND birim=$3
			  AND COALESCE(poz_no,'')=$4`, n.Kategori, n.Imalat, n.Birim, n.PozNo, n.AdamSaat)
		if err != nil {
			httpx.Internal(w, r)
			return
		}
		if tag.RowsAffected() > 0 {
			updated++
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO manhour_norms (kategori, imalat_aciklamasi, birim, ortalama_adam_saat, sort_order, source, poz_no, created_by)
			VALUES ($1,$2,$3,$4,0,'kullanici',NULLIF($5,''),$6)`,
			n.Kategori, n.Imalat, n.Birim, n.AdamSaat, n.PozNo, createdBy); err != nil {
			httpx.Internal(w, r)
			return
		}
		added++
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"added": added, "updated": updated})
}
