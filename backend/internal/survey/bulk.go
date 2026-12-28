package survey

// Toplu silme — "Tümünü sil" ucu ve içe aktarmanın "mevcutları değiştir" modu.

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

// deleteUnassigned — projenin taşerona ATANMAMIŞ tüm keşif kalemlerini siler.
// Atanmış kalemler (work_item_id dolu) hakediş pozuna bağlı olduğu için korunur.
// Silinen satırlar geri getirilebilsin diye audit kaydına yazılır; aynı tx
// içinde çalışır, kayıt yazılamazsa silme de geri alınır.
func (h *Handler) deleteUnassigned(ctx context.Context, tx pgx.Tx, r *http.Request, pid uuid.UUID) (deleted, kept int, err error) {
	rows, err := tx.Query(ctx, `
		DELETE FROM project_survey_items psi
		WHERE psi.project_id=$1 AND psi.work_item_id IS NULL
		  AND NOT EXISTS (SELECT 1 FROM survey_assignments a WHERE a.survey_item_id=psi.id)
		RETURNING to_jsonb(psi)`, pid)
	if err != nil {
		return 0, 0, err
	}
	before, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
	if err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM project_survey_items WHERE project_id=$1`, pid,
	).Scan(&kept); err != nil {
		return 0, 0, err
	}
	if len(before) == 0 {
		return 0, kept, nil
	}

	var actor string
	if uid, ok := auth.UserIDFrom(r.Context()); ok {
		actor = uid.String()
	}
	meta := audit.MetaFrom(r.Context())
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: actor, Entity: "project_survey_items", EntityID: pid.String(), Action: audit.ActionDelete,
		Before: before, IP: meta.IP, ReqID: meta.ReqID,
	}); err != nil {
		return 0, 0, err
	}
	return len(before), kept, nil
}

// DeleteAll — projenin keşfini topluca temizler.
func (h *Handler) DeleteAll(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	deleted, kept, err := h.deleteUnassigned(r.Context(), tx, r, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": deleted, "kept": kept})
}
