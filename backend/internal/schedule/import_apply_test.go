package schedule

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/schedule/importer"
	"github.com/ipks/ipks/backend/internal/tabular"
)

// Gerçek PostgreSQL ister; TEST_DATABASE_URL yoksa atlanır. Şema migration'larla
// (000106 dahil) kurulmuş olmalıdır.
func TestApplyImportWritesTreeAndLinks(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tanımlı değil")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	var userID, projectID uuid.UUID
	suffix := uuid.NewString()[:8]
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, full_name, password_hash, username)
		VALUES ($1, 'Test', 'x', $2) RETURNING id`, suffix+"@test.local", "u"+suffix).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO projects (code, name) VALUES ($1, 'İçe aktarma testi') RETURNING id`, "T"+suffix).Scan(&projectID); err != nil {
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

	rows := tabular.Rows{
		{"Kod", "Faaliyet", "Bölge", "Miktar", "Birim", "Baz verim", "Kişi", "Süre (gün)", "Başlama günü", "Bitiş günü", "Başlama tarihi", "Bitiş tarihi", "Öncüller", "Ekip", "Keşif bedeli", "Tip"},
		{"1. Hazırlık"},
		{"H1", "Mobilizasyon", "Genel", "", "", "", "10", "8", "1", "8", "46392", "46399", "", "Genel", "1000", "H"},
		{"IZA", "Temel yalıtım", "1108-A", "1384", "m²", "30", "12", "3", "6", "8", "46397", "46399", "H1 BB-3", "Yalıtımcı", "2000", "BA"},
		{"FDA", "Donatı", "1108-A", "63.3", "ton", "0.45", "32", "3", "7", "9", "46398", "46400", "IZA BaBa+1, [IZA BB]", "Demirci", "", "BA"},
	}
	plan, err := importer.Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	// SS (BaBa) mantık + FS (BB) kaynak sırası: farklı türler, ikisi de kaydedilir.
	if plan.Summary.Errors != 0 || plan.Summary.ResourceLinks != 1 {
		t.Fatalf("SS + FS kaynak sırası hatasız ve 1 kaynak bağlantısı olmalı: %+v", plan.Summary)
	}

	rec := audit.NewRecorder(pool, slog.Default())
	h := NewHandler(pool, rec)

	res, err := h.ApplyImport(ctx, projectID, userID, plan)
	if err != nil {
		t.Fatalf("kayıt başarısız: %v", err)
	}
	if res.Phases != 1 || res.Activities != 3 || res.LogicLinks != 2 || res.ResourceLinks != 1 {
		t.Fatalf("beklenmeyen özet: %+v", res)
	}

	var n int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM schedule_items WHERE project_id=$1 AND deleted_at IS NULL AND source_code IS NOT NULL`,
		projectID).Scan(&n); err != nil || n != 3 {
		t.Fatalf("3 faaliyet yazılmalı: n=%d err=%v", n, err)
	}

	// IZA faz içinde, planlanan tarih R4 seri numarasından
	var parentIsPhase bool
	var start string
	if err := pool.QueryRow(ctx, `
		SELECT (p.wbs_code='FAZ-01'), to_char(s.planned_start,'YYYY-MM-DD')
		FROM schedule_items s JOIN schedule_items p ON p.id = s.parent_id
		WHERE s.project_id=$1 AND s.wbs_code='IZA'`, projectID).Scan(&parentIsPhase, &start); err != nil {
		t.Fatal(err)
	}
	if !parentIsPhase || start != "2027-01-10" {
		t.Fatalf("IZA faz altında ve 2027-01-10 başlamalı: faz=%v tarih=%s", parentIsPhase, start)
	}

	// Arayüz/Gantt baseline_* okur: faaliyet ve faz tarihleri orada da dolu olmalı.
	var bs, bf, phaseStart string
	if err := pool.QueryRow(ctx, `
		SELECT to_char(s.baseline_start,'YYYY-MM-DD'), to_char(s.baseline_finish,'YYYY-MM-DD'),
		       to_char(p.baseline_start,'YYYY-MM-DD')
		FROM schedule_items s JOIN schedule_items p ON p.id = s.parent_id
		WHERE s.project_id=$1 AND s.wbs_code='IZA'`, projectID).Scan(&bs, &bf, &phaseStart); err != nil {
		t.Fatal(err)
	}
	if bs != "2027-01-10" || bf != "2027-01-12" || phaseStart != "2027-01-05" {
		t.Fatalf("baseline tarihleri yazılmalı: %s %s faz=%s", bs, bf, phaseStart)
	}

	var lag int
	var depType, kind string
	if err := pool.QueryRow(ctx, `
		SELECT sd.lag_days, sd.dep_type, sd.link_kind FROM schedule_dependencies sd
		JOIN schedule_items p ON p.id=sd.predecessor_id JOIN schedule_items s ON s.id=sd.successor_id
		WHERE p.project_id=$1 AND p.wbs_code='H1' AND s.wbs_code='IZA'`, projectID).Scan(&lag, &depType, &kind); err != nil {
		t.Fatal(err)
	}
	if lag != -3 || depType != "FS" || kind != "logic" {
		t.Fatalf("H1→IZA FS-3 mantık olmalı: %d %s %s", lag, depType, kind)
	}

	// Mevcut kalem varken ikinci kayıt reddedilmeli.
	if _, err := h.ApplyImport(ctx, projectID, userID, plan); err != ErrScheduleNotEmpty {
		t.Fatalf("ikinci kayıt ErrScheduleNotEmpty olmalı: %v", err)
	}
}

// Kayda engel hata varsa ApplyImport veritabanına dokunmadan reddeder (pool nil).
func TestApplyImportRejectsInvalidPlanBeforeDB(t *testing.T) {
	rows := tabular.Rows{
		{"Kod", "Faaliyet", "Süre (gün)", "Öncüller"},
		{"A1", "Birinci", "2", "B1 BB"},
		{"B1", "İkinci", "2", "A1 BB"},
	}
	plan, err := importer.Parse(rows)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Errors == 0 {
		t.Fatal("döngü hata üretmeliydi")
	}
	_, err = (&Handler{}).ApplyImport(context.Background(), uuid.New(), uuid.New(), plan)
	if !errors.Is(err, ErrImportInvalid) {
		t.Fatalf("ErrImportInvalid bekleniyordu: %v", err)
	}
}

// Aynı çiftte SS ve FF birlikte olabilir; silerken yalnız istenen tür gider.
func TestDeleteDependencyRemovesOnlyRequestedType(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tanımlı değil")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	var userID, projectID, predID, succID uuid.UUID
	s := uuid.NewString()[:8]
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, full_name, password_hash, username)
		VALUES ($1,'Test','x',$2) RETURNING id`, s+"@test.local", "u"+s).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO projects (code, name) VALUES ($1,'Silme testi') RETURNING id`,
		"D"+s).Scan(&projectID); err != nil {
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
	for _, code := range []string{"P1", "S1"} {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO schedule_items (project_id, wbs_code, name) VALUES ($1,$2,$2) RETURNING id`,
			projectID, code).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if code == "P1" {
			predID = id
		} else {
			succID = id
		}
	}
	for _, dt := range []string{"SS", "FF"} {
		if _, err := pool.Exec(ctx, `INSERT INTO schedule_dependencies (predecessor_id, successor_id, dep_type, lag_days)
			VALUES ($1,$2,$3,0)`, predID, succID, dt); err != nil {
			t.Fatal(err)
		}
	}

	h := NewHandler(pool, audit.NewRecorder(pool, slog.Default()))
	if err := h.DeleteDependency(ctx, userID, predID, succID, "SS"); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := pool.QueryRow(ctx, `SELECT dep_type FROM schedule_dependencies WHERE predecessor_id=$1 AND successor_id=$2`,
		predID, succID).Scan(&left); err != nil || left != "FF" {
		t.Fatalf("yalnız SS silinmeli, FF kalmalı: %q %v", left, err)
	}
	if err := h.DeleteDependency(ctx, userID, predID, succID, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.DeleteDependency(ctx, userID, predID, succID, ""); err != ErrNotFound {
		t.Fatalf("kalmayan bağlantı için ErrNotFound beklenirdi: %v", err)
	}
}
