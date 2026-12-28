package survey

// Malzeme ve işçiliğin ayrı atanması: malzeme taşerona, tedarikçiye ya da
// stoktan; işçilik taşerona ya da tanımlı bir ekibe. İkisini birlikte veren
// tek anlaşma assign.go'daki akıştır (keşif kaleminin work_item_id'si).

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/money"
)

const (
	CompMalzeme = "malzeme"
	CompIscilik = "iscilik"
)

// pricePerm — anlaşılan fiyatları görme izni (müşteri rolünde yoktur).
const pricePerm = "budget.view_summary"

// SplitPrice — malzeme ya da işçilik girildiyse birim fiyat ikisinin
// toplamıdır; girilmediyse verilen birim fiyat kalır.
func SplitPrice(total float64, malzeme, iscilik *float64) (float64, *float64, *float64) {
	round := func(v *float64) *float64 {
		if v == nil {
			return nil
		}
		x := money.Round2(*v)
		return &x
	}
	m, i := round(malzeme), round(iscilik)
	if m == nil && i == nil {
		return money.Round2(total), nil, nil
	}
	sum := 0.0
	if m != nil {
		sum += *m
	}
	if i != nil {
		sum += *i
	}
	return money.Round2(sum), m, i
}

// Assignment — bir keşif kaleminin tek bileşenindeki atama.
type Assignment struct {
	Component  string   `json:"component"`
	Source     string   `json:"source"`
	Name       string   `json:"name"`
	UnitPrice  *float64 `json:"unit_price,omitempty"`
	ContractNo *string  `json:"contract_no,omitempty"`
}

// agreedFromParts — malzeme ve işçilik fiyatı ikisi de belliyse toplamı.
func agreedFromParts(list []Assignment) *float64 {
	sum, n := 0.0, 0
	for _, a := range list {
		if a.UnitPrice != nil {
			sum += *a.UnitPrice
			n++
		}
	}
	if n < 2 {
		return nil
	}
	v := money.Round2(sum)
	return &v
}

