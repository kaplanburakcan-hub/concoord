package budget

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

type Handler struct {
	pool *pgxpool.Pool
	rec  *audit.Recorder
	log  *slog.Logger
}

func NewHandler(pool *pgxpool.Pool, rec *audit.Recorder, log *slog.Logger) *Handler {
	return &Handler{pool: pool, rec: rec, log: log}
}

type revisionDTO struct {
	RevisionNo int       `json:"revision_no"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"created_at"`
	Lines      []Line    `json:"lines"`
	Summary    Summary   `json:"summary"`
}

func (h *Handler) projectExists(r *http.Request, pid uuid.UUID) (bool, error) {
	var ok bool
	err := h.pool.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND deleted_at IS NULL)`, pid).Scan(&ok)
	return ok, err
}

func parseProjectID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz kimlik.", map[string]string{"projectID": "geçersiz UUID"})
		return uuid.Nil, false
	}
	return id, true
}

// contractAmount — TL sözleşme bedeli; yoksa ya da döviz ise nil.
func (h *Handler) contractAmount(r *http.Request, pid uuid.UUID) (*float64, error) {
	var amount *float64
	err := h.pool.QueryRow(r.Context(), `SELECT contract_amount::float8 FROM projects
		WHERE id=$1 AND COALESCE(currency,'TRY')='TRY' AND contract_amount > 0`, pid).Scan(&amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return amount, err
}

// Get — en son bütçe revizyonu. Hiç revizyon yoksa boş şablon döner
// (revision_no = null); kullanıcı şablonu doldurup ilk kaydı oluşturur.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseProjectID(w, r)
	if !ok {
		return
	}
	exists, err := h.projectExists(r, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if !exists {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	bedel, err := h.contractAmount(r, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	var (
		id         uuid.UUID
		revNo      int
		reason     string
		createdAt  time.Time
		itemPrices map[string]float64
	)
	err = h.pool.QueryRow(r.Context(), `SELECT id, revision_no, reason, created_at, item_prices FROM project_budgets
		WHERE project_id=$1 ORDER BY revision_no DESC LIMIT 1`, pid).Scan(&id, &revNo, &reason, &createdAt, &itemPrices)
	if errors.Is(err, pgx.ErrNoRows) {
		lines := TemplateLines()
		summary := ComputeWithContract(lines, bedel)
		httpx.JSON(w, http.StatusOK, map[string]interface{}{
			"revision_no": nil, "reason": "", "created_at": nil,
			"lines": lines, "summary": summary, "is_template": true, "contract_amount": bedel,
		})
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT group_code, line_code, COALESCE(parent_code,''), name, kind, rate_pct::float8, amount::float8, note
		FROM project_budget_lines WHERE budget_id=$1 ORDER BY sort_order, line_code`, id)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	lines := []Line{}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.GroupCode, &l.LineCode, &l.ParentCode, &l.Name, &l.Kind, &l.RatePct, &l.Amount, &l.Note); err != nil {
			httpx.Internal(w, r)
			return
		}
		lines = append(lines, l)
	}
	summary := ComputeWithContract(lines, bedel)
	httpx.JSON(w, http.StatusOK, map[string]interface{}{
		"revision_no": revNo, "reason": reason, "created_at": createdAt, "contract_amount": bedel,
		"lines": lines, "summary": summary, "is_template": false, "item_prices": itemPrices,
	})
}

