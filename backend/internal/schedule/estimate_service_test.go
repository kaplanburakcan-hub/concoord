package schedule

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/schedule/estimate"
)

// Gerçek PostgreSQL ister; normlar migration 000066 ile yüklüdür.
func TestEstimateFromSurveyApplies(t *testing.T) {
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
		INSERT INTO projects (code, name) VALUES ($1, 'Öngörü testi') RETURNING id`, "E"+suffix).Scan(&projectID); err != nil {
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
	for i, it := range []struct {
		kat, tanim, birim string
		miktar            float64
	}{
		{"Betonarme", "Kazı işleri", "m3", 5000},
		{"Betonarme", "Grobeton", "m3", 200},
		{"Betonarme", "Temel betonu", "m3", 900},
		{"Mimari", "Eşleşmeyen özel iş", "takım", 1},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO project_survey_items (project_id, kategori, tanim, birim, miktar, birim_fiyat, sira)
			VALUES ($1,$2,$3,$4,$5,100,$6)`, projectID, it.kat, it.tanim, it.birim, it.miktar, i); err != nil {
			t.Fatal(err)
		}
	}

	h := NewHandler(pool, audit.NewRecorder(pool, slog.Default()))
	res, norms, err := h.BuildEstimate(ctx, projectID,
		estimate.Params{Start: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC), HoursPerDay: 9, DaysPerWeek: 6}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(norms) == 0 || res.Summary.Items != 4 || res.Summary.Matched != 3 || res.Summary.NoDuration != 1 {
		t.Fatalf("beklenmeyen özet: %+v (norm=%d)", res.Summary, len(norms))
	}
	out, err := h.ApplyImport(ctx, projectID, userID, estimatePlan(res))
	if err != nil {
		t.Fatal(err)
	}
	if out.Phases != 2 || out.Activities != 4 || out.LogicLinks != 2 {
		t.Fatalf("beklenmeyen kayıt: %+v", out)
	}
	var dated int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM schedule_items
		WHERE project_id=$1 AND baseline_start IS NOT NULL AND baseline_finish IS NOT NULL`, projectID).Scan(&dated); err != nil || dated != 4 {
		t.Fatalf("3 faaliyet + 1 faz tarihli olmalı: %d %v", dated, err)
	}
}
