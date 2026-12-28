package survey

// Gerçek PostgreSQL ister; TEST_DATABASE_URL yoksa atlanır (CI'da tanımlı).

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/rbac"
)

func TestBulkDeleteAndReplaceImport(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tanımlı değil")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	newProject := func(code string) string {
		var id string
		if err := pool.QueryRow(ctx,
			`INSERT INTO projects (code, name) VALUES ($1, $1) RETURNING id`, code).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	pid, other := newProject("TEST-KESIF-"+uuid.NewString()), newProject("TEST-KESIF-"+uuid.NewString())
	for _, p := range []string{pid, pid, other} {
		if _, err := pool.Exec(ctx, `INSERT INTO project_survey_items (project_id, kategori, tanim)
			VALUES ($1, 'Kaba Yapı', 'eski')`, p); err != nil {
			t.Fatal(err)
		}
	}
	count := func(p string) (n int) {
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM project_survey_items WHERE project_id=$1`, p).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	h := NewHandler(pool, audit.NewRecorder(pool, slog.New(slog.NewTextHandler(io.Discard, nil))), rbac.NewEvaluator(pool))
	router := chi.NewRouter()
	router.Delete("/{projectID}", h.DeleteAll)
	router.Post("/{projectID}", h.ImportItems)

	upload := func(csv, mode string) *httptest.ResponseRecorder {
		body := &bytes.Buffer{}
		mw := multipart.NewWriter(body)
		fw, _ := mw.CreateFormFile("file", "kesif.csv")
		fw.Write([]byte(csv))
		mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/"+pid+"?mode="+mode, body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	const header = "Kategori,Poz No,Tanım,Birim,Miktar,Birim Fiyat\n"

	// İçe aktarılacak satır yoksa replace hiçbir şeyi silmez.
	if w := upload(header, "replace"); w.Code != http.StatusBadRequest || count(pid) != 2 {
		t.Fatalf("boş dosya: kod=%d kalem=%d", w.Code, count(pid))
	}
	// append eskiyi korur.
	if w := upload(header+"Mekanik,1,yeni,ad,1,10\n", "append"); w.Code != http.StatusOK || count(pid) != 3 {
		t.Fatalf("append: kod=%d kalem=%d %s", w.Code, count(pid), w.Body)
	}
	// replace yalnızca bu projenin kalemlerini değiştirir.
	if w := upload(header+"Mekanik,1,yeni,ad,1,10\n", "replace"); w.Code != http.StatusOK || count(pid) != 1 || count(other) != 1 {
		t.Fatalf("replace: kod=%d kalem=%d diğer=%d %s", w.Code, count(pid), count(other), w.Body)
	}

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/"+pid, nil))
	var res struct{ Deleted, Kept int }
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err, w.Body.String())
	}
	if count(pid) != 0 || count(other) != 1 {
		t.Fatalf("tümünü sil: kalem=%d diğer=%d %s", count(pid), count(other), w.Body)
	}
	var audits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs
		WHERE entity='project_survey_items' AND entity_id=$1 AND action='DELETE'`, pid).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 2 {
		t.Fatalf("audit kaydı = %d, beklenen 2", audits)
	}
}
