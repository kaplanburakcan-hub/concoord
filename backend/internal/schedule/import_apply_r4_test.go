package schedule

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/schedule/importer"
)

// Gerçek R4 dosyasını gerçek boyutta kaydeder (hacim, ağırlık sınırı, bağlantı sayısı).
// Müşteri verisi depoda tutulmaz. Çalıştırmak için:
//
//	TEST_DATABASE_URL=... IPKS_R4_XLSX=<dosya> go test ./internal/schedule -run R4 -v
func TestApplyImportR4File(t *testing.T) {
	url, path := os.Getenv("TEST_DATABASE_URL"), os.Getenv("IPKS_R4_XLSX")
	if url == "" || path == "" {
		t.Skip("TEST_DATABASE_URL veya IPKS_R4_XLSX tanımlı değil")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := importer.ReadRows(path, data)
	if err != nil {
		t.Fatal(err)
	}
	// R4 kararları: söküm = 21 gün; tarihler yer teslimi (2027-01-04) üzerinden.
	sokum, yer := 21, "2027-01-04"
	plan, err := importer.ParseWithOptions(rows, importer.Options{SokumGun: &sokum, YerTeslimi: &yer})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Errors != 0 {
		t.Fatalf("R4 kararlarıyla kayda engel hata kalmamalı: %+v", plan.Issues)
	}

	var userID, projectID uuid.UUID
	s := uuid.NewString()[:8]
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, full_name, password_hash, username)
		VALUES ($1,'Test','x',$2) RETURNING id`, s+"@test.local", "u"+s).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO projects (code, name) VALUES ($1,'R4 testi') RETURNING id`,
		"R"+s).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM projects WHERE id=$1`, projectID); err != nil {
			t.Errorf("test projesi silinemedi: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID); err != nil {
			t.Errorf("test kullanıcısı silinemedi: %v", err)
		}
	})

	h := NewHandler(pool, audit.NewRecorder(pool, slog.Default()))
	res, err := h.ApplyImport(ctx, projectID, userID, plan)
	if err != nil {
		t.Fatalf("R4 kaydı başarısız: %v", err)
	}
	t.Logf("kaydedilen: %+v", res)
	if res.Activities != plan.Summary.Activities || res.Phases != plan.Summary.Phases {
		t.Fatalf("kayıt sayıları plana uymuyor: %+v / %+v", res, plan.Summary)
	}
	if res.LogicLinks != plan.Summary.LogicLinks || res.ResourceLinks != plan.Summary.ResourceLinks {
		t.Fatalf("bağlantı sayıları plana uymuyor: %+v / %+v", res, plan.Summary)
	}
}
