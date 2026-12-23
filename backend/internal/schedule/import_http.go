package schedule

import (
	"io"
	"net/http"

	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/schedule/importer"
)

const maxScheduleImportBytes = 10 << 20

// POST /projects/{projectID}/schedule/import/preview — Excel (İş Programı sayfası)
// veya CSV dosyasını çözümler ve doğrular. VERİTABANINA YAZMAZ; yanıt kaydedilecek
// planın önizlemesidir. can_apply=false ise hatalar giderilmeden kayıt yapılmaz.
func (h *Handler) ImportPreviewHTTP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxScheduleImportBytes+(1<<20))
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Dosya çözümlenemedi (sınır 10 MB).", nil)
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"file": "dosya alanı zorunlu (.xlsx veya .csv)"})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxScheduleImportBytes))
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	rows, err := importer.ReadRows(hdr.Filename, data)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Dosya okunamadı: "+err.Error(), nil)
		return
	}
	plan, err := importer.Parse(rows)
	if err != nil {
		httpx.Error(w, r, http.StatusUnprocessableEntity, httpx.CodeValidation, err.Error(), nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"plan":      plan,
		"can_apply": plan.Summary.Errors == 0,
	})
}
