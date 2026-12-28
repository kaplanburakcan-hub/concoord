package survey

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/money"
)

// Toplu "Keşiften seç": seçilen keşif kalemleri tek işlemde taşeronun birim
// fiyat cetveline (work_items) eklenir ve keşif kalemine bağlanır.

const maxBulkAssign = 5000

type bulkAssignItem struct {
	ID string `json:"id"`
	// Taşeron sözleşmesindeki değerler keşiften farklı olabilir; boşsa keşif değeri.
	Miktar     *float64 `json:"miktar"`
	BirimFiyat *float64 `json:"birim_fiyat"`
}

type bulkAssignReq struct {
	SubcontractorID string           `json:"subcontractor_id"`
	ContractID      *string          `json:"contract_id"`
	Items           []bulkAssignItem `json:"items"`
}

type bulkAssignResp struct {
	Added    int `json:"added"`    // cetvele yeni eklenen
	Relinked int `json:"relinked"` // cetvelde zaten vardı, yeniden bağlandı
	Skipped  int `json:"skipped"`  // başka bir atamada olduğu için atlandı
}

// uniquePoz — aynı taşeronda poz no tekildir; keşifte ise aynı poz farklı
// bloklarda tekrar edebilir ya da boş olabilir. Boşsa KŞF-001…, tekrar
// ediyorsa poz-2, poz-3… üretir ve kullanılanlara ekler.
func uniquePoz(base string, used map[string]bool) string {
	base = strings.TrimSpace(base)
	p := base
	if base == "" {
		for n := 1; ; n++ {
			p = fmt.Sprintf("KŞF-%03d", n)
			if !used[p] {
				break
			}
		}
	} else {
		for n := 2; used[p]; n++ {
			p = fmt.Sprintf("%s-%d", base, n)
		}
	}
	used[p] = true
	return p
}

// pozDescription — blok adı gibi ayırt edici bilgi açıklamada tutuluyor.
func pozDescription(tanim, aciklama string) string {
	if a := strings.TrimSpace(aciklama); a != "" {
		return tanim + " — " + a
	}
	return tanim
}

