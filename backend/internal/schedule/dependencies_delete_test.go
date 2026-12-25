package schedule

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
)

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