// Assignments — projedeki ayrı atamalar, keşif kalemine göre. Cetvelden
// silinmiş poza bağlı taşeron ataması yok sayılır.
func Assignments(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, projectID uuid.UUID, prices bool) (map[string][]Assignment, error) {
	rows, err := q.Query(ctx, `
		SELECT a.survey_item_id::text, a.component, a.source,
		       COALESCE(s.company_name, t.company_name, c.name, st.malzeme_adi, ''),
		       COALESCE(wi.unit_price, a.unit_price)::float8, ct.contract_no
		FROM survey_assignments a
		JOIN project_survey_items psi ON psi.id = a.survey_item_id
		LEFT JOIN work_items wi ON wi.id = a.work_item_id AND wi.deleted_at IS NULL
		LEFT JOIN subcontractors s ON s.id = wi.subcontractor_id
		LEFT JOIN contracts ct ON ct.id = wi.contract_id AND ct.deleted_at IS NULL
		LEFT JOIN tedarikciler t ON t.id = a.tedarikci_id
		LEFT JOIN project_crews c ON c.id = a.crew_id
		LEFT JOIN site_warehouse_items st ON st.id = a.stock_item_id
		WHERE psi.project_id = $1 AND (a.work_item_id IS NULL OR wi.id IS NOT NULL)
		ORDER BY a.component DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Assignment{}
	for rows.Next() {
		var id string
		var a Assignment
		if err := rows.Scan(&id, &a.Component, &a.Source, &a.Name, &a.UnitPrice, &a.ContractNo); err != nil {
			return nil, err
		}
		if !prices {
			a.UnitPrice = nil
		}
		out[id] = append(out[id], a)
	}
	return out, rows.Err()
}

type componentReq struct {
	Component       string   `json:"component"`
	Source          string   `json:"source"`
	SubcontractorID string   `json:"subcontractor_id"`
	ContractID      string   `json:"contract_id"`
	TedarikciID     string   `json:"tedarikci_id"`
	StockItemID     string   `json:"stock_item_id"`
	CrewID          string   `json:"crew_id"`
	CrewName        string   `json:"crew_name"`
	UnitPrice       *float64 `json:"unit_price"`
}

// Validate — bileşen/kaynak uyumu ve zorunlu alanlar (saf).
func (q componentReq) Validate() map[string]string {
	f := map[string]string{}
	valid := map[string]map[string]bool{
		CompMalzeme: {"taseron": true, "tedarikci": true, "stok": true},
		CompIscilik: {"taseron": true, "ekip": true},
	}
	switch {
	case valid[q.Component] == nil:
		f["component"] = "Malzeme ya da işçilik seçin."
	case !valid[q.Component][q.Source]:
		f["source"] = "Bu bileşen için geçersiz kaynak."
	case q.Source == "taseron" && q.SubcontractorID == "":
		f["subcontractor_id"] = "Taşeron seçin."
	case q.Source == "tedarikci" && q.TedarikciID == "":
		f["tedarikci_id"] = "Tedarikçi seçin."
	case q.Source == "ekip" && q.CrewID == "" && strings.TrimSpace(q.CrewName) == "":
		f["crew_name"] = "Ekip seçin ya da yeni ekip adı yazın."
	}
	if q.UnitPrice != nil && *q.UnitPrice < 0 {
		f["unit_price"] = "Negatif olamaz."
	} else if q.UnitPrice == nil && q.Source != "ekip" {
		f["unit_price"] = "Anlaşılan birim fiyatı girin."
	}
	return f
}

var errComponentTaken = errors.New("bileşen dolu")

func ids(w http.ResponseWriter, r *http.Request) (pid, itemID uuid.UUID, ok bool) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err == nil {
		itemID, err = uuid.Parse(chi.URLParam(r, "id"))
	}
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz kimlik.", nil)
		return uuid.Nil, uuid.Nil, false
	}
	return pid, itemID, true
}

// AssignComponent — POST /projects/{projectID}/survey-items/{id}/assignments
func (h *Handler) AssignComponent(w http.ResponseWriter, r *http.Request) {
	pid, itemID, ok := ids(w, r)
	if !ok {
		return
	}
	uid, ok := auth.UserIDFrom(r.Context())
	if !ok {
		httpx.Error(w, r, http.StatusUnauthorized, httpx.CodeUnauthorized, "Kimlik doğrulama gerekli.", nil)
		return
	}
	var req componentReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if f := req.Validate(); len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	ctx := r.Context()
	fail := func(field, msg string) { httpx.ValidationFailed(w, r, map[string]string{field: msg}) }

	tx, err := h.db.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx)

	var pozNo, tanim, birim, aciklama string
	var miktar float64
	var combined bool
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(psi.poz_no,''), psi.tanim, psi.birim, COALESCE(psi.aciklama,''), psi.miktar,
		       EXISTS(SELECT 1 FROM work_items wi WHERE wi.id = psi.work_item_id AND wi.deleted_at IS NULL)
		FROM project_survey_items psi WHERE psi.id=$1 AND psi.project_id=$2 FOR UPDATE`, itemID, pid,
	).Scan(&pozNo, &tanim, &birim, &aciklama, &miktar, &combined)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Keşif kalemi bulunamadı.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if combined {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Bu kalem malzeme ve işçilik birlikte atanmış. Önce o atamayı kaldırın.", nil)
		return
	}
	// Cetvelden silinmiş poza bağlı eski atama yeni atamayı engellemesin.
	if _, err := tx.Exec(ctx, `
		DELETE FROM survey_assignments a USING work_items wi
		WHERE a.survey_item_id=$1 AND wi.id=a.work_item_id AND wi.deleted_at IS NOT NULL`, itemID); err != nil {
		httpx.Internal(w, r)
		return
	}

	owned := func(table, id string) (uuid.UUID, bool) {
		u, err := uuid.Parse(id)
		if err != nil {
			return uuid.Nil, false
		}
		var found bool
		// table yalnız aşağıdaki sabit adlardan gelir.
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+` WHERE id=$1 AND project_id=$2)`, u, pid).Scan(&found); err != nil {
			return uuid.Nil, false
		}
		return u, found
	}

	var workItemID, tedarikciID, stockID, crewID *uuid.UUID
	price := req.UnitPrice
	if price != nil {
		v := money.Round2(*price)
		price = &v
	}
	switch req.Source {
	case "taseron":
		sub, ok := owned("subcontractors", req.SubcontractorID)
		if !ok {
			fail("subcontractor_id", "Bu taşeron bu projede bulunamadı.")
			return
		}
		var contractID *uuid.UUID
		if req.ContractID != "" {
			c, ok := owned("contracts", req.ContractID)
			if !ok {
				fail("contract_id", "Sözleşme bulunamadı.")
				return
			}
			contractID = &c
		}
		used := map[string]bool{}
		rows, err := tx.Query(ctx, `SELECT poz_no FROM work_items WHERE subcontractor_id=$1 AND deleted_at IS NULL`, sub)
		if err != nil {
			httpx.Internal(w, r)
			return
		}
		list, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			httpx.Internal(w, r)
			return
		}
		for _, p := range list {
			used[p] = true
		}
		suffix, label := "-M", " (malzeme)"
		if req.Component == CompIscilik {
			suffix, label = "-İ", " (işçilik)"
		}
		base := strings.TrimSpace(pozNo)
		if base != "" {
			base += suffix
		}
		var wid uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO work_items (project_id, subcontractor_id, contract_id, poz_no, description, unit, contract_qty, unit_price)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			pid, sub, contractID, uniquePoz(base, used), pozDescription(tanim, aciklama)+label, birim, miktar, *price,
		).Scan(&wid); err != nil {
			httpx.Internal(w, r)
			return
		}
		// Fiyat cetvelde durur; iki yerde tutulmaz.
		workItemID, price = &wid, nil
	case "tedarikci":
		t, ok := owned("tedarikciler", req.TedarikciID)
		if !ok {
			fail("tedarikci_id", "Bu tedarikçi bu projede bulunamadı.")
			return
		}
		tedarikciID = &t
	case "stok":
		if req.StockItemID != "" {
			s, ok := owned("site_warehouse_items", req.StockItemID)
			if !ok {
				fail("stock_item_id", "Stok kalemi bulunamadı.")
				return
			}
			stockID = &s
		}
	case "ekip":
		if req.CrewID != "" {
			c, ok := owned("project_crews", req.CrewID)
			if !ok {
				fail("crew_id", "Ekip bulunamadı.")
				return
			}
			crewID = &c
		} else {
			var c uuid.UUID
			if err := tx.QueryRow(ctx, `
				INSERT INTO project_crews (project_id, name) VALUES ($1,$2)
				ON CONFLICT (project_id, lower(name)) DO UPDATE SET name=project_crews.name
				RETURNING id`, pid, strings.TrimSpace(req.CrewName)).Scan(&c); err != nil {
				httpx.Internal(w, r)
				return
			}
			crewID = &c
		}
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO survey_assignments
			(survey_item_id, component, source, work_item_id, tedarikci_id, stock_item_id, crew_id, unit_price, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (survey_item_id, component) DO NOTHING`,
		itemID, req.Component, req.Source, workItemID, tedarikciID, stockID, crewID, price, uid)
	if err == nil && tag.RowsAffected() == 0 {
		err = errComponentTaken
	}
	if errors.Is(err, errComponentTaken) {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, "Bu bileşen zaten atanmış. Önce kaldırın.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: uid.String(), Entity: "survey_assignments", EntityID: itemID.String(), Action: audit.ActionInsert,
		After: map[string]any{"component": req.Component, "source": req.Source},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"ok": true})
}

// UnassignComponent — DELETE .../survey-items/{id}/assignments/{component}.
// Taşeron cetvelindeki poz silinmez (hakediş referans veriyor olabilir).
func (h *Handler) UnassignComponent(w http.ResponseWriter, r *http.Request) {
	pid, itemID, ok := ids(w, r)
	if !ok {
		return
	}
	comp := chi.URLParam(r, "component")
	tag, err := h.db.Exec(r.Context(), `
		DELETE FROM survey_assignments a USING project_survey_items psi
		WHERE a.survey_item_id=psi.id AND psi.id=$1 AND psi.project_id=$2 AND a.component=$3`, itemID, pid, comp)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Atama bulunamadı.", nil)
		return
	}
	m := audit.MetaFrom(r.Context())
	h.rec.Record(r.Context(), audit.Entry{
		ActorID: m.ActorID, Entity: "survey_assignments", EntityID: itemID.String(), Action: audit.ActionDelete,
		Before: map[string]any{"component": comp}, IP: m.IP, ReqID: m.ReqID,
	})
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Crews — GET /projects/{projectID}/crews
func (h *Handler) Crews(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	rows, err := h.db.Query(r.Context(), `SELECT id::text, name FROM project_crews WHERE project_id=$1 ORDER BY name`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	type crew struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	out := []crew{}
	for rows.Next() {
		var c crew
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			httpx.Internal(w, r)
			return
		}
		out = append(out, c)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"crews": out})
}
