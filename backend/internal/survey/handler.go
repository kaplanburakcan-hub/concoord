// Package survey — Proje Keşfi (project_survey_items) CRUD.
package survey

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/money"
	"github.com/ipks/ipks/backend/internal/rbac"
)

const maxImportBytes = 10 << 20 // 10 MB — yalnızca metin/sayı hücreleri içerir, fazlasıyla yeterli

type Handler struct {
	db   *pgxpool.Pool
	rec  *audit.Recorder
	eval *rbac.Evaluator
}

func NewHandler(pool *pgxpool.Pool, rec *audit.Recorder, eval *rbac.Evaluator) *Handler {
	return &Handler{db: pool, rec: rec, eval: eval}
}

type Item struct {
	ID              string  `json:"id,omitempty"`
	ProjectID       string  `json:"project_id,omitempty"`
	Kategori        string  `json:"kategori"`
	PozNo           string  `json:"poz_no"`
	Tanim           string  `json:"tanim"`
	Birim           string  `json:"birim"`
	Miktar          float64 `json:"miktar"`
	BirimFiyat      float64 `json:"birim_fiyat"`
	ParaBirimi      string  `json:"para_birimi"`
	Aciklama        string  `json:"aciklama"`
	Sira            int     `json:"sira"`
	WorkItemID      *string `json:"work_item_id"`
	SubcontractorAd *string `json:"subcontractor_adi"`

	MalzemeBirimFiyat *float64     `json:"malzeme_birim_fiyat"`
	IscilikBirimFiyat *float64     `json:"iscilik_birim_fiyat"`
	Assignments       []Assignment `json:"assignments"`
	// Anlaşılan birim fiyat: tek anlaşma ya da malzeme + işçilik ikisi de belliyse.
	AgreedUnitPrice *float64 `json:"agreed_unit_price"`
}

// List — proje keşif kalemlerini kategori/sıra sırasıyla döner.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT psi.id, psi.project_id, psi.kategori, COALESCE(psi.poz_no,''), psi.tanim,
		       psi.birim, psi.miktar, psi.birim_fiyat, COALESCE(psi.para_birimi,'TRY'),
		       COALESCE(psi.aciklama,''), psi.sira, wi.id, s.company_name,
		       psi.malzeme_birim_fiyat::float8, psi.iscilik_birim_fiyat::float8, wi.unit_price::float8
		FROM project_survey_items psi
		LEFT JOIN work_items wi ON wi.id = psi.work_item_id AND wi.deleted_at IS NULL
		LEFT JOIN subcontractors s ON s.id = wi.subcontractor_id
		WHERE psi.project_id=$1
		ORDER BY psi.kategori, psi.sira, psi.tanim`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()

	items := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.ProjectID, &it.Kategori, &it.PozNo, &it.Tanim,
			&it.Birim, &it.Miktar, &it.BirimFiyat, &it.ParaBirimi, &it.Aciklama, &it.Sira,
			&it.WorkItemID, &it.SubcontractorAd, &it.MalzemeBirimFiyat, &it.IscilikBirimFiyat, &it.AgreedUnitPrice); err != nil {
			httpx.Internal(w, r)
			return
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, r)
		return
	}

	prices := false
	if uid, ok := auth.UserIDFrom(r.Context()); ok {
		if prices, err = h.eval.Can(r.Context(), uid, &pid, pricePerm); err != nil {
			httpx.Internal(w, r)
			return
		}
	}
	atamalar, err := Assignments(r.Context(), h.db, pid, prices)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	for i := range items {
		items[i].Assignments = atamalar[items[i].ID]
		if !prices {
			items[i].AgreedUnitPrice = nil
		} else if items[i].WorkItemID == nil {
			items[i].AgreedUnitPrice = agreedFromParts(items[i].Assignments)
		}
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// Create — yeni kalem ekler.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}

	var body Item
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	if body.Tanim == "" || body.Kategori == "" {
		httpx.ValidationFailed(w, r, map[string]string{
			"tanim":    "Boş bırakılamaz",
			"kategori": "Boş bırakılamaz",
		})
		return
	}
	if body.Birim == "" {
		body.Birim = "adet"
	}
	if body.ParaBirimi == "" {
		body.ParaBirimi = "TRY"
	}

	total, mal, isc := SplitPrice(body.BirimFiyat, body.MalzemeBirimFiyat, body.IscilikBirimFiyat)

	var id string
	err = h.db.QueryRow(r.Context(), `
		INSERT INTO project_survey_items
		    (project_id, kategori, poz_no, tanim, birim, miktar, birim_fiyat, para_birimi, aciklama, sira,
		     malzeme_birim_fiyat, iscilik_birim_fiyat)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id`,
		pid, body.Kategori, nilStr(body.PozNo), body.Tanim,
		body.Birim, money.Round2(body.Miktar), total, body.ParaBirimi,
		nilStr(body.Aciklama), body.Sira, mal, isc,
	).Scan(&id)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

// Update — kalemi günceller.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	itemID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz kalem ID.", nil)
		return
	}

	var body Item
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}

	total, mal, isc := SplitPrice(body.BirimFiyat, body.MalzemeBirimFiyat, body.IscilikBirimFiyat)
	tag, err := h.db.Exec(r.Context(), `
		UPDATE project_survey_items SET
		    kategori=COALESCE(NULLIF($3,''), kategori),
		    poz_no=$4, tanim=COALESCE(NULLIF($5,''), tanim),
		    birim=COALESCE(NULLIF($6,''), birim),
		    miktar=$7, birim_fiyat=$8,
		    para_birimi=COALESCE(NULLIF($9,''), para_birimi),
		    aciklama=$10, sira=$11,
		    malzeme_birim_fiyat=$12, iscilik_birim_fiyat=$13, updated_at=NOW()
		WHERE id=$1 AND project_id=$2`,
		itemID, pid,
		body.Kategori, nilStr(body.PozNo), body.Tanim,
		body.Birim, money.Round2(body.Miktar), total, body.ParaBirimi,
		nilStr(body.Aciklama), body.Sira, mal, isc,
	)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Kalem bulunamadı.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Delete — kalemi siler.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	itemID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz kalem ID.", nil)
		return
	}

	tag, err := h.db.Exec(r.Context(), `
		DELETE FROM project_survey_items WHERE id=$1 AND project_id=$2`, itemID, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Kalem bulunamadı.", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func nilStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// DownloadTemplate — kullanıcının indirip doldurup ImportItems'a geri
// yükleyebileceği .xlsx şablonu (bkz. template.go).
func (h *Handler) DownloadTemplate(w http.ResponseWriter, r *http.Request) {
	data, err := BuildImportTemplateXLSX()
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="proje-kesfi-sablonu.xlsx"`)
	w.Write(data)
}

