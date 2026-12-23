package schedule

import (
	"errors"
	"io"
	"net/http"

	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/schedule/importer"
)

const maxScheduleImportBytes = 10 << 20

// readImportPlan — "file" alanındaki dosyayı okur ve çözümler. Hata durumunda
// yanıtı yazar ve false döner.
func readImportPlan(w http.ResponseWriter, r *http.Request) (*importer.Plan, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxScheduleImportBytes+(1<<20))
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Dosya çözümlenemedi (sınır 10 MB).", nil)
		return nil, false
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"file": "dosya alanı zorunlu (.xlsx veya .csv)"})
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxScheduleImportBytes))
	if err != nil {
		httpx.Internal(w, r)
		return nil, false
	}
	rows, err := importer.ReadRows(hdr.Filename, data)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Dosya okunamadı: "+err.Error(), nil)
		return nil, false
	}
	plan, err := importer.Parse(rows)
	if err != nil {
		httpx.Error(w, r, http.StatusUnprocessableEntity, httpx.CodeValidation, err.Error(), nil)
		return nil, false
	}
	return plan, true
}

// POST /projects/{projectID}/schedule/import/preview — Excel (İş Programı sayfası)
// veya CSV dosyasını çözümler ve doğrular. VERİTABANINA YAZMAZ; yanıt kaydedilecek
// planın önizlemesidir. can_apply=false ise hatalar giderilmeden kayıt yapılmaz.
func (h *Handler) ImportPreviewHTTP(w http.ResponseWriter, r *http.Request) {
	plan, ok := readImportPlan(w, r)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"plan":      plan,
		"can_apply": plan.Summary.Errors == 0,
	})
}

// POST /projects/{projectID}/schedule/import/apply — aynı dosyayı yeniden çözümleyip
// doğrular ve iş programına yazar. Önizlemeye güvenilmez: sunucu kendi doğrulamasını
// yapar. Mevcut bir iş programı varsa 409 döner.
func (h *Handler) ImportApplyHTTP(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	plan, ok := readImportPlan(w, r)
	if !ok {
		return
	}
	res, err := h.ApplyImport(r.Context(), pid, uid, plan)
	switch {
	case errors.Is(err, ErrImportInvalid):
		httpx.Error(w, r, http.StatusUnprocessableEntity, httpx.CodeValidation,
			"Dosyada kayda engel hatalar var; önce önizlemedeki hataları giderin.", nil)
	case errors.Is(err, ErrImportEmpty):
		httpx.Error(w, r, http.StatusUnprocessableEntity, httpx.CodeValidation, "Dosyada faaliyet yok.", nil)
	case err != nil:
		writeErr(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, res)
	}
}
