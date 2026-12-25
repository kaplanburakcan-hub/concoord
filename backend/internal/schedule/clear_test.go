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

// Gerçek PostgreSQL ister (000109 dahil).
func TestReplaceAndDeleteSchedule(t *testing.T) {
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
		INSERT INTO projects (code, name) VALUES ($1, 'Silme testi') RETURNING id`, "D"+suffix).Scan(&projectID); err != nil {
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
	plan := &importer.Plan{Activities: []importer.Activity{
		{Code: "A", Name: "a", Phase: "F"},
		{Code: "B", Name: "b", Phase: "F", Links: []importer.Link{{Pred: "A", DepType: "FS", Kind: importer.KindLogic}}},
	}}
	if _, err := h.ApplyImport(ctx, projectID, userID, plan); err != nil {
		t.Fatal(err)
	}

	// Aynı WBS kodlarıyla yerine yazma.
	plan.Replace = true
	if _, err := h.ApplyImport(ctx, projectID, userID, plan); err != nil {
		t.Fatalf("yerine yazma başarısız: %v", err)
	}
	items, err := h.ListItems(ctx, projectID)
	if err != nil || len(items) != 3 {
		t.Fatalf("yalnız yeni 3 kalem kalmalı: %d %v", len(items), err)
	}
	deps, err := h.ListDependencies(ctx, projectID)
	if err != nil || len(deps) != 1 {
		t.Fatalf("silinen kalemlerin bağlantıları listelenmemeli: %d %v", len(deps), err)
	}

	n, err := h.DeleteSchedule(ctx, projectID, userID)
	if err != nil || n != 3 {
		t.Fatalf("3 kalem silinmeli: %d %v", n, err)
	}
	if _, err := h.DeleteSchedule(ctx, projectID, userID); err != ErrNotFound {
		t.Fatalf("boş program için ErrNotFound beklenir: %v", err)
	}
	plan.Replace = false
	if _, err := h.ApplyImport(ctx, projectID, userID, plan); err != nil {
		t.Fatalf("silme sonrası aynı kodlarla yazılabilmeli: %v", err)
	}
}