// Revisions — tüm revizyonların özeti (geçmiş).
func (h *Handler) Revisions(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseProjectID(w, r)
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT id, revision_no, reason, created_at FROM project_budgets
		WHERE project_id=$1 ORDER BY revision_no`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	type head struct {
		id        uuid.UUID
		revNo     int
		reason    string
		createdAt time.Time
	}
	var heads []head
	for rows.Next() {
		var hd head
		if err := rows.Scan(&hd.id, &hd.revNo, &hd.reason, &hd.createdAt); err != nil {
			rows.Close()
			httpx.Internal(w, r)
			return
		}
		heads = append(heads, hd)
	}
	rows.Close()
	bedel, err := h.contractAmount(r, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	out := []revisionDTO{}
	for _, hd := range heads {
		lr, err := h.pool.Query(r.Context(), `SELECT group_code, line_code, COALESCE(parent_code,''), name, kind, rate_pct::float8, amount::float8, note
			FROM project_budget_lines WHERE budget_id=$1 ORDER BY sort_order, line_code`, hd.id)
		if err != nil {
			httpx.Internal(w, r)
			return
		}
		var lines []Line
		for lr.Next() {
			var l Line
			if err := lr.Scan(&l.GroupCode, &l.LineCode, &l.ParentCode, &l.Name, &l.Kind, &l.RatePct, &l.Amount, &l.Note); err != nil {
				lr.Close()
				httpx.Internal(w, r)
				return
			}
			lines = append(lines, l)
		}
		lr.Close()
		out = append(out, revisionDTO{RevisionNo: hd.revNo, Reason: hd.reason, CreatedAt: hd.createdAt, Summary: ComputeWithContract(lines, bedel)})
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"revisions": out})
}

type saveReq struct {
	Reason string `json:"reason"`
	Lines  []Line `json:"lines"`
	// Keşif kalemi bazında birim fiyatlar; boşsa bütçe disiplin toplamlıdır.
	ItemPrices map[string]float64 `json:"item_prices"`
}

const maxItemPrices = 5000

func checkItemPrices(p map[string]float64, errs map[string]string) {
	if len(p) > maxItemPrices {
		errs["item_prices"] = "çok fazla kalem"
		return
	}
	for id, v := range p {
		if _, err := uuid.Parse(id); err != nil || v < 0 {
			errs["item_prices"] = "geçersiz kalem fiyatı"
			return
		}
	}
}

// Save — yeni revizyon (tam snapshot). İlk kayıt başlangıç bütçesi (0), sonrası
// revizyon olur; sonraki revizyonlar gerekçe ister.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseProjectID(w, r)
	if !ok {
		return
	}
	var req saveReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	errs := Validate(req.Lines)
	checkItemPrices(req.ItemPrices, errs)
	if len(errs) > 0 {
		httpx.ValidationFailed(w, r, errs)
		return
	}
	// Alt kalemi olan üst kalemin tutarı Compute içinde alt kalemlerden hesaplanır.
	merged := make([]Line, len(req.Lines))
	copy(merged, req.Lines)
	for i := range merged {
		merged[i].Name = strings.TrimSpace(merged[i].Name)
		if merged[i].Kind == "percent" {
			merged[i].Amount = 0
		} else {
			merged[i].RatePct = nil
		}
	}
	bedel, err := h.contractAmount(r, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	summary := ComputeWithContract(merged, bedel)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	// Proje satırını kilitle: aynı anda iki revizyon aynı numarayı almasın.
	var exists bool
	if err := tx.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND deleted_at IS NULL FOR UPDATE)`, pid).Scan(&exists); err != nil {
		httpx.Internal(w, r)
		return
	}
	if !exists {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	var next int
	if err := tx.QueryRow(r.Context(),
		`SELECT COALESCE(MAX(revision_no)+1, 0) FROM project_budgets WHERE project_id=$1`, pid).Scan(&next); err != nil {
		httpx.Internal(w, r)
		return
	}
	if next > 0 && req.Reason == "" {
		httpx.ValidationFailed(w, r, map[string]string{"reason": "revizyon gerekçesi zorunlu"})
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	var budgetID uuid.UUID
	if err := tx.QueryRow(r.Context(), `INSERT INTO project_budgets (project_id, revision_no, reason, created_by, item_prices)
		VALUES ($1,$2,$3,$4,$5) RETURNING id`, pid, next, req.Reason, uid, req.ItemPrices).Scan(&budgetID); err != nil {
		h.log.Error("bütçe revizyonu", "err", err)
		httpx.Internal(w, r)
		return
	}
	for i, l := range merged {
		if _, err := tx.Exec(r.Context(), `INSERT INTO project_budget_lines
			(budget_id, group_code, line_code, parent_code, name, kind, rate_pct, amount, note, sort_order)
			VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10)`,
			budgetID, l.GroupCode, l.LineCode, l.ParentCode, l.Name, l.Kind, l.RatePct, l.Amount, l.Note, i); err != nil {
			h.log.Error("bütçe satırı", "err", err)
			httpx.Internal(w, r)
			return
		}
	}
	// Künye Yapım Bütçesi = son revizyonun genel toplamı (tek kaynak).
	if _, err := tx.Exec(r.Context(),
		`UPDATE projects SET budget_total=$2, row_version=row_version+1 WHERE id=$1`, pid, summary.GrandTotal); err != nil {
		h.log.Error("künye bütçe eşitleme", "err", err)
		httpx.Internal(w, r)
		return
	}
	m := audit.MetaFrom(r.Context())
	if err := h.rec.RecordTx(r.Context(), tx, audit.Entry{
		ActorID: m.ActorID, Entity: "project_budgets", EntityID: budgetID.String(), Action: audit.ActionInsert,
		After: map[string]interface{}{"revision_no": next, "grand_total": summary.GrandTotal},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]interface{}{
		"revision_no": next, "reason": req.Reason, "lines": merged, "summary": summary,
	})
}
