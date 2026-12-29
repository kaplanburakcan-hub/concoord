package procurement

// Sipariş faturaları ve siparişin endirekt kaleme bağlanması.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/endirekt"
	"github.com/ipks/ipks/backend/internal/httpx"
)

type poFatura struct {
	ID       string  `json:"id"`
	FaturaNo string  `json:"fatura_no"`
	Tarih    string  `json:"tarih"`
	Tutar    float64 `json:"tutar"`
}

// EndirektKalemleri — sipariş formu için kalem adları (tutar içermez; satınalma
// kullanıcısının bütçe yetkisi olmayabilir).
func (h *Handler) EndirektKalemleri(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, kategori, bolum, ad FROM endirekt_kalemleri
		WHERE project_id=$1 ORDER BY sira, created_at, ad`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	type kalem struct {
		ID       string `json:"id"`
		Kategori string `json:"kategori"`
		Bolum    string `json:"bolum"`
		Ad       string `json:"ad"`
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[kalem])
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if list == nil {
		list = []kalem{}
	}
	disiplinler, err := endirekt.Disiplinler(r.Context(), h.pool, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"kalemler": list, "disiplinler": disiplinler})
}

// poYaz — sipariş değişikliğini denetim iziyle aynı tx içinde uygular.
func (h *Handler) poYaz(ctx context.Context, entity, id string, action audit.Action, after map[string]interface{}, fn func(pgx.Tx) error) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := fn(tx); err != nil {
		return err
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: m.ActorID, Entity: entity, EntityID: id, Action: action, After: after, IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetPOEndirekt — siparişin gider yerini yazar: endirekt kalem, direkt disiplin
// ya da boş (seçilmedi).
// Teslim edilmiş siparişte de değiştirilebilir; fatura sonradan gelebilir.
func (h *Handler) SetPOEndirekt(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		KalemID string `json:"kalem_id"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	kalem, disiplin, gecerli := endirekt.GiderYeri(req.KalemID)
	if !gecerli {
		httpx.ValidationFailed(w, r, map[string]string{"kalem_id": "geçersiz kalem"})
		return
	}
	err := h.poYaz(r.Context(), "purchase_orders", id.String(), audit.ActionUpdate,
		map[string]interface{}{"endirekt_kalem_id": req.KalemID},
		func(tx pgx.Tx) error {
			tag, err := tx.Exec(r.Context(), `
				UPDATE purchase_orders SET endirekt_kalem_id=$3, direkt_disiplin=$4, row_version=row_version+1
				WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL
				  AND ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM endirekt_kalemleri WHERE id=$3 AND project_id=$2))`,
				id, pid, kalem, disiplin)
			if err == nil && tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			return err
		})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Sipariş ya da kalem bulunamadı.", nil)
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ListPOFaturalari — siparişin faturaları.
func (h *Handler) ListPOFaturalari(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT f.id::text, f.fatura_no, to_char(f.tarih,'YYYY-MM-DD'), f.tutar::float8
		FROM po_faturalari f JOIN purchase_orders o ON o.id=f.po_id
		WHERE o.id=$1 AND o.project_id=$2 AND o.deleted_at IS NULL
		ORDER BY f.tarih, f.created_at`, id, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[poFatura])
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if list == nil {
		list = []poFatura{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"faturalar": list})
}

// CreatePOFatura — siparişe fatura girer (TL, KDV hariç).
func (h *Handler) CreatePOFatura(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	poID, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var f poFatura
	if !httpx.DecodeJSON(w, r, &f) {
		return
	}
	f.FaturaNo = strings.TrimSpace(f.FaturaNo)
	errs := map[string]string{}
	if f.FaturaNo == "" || len([]rune(f.FaturaNo)) > 60 {
		errs["fatura_no"] = "fatura no zorunlu (en fazla 60 karakter)"
	}
	if _, err := time.Parse(time.DateOnly, f.Tarih); err != nil {
		errs["tarih"] = "geçerli bir fatura tarihi girin"
	}
	if !(f.Tutar >= 0.01) || f.Tutar > 1e11 {
		errs["tutar"] = "tutar sıfırdan büyük olmalı"
	}
	if len(errs) > 0 {
		httpx.ValidationFailed(w, r, errs)
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	id := uuid.New()
	err := h.poYaz(r.Context(), "po_faturalari", id.String(), audit.ActionInsert,
		map[string]interface{}{"po_id": poID, "fatura_no": f.FaturaNo, "tutar": f.Tutar},
		func(tx pgx.Tx) error {
			tag, err := tx.Exec(r.Context(), `
				INSERT INTO po_faturalari (id, po_id, fatura_no, tarih, tutar, created_by)
				SELECT $1, id, $3, $4::date, $5, $6 FROM purchase_orders
				WHERE id=$2 AND project_id=$7 AND deleted_at IS NULL`,
				id, poID, f.FaturaNo, f.Tarih, f.Tutar, uid, pid)
			if err == nil && tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			return err
		})
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &pg) && pg.Code == "23505":
		httpx.ValidationFailed(w, r, map[string]string{"fatura_no": "bu fatura no bu siparişe zaten girilmiş"})
	case errors.Is(err, pgx.ErrNoRows):
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Sipariş bulunamadı.", nil)
	case err != nil:
		httpx.Internal(w, r)
	default:
		httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
	}
}

// DeletePOFatura — faturayı siler.
func (h *Handler) DeletePOFatura(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "faturaID")
	if !ok {
		return
	}
	err := h.poYaz(r.Context(), "po_faturalari", id.String(), audit.ActionDelete, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `
			DELETE FROM po_faturalari f USING purchase_orders o
			WHERE f.id=$1 AND o.id=f.po_id AND o.project_id=$2`, id, pid)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Fatura bulunamadı.", nil)
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