// ImportItems — .xlsx/.csv dosyasından toplu keşif kalemi ekler (bkz.
// import.go). Her kategori kendi mevcut en yüksek sira'sından devam eder;
// kategori ya da tanım boş olan satırlar atlanır ve nedeniyle raporlanır.
func (h *Handler) ImportItems(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Dosya çözümlenemedi (boyut sınırı 10 MB).", nil)
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"file": "dosya alanı zorunlu"})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	rows, err := parseImport(hdr.Filename, data)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Dosya okunamadı: "+err.Error(), nil)
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	// mode=replace: atanmamış mevcut kalemler aynı tx içinde silinir; hata
	// olursa hiçbir şey değişmez.
	deleted, kept := 0, 0
	if r.URL.Query().Get("mode") == "replace" {
		if !hasImportableRow(rows) {
			httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation,
				"Dosyada içe aktarılabilir satır yok; mevcut kalemler silinmedi.", nil)
			return
		}
		if deleted, kept, err = h.deleteUnassigned(r.Context(), tx, r, pid); err != nil {
			httpx.Internal(w, r)
			return
		}
	}

	nextSira := map[string]int{} // kategori bazında devam eden sıra numarası
	created := 0
	var skipped []string
	for i, row := range rows {
		kategori := strings.TrimSpace(row.Kategori)
		tanim := strings.TrimSpace(row.Tanim)
		if kategori == "" || tanim == "" {
			skipped = append(skipped, fmt.Sprintf("satır %d: kategori/tanım boş", i+2))
			continue
		}
		if _, ok := nextSira[kategori]; !ok {
			var maxSira *int
			if err := tx.QueryRow(r.Context(),
				`SELECT MAX(sira) FROM project_survey_items WHERE project_id=$1 AND kategori=$2`,
				pid, kategori).Scan(&maxSira); err != nil {
				httpx.Internal(w, r)
				return
			}
			if maxSira != nil {
				nextSira[kategori] = *maxSira + 1
			}
		}
		birim := strings.TrimSpace(row.Birim)
		if birim == "" {
			birim = "adet"
		}
		paraBirimi := strings.TrimSpace(row.ParaBirimi)
		if paraBirimi == "" {
			paraBirimi = "TRY"
		}
		total, mal, isc := SplitPrice(row.BirimFiyat, row.Malzeme, row.Iscilik)
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO project_survey_items
			    (project_id, kategori, poz_no, tanim, birim, miktar, birim_fiyat, para_birimi, aciklama, sira,
			     malzeme_birim_fiyat, iscilik_birim_fiyat)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			pid, kategori, nilStr(strings.TrimSpace(row.PozNo)), tanim,
			birim, money.Round2(row.Miktar), total, paraBirimi,
			nilStr(strings.TrimSpace(row.Aciklama)), nextSira[kategori], mal, isc,
		); err != nil {
			httpx.Internal(w, r)
			return
		}
		nextSira[kategori]++
		created++
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"created": created, "skipped": skipped, "deleted": deleted, "kept": kept,
	})
}

// hasImportableRow — kategori ve tanımı dolu en az bir satır var mı.
func hasImportableRow(rows []importedRow) bool {
	for _, row := range rows {
		if strings.TrimSpace(row.Kategori) != "" && strings.TrimSpace(row.Tanim) != "" {
			return true
		}
	}
	return false
}
