package budget

// Bütçe taslakları: onaydan önce birden çok maliyet senaryosu saklanır ve
// sözleşme bedeliyle karşılaştırılır. Onay, taslağın bütçe revizyonu olarak
// kaydedilmesidir (Save).

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

const maxDrafts = 20

type draftDTO struct {
	ID        string    `json:"id"`
	DraftNo   int       `json:"draft_no"`
	Name      string    `json:"name"`
	UpdatedAt time.Time `json:"updated_at"`
	Lines     []Line    `json:"lines"`
	Summary   Summary   `json:"summary"`

	ItemPrices map[string]float64 `json:"item_prices"`
}

// Drafts — taslaklar ve karşılaştırma için sözleşme bedeli.
func (h *Handler) Drafts(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseProjectID(w, r)
	if !ok {
		return
	}
	var amount *float64
	var currency string
	err := h.pool.QueryRow(r.Context(),
		`SELECT contract_amount::float8, COALESCE(currency,'TRY') FROM projects WHERE id=$1 AND deleted_at IS NULL`,
		pid).Scan(&amount, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT id::text, draft_no, name, updated_at, lines, item_prices
		FROM project_budget_drafts WHERE project_id=$1 ORDER BY draft_no`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	list := []draftDTO{}
	for rows.Next() {
		var d draftDTO
		if err := rows.Scan(&d.ID, &d.DraftNo, &d.Name, &d.UpdatedAt, &d.Lines, &d.ItemPrices); err != nil {
			httpx.Internal(w, r)
			return
		}
		bedel := amount
		if currency != "TRY" {
			bedel = nil
		}
		d.Summary = ComputeWithContract(d.Lines, bedel)
		list = append(list, d)
	}
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"drafts": list, "contract_amount": amount, "currency": currency})
}

type draftReq struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Lines []Line `json:"lines"`

	ItemPrices map[string]float64 `json:"item_prices"`
}

// SaveDraft — yeni taslak açar ya da var olanı (id) günceller.
func (h *Handler) SaveDraft(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseProjectID(w, r)
	if !ok {
		return
	}
	var req draftReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	errs := Validate(req.Lines)
	checkItemPrices(req.ItemPrices, errs)
	if len([]rune(req.Name)) > 100 {
		errs["name"] = "ad en fazla 100 karakter"
	}
	var id uuid.UUID
	if req.ID != "" {
		var err error
		if id, err = uuid.Parse(req.ID); err != nil {
			errs["id"] = "geçersiz kimlik"
		}
	}
	if len(errs) > 0 {
		httpx.ValidationFailed(w, r, errs)
		return
	}
	bedel, err := h.contractAmount(r, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	ComputeWithContract(req.Lines, bedel) // yüzde, üst kalem ve kar tutarlarını yerine yazar

	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// Proje satırı kilitlenir: aynı anda iki taslak aynı numarayı almasın.
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND deleted_at IS NULL FOR UPDATE)`, pid).Scan(&exists); err != nil {
		httpx.Internal(w, r)
		return
	}
	if !exists {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	var no int
	action := audit.ActionUpdate
	if req.ID == "" {
		action = audit.ActionInsert
		var count int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(draft_no),0)+1, COUNT(*) FROM project_budget_drafts WHERE project_id=$1`,
			pid).Scan(&no, &count); err != nil {
			httpx.Internal(w, r)
			return
		}
		if count >= maxDrafts {
			httpx.ValidationFailed(w, r, map[string]string{"name": "en fazla 20 taslak; eskilerden birini silin"})
			return
		}
		if req.Name == "" {
			req.Name = "Bütçe Taslağı " + strconv.Itoa(no)
		}
		uid, _ := auth.UserIDFrom(ctx)
		err = tx.QueryRow(ctx, `INSERT INTO project_budget_drafts (project_id, draft_no, name, lines, created_by, item_prices)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, pid, no, req.Name, req.Lines, uid, req.ItemPrices).Scan(&id)
	} else {
		// Boş ad gönderilirse mevcut ad korunur.
		err = tx.QueryRow(ctx, `UPDATE project_budget_drafts
			SET name=COALESCE(NULLIF($3,''), name), lines=$4, item_prices=$5, updated_at=now()
			WHERE id=$1 AND project_id=$2 RETURNING draft_no, name`, id, pid, req.Name, req.Lines, req.ItemPrices).Scan(&no, &req.Name)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Taslak bulunamadı.", nil)
		return
	}
	if err != nil {
		h.log.Error("bütçe taslağı", "err", err)
		httpx.Internal(w, r)
		return
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: m.ActorID, Entity: "project_budget_drafts", EntityID: id.String(), Action: action,
		After: map[string]interface{}{"name": req.Name}, IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"id": id, "draft_no": no, "name": req.Name})
}

// DeleteDraft — taslağı siler; onaylanmış bütçe revizyonlarını etkilemez.
func (h *Handler) DeleteDraft(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseProjectID(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz kimlik.", nil)
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `DELETE FROM project_budget_drafts WHERE id=$1 AND project_id=$2`, id, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Taslak bulunamadı.", nil)
		return
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: m.ActorID, Entity: "project_budget_drafts", EntityID: id.String(), Action: audit.ActionDelete,
		IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
