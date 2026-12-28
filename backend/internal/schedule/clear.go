package schedule

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/httpx"
)

// clearSchedule — projenin tüm iş programı kalemlerini yumuşak siler.
// Dondurulmuş revizyonlar (baseline snapshot) etkilenmez.
func clearSchedule(ctx context.Context, tx pgx.Tx, projectID uuid.UUID) (int64, error) {
	tag, err := tx.Exec(ctx,
		`UPDATE schedule_items SET deleted_at=now() WHERE project_id=$1 AND program_type=$2 AND deleted_at IS NULL`, projectID, programOf(ctx))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeleteSchedule — iş programını tek işlemde siler; tek audit kaydı yazar.
func (h *Handler) DeleteSchedule(ctx context.Context, projectID, actorID uuid.UUID) (int64, error) {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	n, err := clearSchedule(ctx, tx, projectID)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, ErrNotFound
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: actorID.String(), Entity: "schedule_items", EntityID: projectID.String(), Action: audit.ActionDelete,
		After: map[string]any{"toplu_silme": true, "kalem_sayisi": n, "program": programOf(ctx)},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		return 0, err
	}
	return n, tx.Commit(ctx)
}

// DELETE /projects/{projectID}/schedule
func (h *Handler) DeleteScheduleHTTP(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	n, err := h.DeleteSchedule(r.Context(), pid, uid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": n})
}
