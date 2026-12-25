package schedule

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
)

// testdata/*.reader.json: tools/schedule-reader'ın örnek dosyalar için çıktısı.
func loadReaderFixture(t *testing.T, name string) *filePlan {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name + ".reader.json")
	if err != nil {
		t.Fatal(err)
	}
	var res readerResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	plan, err := buildFilePlan(&res)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestBuildFilePlanKeepsTreeFieldsAndAssignments(t *testing.T) {
	for _, name := range []string{"sample-msproject.xml", "sample.xer", "sample-p6.xml"} {
		p := loadReaderFixture(t, name)
		if len(p.Items) != 3 || p.Summary.Summaries != 1 || p.Summary.Activities != 2 || p.Summary.Relations != 1 {
			t.Fatalf("%s: beklenmeyen özet: %+v", name, p.Summary)
		}
		child := p.Items[1]
		if !child.HasParent || child.ParentUID != p.Items[0].UID || child.Name != "Kazı" {
			t.Fatalf("%s: ağaç ya da Türkçe karakter bozuk: %+v", name, child)
		}
		if child.Start != "2027-01-05" || len(child.Assignments) != 1 {
			t.Fatalf("%s: tarih/atama eksik: %+v", name, child)
		}
		hasBlok := false
		for _, c := range p.Columns {
			if c.Label == "Blok" {
				hasBlok = child.Attributes[c.Key] == "Blok A"
			}
		}
		if !hasBlok {
			t.Fatalf("%s: özel alan (Blok) korunmalı: %+v", name, child.Attributes)
		}
		if h, _ := child.Attributes["_work_hours"].(float64); h != 160 {
			t.Fatalf("%s: adam-saat 160 olmalı: %v", name, child.Attributes["_work_hours"])
		}
	}
}

// Gerçek PostgreSQL ister (000110 dahil).
func TestApplyFileWritesAndReplaces(t *testing.T) {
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
	s := uuid.NewString()[:8]
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, full_name, password_hash, username)
		VALUES ($1,'Test','x',$2) RETURNING id`, s+"@test.local", "u"+s).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO projects (code, name) VALUES ($1,'Dosya testi') RETURNING id`,
		"F"+s).Scan(&projectID); err != nil {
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
	plan := loadReaderFixture(t, "sample-msproject.xml")
	file := scheduleFile{Name: "a.xml", Format: "xml", Content: []byte("<x/>")}
	if _, err := h.applyFile(ctx, projectID, userID, file, plan, false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.applyFile(ctx, projectID, userID, file, plan, false); err != ErrScheduleNotEmpty {
		t.Fatalf("onaysız ikinci yükleme reddedilmeli: %v", err)
	}
	if _, err := h.applyFile(ctx, projectID, userID, file, plan, true); err != nil {
		t.Fatal(err)
	}

	items, err := h.ListItems(ctx, projectID)
	if err != nil || len(items) != 3 {
		t.Fatalf("3 kalem: %d %v", len(items), err)
	}
	var kazi *ItemDTO
	for i := range items {
		if items[i].Name == "Kazı" {
			kazi = &items[i]
		}
	}
	if kazi == nil || !kazi.Imported || kazi.ParentID == nil || kazi.BaselineStart == nil ||
		kazi.Attributes["_cost"] != float64(25000) || len(kazi.Assignments) != 1 || kazi.Progress != 50 {
		t.Fatalf("kalem alanları eksik: %+v", kazi)
	}
	cols, err := h.Columns(ctx, projectID)
	if err != nil || len(cols) == 0 {
		t.Fatalf("sütunlar: %d %v", len(cols), err)
	}
	if _, err := h.DeleteSchedule(ctx, projectID, userID); err != nil {
		t.Fatal(err)
	}
	if cols, err := h.Columns(ctx, projectID); err != nil || len(cols) != 0 {
		t.Fatalf("program silinince sütun kalmamalı: %d %v", len(cols), err)
	}
}