// AssignBulk — POST /projects/{projectID}/survey-items/assign-bulk
func (h *Handler) AssignBulk(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	var body bulkAssignReq
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	subID, err := uuid.Parse(body.SubcontractorID)
	if err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"subcontractor_id": "Geçerli bir taşeron seçin."})
		return
	}
	if len(body.Items) == 0 || len(body.Items) > maxBulkAssign {
		httpx.ValidationFailed(w, r, map[string]string{"items": fmt.Sprintf("1–%d kalem seçin.", maxBulkAssign)})
		return
	}
	var contractID *uuid.UUID
	if body.ContractID != nil && strings.TrimSpace(*body.ContractID) != "" {
		cid, err := uuid.Parse(*body.ContractID)
		if err != nil {
			httpx.ValidationFailed(w, r, map[string]string{"contract_id": "Geçersiz sözleşme."})
			return
		}
		contractID = &cid
	}
	ids := make([]uuid.UUID, 0, len(body.Items))
	want := map[uuid.UUID]bulkAssignItem{}
	for _, it := range body.Items {
		id, err := uuid.Parse(it.ID)
		if err != nil {
			httpx.ValidationFailed(w, r, map[string]string{"items": "Geçersiz kalem ID."})
			return
		}
		if (it.Miktar != nil && *it.Miktar < 0) || (it.BirimFiyat != nil && *it.BirimFiyat < 0) {
			httpx.ValidationFailed(w, r, map[string]string{"items": "Miktar ve birim fiyat negatif olamaz."})
			return
		}
		if _, dup := want[id]; !dup {
			ids = append(ids, id)
		}
		want[id] = it
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx)

	// Taşeron satırı kilitlenir: eşzamanlı iki seçim aynı poz no'yu üretmesin.
	var one int
	if err := tx.QueryRow(ctx,
		`SELECT 1 FROM subcontractors WHERE id=$1 AND project_id=$2 FOR UPDATE`, subID, pid,
	).Scan(&one); err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"subcontractor_id": "Bu taşeron bu projede bulunamadı."})
		return
	}
	if contractID != nil {
		if err := tx.QueryRow(ctx,
			`SELECT 1 FROM contracts WHERE id=$1 AND project_id=$2 AND subcontractor_id=$3`, *contractID, pid, subID,
		).Scan(&one); err != nil {
			httpx.ValidationFailed(w, r, map[string]string{"contract_id": "Sözleşme bu taşerona ait değil."})
			return
		}
	}

	// Cetveldeki mevcut pozlar; keşfe bağlı olmayanlar yeniden bağlanabilir.
	used := map[string]bool{}
	type freeItem struct{ id, poz string }
	free := map[string][]freeItem{}
	rows, err := tx.Query(ctx, `
		SELECT wi.id::text, wi.poz_no, wi.description, wi.unit,
		       EXISTS(SELECT 1 FROM project_survey_items s WHERE s.work_item_id = wi.id)
		FROM work_items wi WHERE wi.subcontractor_id=$1 AND wi.deleted_at IS NULL ORDER BY wi.poz_no`, subID)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	for rows.Next() {
		var id, poz, desc, unit string
		var linked bool
		if err := rows.Scan(&id, &poz, &desc, &unit, &linked); err != nil {
			rows.Close()
			httpx.Internal(w, r)
			return
		}
		used[poz] = true
		if !linked {
			k := desc + "\x00" + unit
			free[k] = append(free[k], freeItem{id, poz})
		}
	}
	rows.Close()
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}

	type surveyRow struct {
		id                            uuid.UUID
		pozNo, tanim, birim, aciklama string
		miktar, birimFiyat            float64
		assigned                      bool
	}
	// Silinmiş poza bağlı kalmış kalem "atanmış" sayılmaz.
	rows, err = tx.Query(ctx, `
		SELECT psi.id, COALESCE(psi.poz_no,''), psi.tanim, psi.birim, COALESCE(psi.aciklama,''),
		       psi.miktar::float8, psi.birim_fiyat::float8,
		       EXISTS(SELECT 1 FROM work_items wi WHERE wi.id = psi.work_item_id AND wi.deleted_at IS NULL)
		         OR EXISTS(SELECT 1 FROM survey_assignments a WHERE a.survey_item_id = psi.id)
		FROM project_survey_items psi
		WHERE psi.project_id=$1 AND psi.id = ANY($2)
		ORDER BY psi.kategori, psi.sira, psi.tanim
		FOR UPDATE OF psi`, pid, ids)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	var list []surveyRow
	for rows.Next() {
		var s surveyRow
		if err := rows.Scan(&s.id, &s.pozNo, &s.tanim, &s.birim, &s.aciklama,
			&s.miktar, &s.birimFiyat, &s.assigned); err != nil {
			rows.Close()
			httpx.Internal(w, r)
			return
		}
		list = append(list, s)
	}
	rows.Close()
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}
	if len(list) != len(ids) {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Seçilen kalemlerden bazıları artık keşifte yok. Listeyi yenileyin.", nil)
		return
	}

	var res bulkAssignResp
	for _, s := range list {
		if s.assigned {
			res.Skipped++
			continue
		}
		desc := pozDescription(s.tanim, s.aciklama)
		var workItemID string
		base := strings.TrimSpace(s.pozNo)
		// Tek tek atamada açıklama yalnızca tanımdır; o satırlar da eşlensin.
		for _, d := range []string{desc, s.tanim} {
			k := d + "\x00" + s.birim
			for i, f := range free[k] {
				if base == "" || f.poz == base || strings.HasPrefix(f.poz, base+"-") {
					workItemID = f.id
					free[k] = append(free[k][:i:i], free[k][i+1:]...)
					break
				}
			}
			if workItemID != "" {
				break
			}
		}
		if workItemID != "" {
			res.Relinked++
		} else {
			qty, price := s.miktar, s.birimFiyat
			if v := want[s.id].Miktar; v != nil {
				qty = *v
			}
			if v := want[s.id].BirimFiyat; v != nil {
				price = *v
			}
			if err := tx.QueryRow(ctx, `
				INSERT INTO work_items (project_id, subcontractor_id, contract_id, poz_no, description, unit, contract_qty, unit_price)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id::text`,
				pid, subID, contractID, uniquePoz(s.pozNo, used), desc, s.birim,
				money.Round2(qty), money.Round2(price),
			).Scan(&workItemID); err != nil {
				httpx.Internal(w, r)
				return
			}
			res.Added++
		}
		if _, err := tx.Exec(ctx,
			`UPDATE project_survey_items SET work_item_id=$1, updated_at=now() WHERE id=$2`, workItemID, s.id,
		); err != nil {
			httpx.Internal(w, r)
			return
		}
	}

	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: m.ActorID, Entity: "subcontractors", EntityID: subID.String(), Action: audit.ActionUpdate,
		After: map[string]any{"kaynak": "kesiften_sec", "added": res.Added, "relinked": res.Relinked, "survey_item_ids": ids},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
