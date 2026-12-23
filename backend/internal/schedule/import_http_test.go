package schedule

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Önizleme yalnızca çözümler; veritabanı gerektirmez (pool nil).
func TestImportPreviewCSVReturnsPlanWithoutWriting(t *testing.T) {
	csv := "Kod,Faaliyet,Süre (gün),Başlama günü,Bitiş günü,Öncüller\n" +
		"H1,Mobilizasyon,8,1,8,\n" +
		"IZA,Temel yalıtım,3,6,8,H1 BB-3\n"

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "plan.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte(csv))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/projects/x/schedule/import/preview", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	h := &Handler{}
	h.ImportPreviewHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("200 bekleniyordu: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Plan struct {
			Activities []struct {
				Code string `json:"code"`
			} `json:"activities"`
			Summary struct {
				Activities int `json:"activities"`
				Errors     int `json:"errors"`
			} `json:"summary"`
		} `json:"plan"`
		CanApply bool `json:"can_apply"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("yanıt çözümlenemedi: %v\n%s", err, rec.Body.String())
	}
	if resp.Plan.Summary.Activities != 2 || len(resp.Plan.Activities) != 2 {
		t.Fatalf("2 faaliyet bekleniyordu: %s", rec.Body.String())
	}
	if !resp.CanApply || resp.Plan.Summary.Errors != 0 {
		t.Fatalf("temiz dosyada can_apply=true olmalı: %s", rec.Body.String())
	}
}

func TestImportPreviewRejectsMissingHeader(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "bos.csv")
	_, _ = fw.Write([]byte("bir,iki\nüç,dört\n"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/projects/x/schedule/import/preview", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	(&Handler{}).ImportPreviewHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "başlık") {
		t.Fatalf("başlıksız dosya 422 ve açıklama ile reddedilmeli: %d %s", rec.Code, rec.Body.String())
	}
}
