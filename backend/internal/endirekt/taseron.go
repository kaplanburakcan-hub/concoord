// Endirekt kaleme taşeron ataması ve kesinleşen hakedişlerin gerçekleşene yazılması.
package endirekt

import (
	"context"
	"errors"
	"math"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

// hakedisToplamSQL — k.id kalemine bağlı pozların kesinleşen dönem tutarları
// (KDV hariç brüt).
const hakedisToplamSQL = `COALESCE((SELECT sum(i.this_amount) FROM endirekt_taseron t
	JOIN progress_payment_items i ON i.work_item_id=t.work_item_id
	JOIN progress_payments p ON p.id=i.progress_payment_id
	WHERE t.kalem_id=k.id AND p.status='Finalized' AND p.deleted_at IS NULL),0)::float8`

const taseronAdlariSQL = `COALESCE((SELECT string_agg(DISTINCT s.company_name, ', ') FROM endirekt_taseron t
	JOIN work_items w ON w.id=t.work_item_id AND w.deleted_at IS NULL
	JOIN subcontractors s ON s.id=w.subcontractor_id
	WHERE t.kalem_id=k.id),'')`

type TaseronAtamasi struct {
	ID         string  `json:"id"`
	Taseron    string  `json:"taseron"`
	PozNo      string  `json:"poz_no"`
	Miktar     float64 `json:"miktar"`
	Birim      string  `json:"birim"`
	BirimFiyat float64 `json:"birim_fiyat"`
	Gerceklesen float64 `json:"gerceklesen"`
}

type Hakedis struct {
	ID      string  `json:"id"`
	Taseron string  `json:"taseron"`
	DonemNo int     `json:"donem_no"`
	PozNo   string  `json:"poz_no"`
	Tutar   float64 `json:"tutar"`
	Tarih   string  `json:"tarih"`
}

// taseronlar — kalemin atamaları ve kesinleşen hakediş satırları.
func (h *Handler) taseronlar(ctx context.Context, pid, kalemID uuid.UUID) ([]TaseronAtamasi, []Hakedis, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT t.id::text, s.company_name, w.poz_no, w.contract_qty::float8, w.unit, w.unit_price::float8,
		       COALESCE((SELECT sum(i.this_amount) FROM progress_payment_items i
		                 JOIN progress_payments p ON p.id=i.progress_payment_id
		                 WHERE i.work_item_id=w.id AND p.status='Finalized' AND p.deleted_at IS NULL),0)::float8
		FROM endirekt_taseron t
		JOIN endirekt_kalemleri k ON k.id=t.kalem_id
		JOIN work_items w ON w.id=t.work_item_id
		JOIN subcontractors s ON s.id=w.subcontractor_id
		WHERE k.id=$1 AND k.project_id=$2
		  AND (w.deleted_at IS NULL OR EXISTS (SELECT 1 FROM progress_payment_items i WHERE i.work_item_id=w.id))
		ORDER BY t.created_at`, kalemID, pid)
	if err != nil {
		return nil, nil, err
	}
	atamalar, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TaseronAtamasi])
	if err != nil {
		return nil, nil, err
	}
	rows, err = h.pool.Query(ctx, `
		SELECT p.id::text, s.company_name, p.period_no, w.poz_no, i.this_amount::float8,
		       COALESCE(to_char(p.finalized_at,'YYYY-MM-DD'),'')
		FROM endirekt_taseron t
		JOIN endirekt_kalemleri k ON k.id=t.kalem_id
		JOIN work_items w ON w.id=t.work_item_id
		JOIN subcontractors s ON s.id=w.subcontractor_id
		JOIN progress_payment_items i ON i.work_item_id=w.id
		JOIN progress_payments p ON p.id=i.progress_payment_id
		WHERE k.id=$1 AND k.project_id=$2 AND p.status='Finalized' AND p.deleted_at IS NULL AND i.this_amount<>0
		ORDER BY p.finalized_at DESC`, kalemID, pid)
	if err != nil {
		return nil, nil, err
	}
	hakedisler, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Hakedis])
	if err != nil {
		return nil, nil, err
	}
	if atamalar == nil {
		atamalar = []TaseronAtamasi{}
	}
	if hakedisler == nil {
		hakedisler = []Hakedis{}
	}
	return atamalar, hakedisler, nil
}

var (
	errTaseronYok   = errors.New("taşeron bu projede yok")
	errZatenAtanmis = errors.New("taşeron bu kaleme zaten atanmış")
	errHakedisVar   = errors.New("pozda hakediş var")
)

// AtaTaseron — kaleme taşeron atar ve hakedişte kullanılacak pozu açar.
func (h *Handler) AtaTaseron(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	kalemID, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		SubcontractorID string  `json:"subcontractor_id"`
		Miktar          float64 `json:"miktar"`
		BirimFiyat      float64 `json:"birim_fiyat"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	f := map[string]string{}
	sub, err := uuid.Parse(req.SubcontractorID)
	if err != nil {
		f["subcontractor_id"] = "taşeron seçin"
	}
	if !(req.Miktar > 0) || req.Miktar > 1e12 {
		f["miktar"] = "miktar sıfırdan büyük olmalı"
	}
	if !(req.BirimFiyat > 0) || req.BirimFiyat > 1e12 {
		f["birim_fiyat"] = "birim fiyat sıfırdan büyük olmalı"
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	req.Miktar = math.Round(req.Miktar*1000) / 1000
	uid, _ := auth.UserIDFrom(r.Context())
	id := uuid.New()
	err = h.yaz(r.Context(), "endirekt_taseron", id.String(), audit.ActionInsert,
		map[string]interface{}{"kalem_id": kalemID, "subcontractor_id": sub, "miktar": req.Miktar, "birim_fiyat": req.BirimFiyat},
		func(tx pgx.Tx) error {
			var ad, birim string
			if err := tx.QueryRow(r.Context(), `SELECT ad, birim FROM endirekt_kalemleri WHERE id=$1 AND project_id=$2 FOR UPDATE`,
				kalemID, pid).Scan(&ad, &birim); err != nil {
				return err
			}
			// Taşeron satırı kilidi poz numarası üretimini sıraya sokar.
			var x int
			err := tx.QueryRow(r.Context(), `SELECT 1 FROM subcontractors WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL FOR UPDATE`,
				sub, pid).Scan(&x)
			if errors.Is(err, pgx.ErrNoRows) {
				return errTaseronYok
			}
			if err != nil {
				return err
			}
			var atanmis bool
			if err := tx.QueryRow(r.Context(), `
				SELECT EXISTS(SELECT 1 FROM endirekt_taseron t JOIN work_items w ON w.id=t.work_item_id
				WHERE t.kalem_id=$1 AND w.subcontractor_id=$2 AND w.deleted_at IS NULL)`, kalemID, sub).Scan(&atanmis); err != nil {
				return err
			}
			if atanmis {
				return errZatenAtanmis
			}
			var wid uuid.UUID
			if err := tx.QueryRow(r.Context(), `
				INSERT INTO work_items (project_id, subcontractor_id, poz_no, description, unit, contract_qty, unit_price)
				SELECT $1, $2, 'END-' || lpad((COALESCE(max(substring(poz_no from '^END-(\d+)$')::int),0)+1)::text, 3, '0'),
				       $3, $4, $5, $6
				FROM work_items WHERE subcontractor_id=$2
				RETURNING id`, pid, sub, "Endirekt — "+ad, birim, req.Miktar, req.BirimFiyat).Scan(&wid); err != nil {
				return err
			}
			_, err = tx.Exec(r.Context(), `INSERT INTO endirekt_taseron (id, kalem_id, work_item_id, created_by) VALUES ($1,$2,$3,$4)`,
				id, kalemID, wid, uid)
			return err
		})
	switch {
	case errors.Is(err, errTaseronYok):
		httpx.ValidationFailed(w, r, map[string]string{"subcontractor_id": "bu taşeron bu projede bulunamadı"})
	case errors.Is(err, errZatenAtanmis):
		httpx.ValidationFailed(w, r, map[string]string{"subcontractor_id": "bu taşeron bu kaleme zaten atanmış"})
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Kalem")
	case sqlState(err) == "23505":
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, "Poz numarası çakıştı; tekrar deneyin.", nil)
	case err != nil:
		httpx.Internal(w, r)
	default:
		httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
	}
}

// KaldirTaseron — hakedişe girmemiş atamayı ve pozunu kaldırır.
func (h *Handler) KaldirTaseron(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "atamaID")
	if !ok {
		return
	}
	err := h.yaz(r.Context(), "endirekt_taseron", id.String(), audit.ActionDelete, nil, func(tx pgx.Tx) error {
		var wid uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			SELECT t.work_item_id FROM endirekt_taseron t JOIN endirekt_kalemleri k ON k.id=t.kalem_id
			WHERE t.id=$1 AND k.project_id=$2 FOR UPDATE OF t`, id, pid).Scan(&wid); err != nil {
			return err
		}
		var hakedisli bool
		if err := tx.QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM progress_payment_items i JOIN progress_payments p ON p.id=i.progress_payment_id
			WHERE i.work_item_id=$1 AND p.deleted_at IS NULL)`, wid).Scan(&hakedisli); err != nil {
			return err
		}
		if hakedisli {
			return errHakedisVar
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM endirekt_taseron WHERE id=$1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE work_items SET deleted_at=now() WHERE id=$1 AND deleted_at IS NULL`, wid)
		return err
	})
	switch {
	case errors.Is(err, errHakedisVar):
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, "Bu atamanın pozu hakedişte kullanılmış; kaldırılamaz.", nil)
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Atama")
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
