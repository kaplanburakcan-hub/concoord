package schedule

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/schedule/importer"
)

var (
	// ErrImportInvalid — içe aktarma planında kayda engel (hata seviyesinde) sorun var.
	ErrImportInvalid = errors.New("içe aktarma planında hatalar var")
	// ErrImportEmpty — dosyada hiç faaliyet yok.
	ErrImportEmpty = errors.New("dosyada faaliyet yok")
)

// maxWeight — schedule_items.weight numeric(18,4) sınırı (migration 000107).
const maxWeight = 99_999_999_999_999.0

// ImportResult — kaydedilen planın özeti.
type ImportResult struct {
	Phases        int `json:"phases"`
	Activities    int `json:"activities"`
	LogicLinks    int `json:"logic_links"`
	ResourceLinks int `json:"resource_links"`
}

// ApplyImport — doğrulanmış planı iş programına yazar. Kurallar:
//   - plan hata içermemeli (önizlemede can_apply=true);
//   - mevcut iş programı varsa plan.Replace gerekir (yoksa ErrScheduleNotEmpty);
//   - faz kökleri "FAZ-nn", faaliyetler R4 kodunu WBS kodu olarak alır;
//   - tüm yazma tek transaction'da; tek audit kaydı (kalem başına değil).
//
// Planlanan tarihler hem planned_* hem baseline_* alanlarına yazılır: arayüz,
// Gantt ve S-eğrisi baseline_* okur. Kaydırma ayrıştırıcıda yapılır.
func (h *Handler) ApplyImport(ctx context.Context, projectID, actorID uuid.UUID, plan *importer.Plan) (ImportResult, error) {
	var res ImportResult
	if plan.Summary.Errors > 0 {
		return res, ErrImportInvalid
	}
	if len(plan.Activities) == 0 {
		return res, ErrImportEmpty
	}
	n, err := h.scheduleItemCount(ctx, projectID)
	if err != nil {
		return res, err
	}
	if n > 0 && !plan.Replace {
		return res, ErrScheduleNotEmpty
	}

	// Faz sırası (ilk görülme sırası) ve faz ağırlıkları (faaliyet maliyetlerinin toplamı).
	var phaseOrder []string
	phaseWeight := map[string]float64{}
	for _, a := range plan.Activities {
		if a.Phase == "" {
			continue
		}
		if _, seen := phaseWeight[a.Phase]; !seen {
			phaseOrder = append(phaseOrder, a.Phase)
		}
		phaseWeight[a.Phase] += costOf(a)
	}
	for _, a := range plan.Activities {
		if costOf(a) > maxWeight {
			return res, fmt.Errorf("faaliyet %s maliyeti çok büyük (%.0f)", a.Code, costOf(a))
		}
	}
	for _, name := range phaseOrder {
		if phaseWeight[name] > maxWeight {
			return res, fmt.Errorf("faz %q maliyeti çok büyük (%.0f)", name, phaseWeight[name])
		}
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx)

	var removed int64
	if plan.Replace {
		if removed, err = clearSchedule(ctx, tx, projectID); err != nil {
			return res, err
		}
	}

	phaseID := map[string]uuid.UUID{}
	for i, name := range phaseOrder {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO schedule_items (project_id, parent_id, wbs_code, name, sort_order, weight, progress_source)
			VALUES ($1, NULL, $2, $3, $4, $5, 'manual')
			RETURNING id`, projectID, fmt.Sprintf("FAZ-%02d", i+1), name, i, phaseWeight[name],
		).Scan(&id); err != nil {
			return res, mapImportErr(err)
		}
		phaseID[name] = id
		res.Phases++
	}

	actID := map[string]uuid.UUID{}
	for i, a := range plan.Activities {
		var parent *uuid.UUID
		if id, ok := phaseID[a.Phase]; ok {
			parent = &id
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO schedule_items (
				project_id, parent_id, wbs_code, name, sort_order, weight, progress_source,
				source_code, activity_type, team, quantity, unit, base_productivity,
				crew_size, duration_days, planned_start, planned_finish,
				baseline_start, baseline_finish)
			VALUES ($1,$2,$3,$4,$5,$6,$16,
				$3, NULLIF($7,''), NULLIF($8,''), $9, NULLIF($10,''), $11,
				$12, $13, NULLIF($14,'')::date, NULLIF($15,'')::date,
				NULLIF($14,'')::date, NULLIF($15,'')::date)
			RETURNING id`,
			projectID, parent, a.Code, a.Name, i, costOf(a),
			a.Type, a.Team, a.Quantity, a.Unit, a.Productivity,
			a.CrewSize, a.DurationDays, a.PlannedStart, a.PlannedFinish, progressSource(a),
		).Scan(&id); err != nil {
			return res, mapImportErr(err)
		}
		if a.PozID != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO schedule_item_pozlar (schedule_item_id, poz_id) VALUES ($1,$2)
				ON CONFLICT DO NOTHING`, id, a.PozID,
			); err != nil {
				return res, err
			}
		}
		actID[a.Code] = id
		res.Activities++
	}

	// Faz satırları alt faaliyetlerin en erken başlangıç ve en geç bitişini alır.
	if _, err := tx.Exec(ctx, `
		UPDATE schedule_items p SET
			planned_start = c.s, planned_finish = c.f, baseline_start = c.s, baseline_finish = c.f
		FROM (
			SELECT parent_id, min(planned_start) AS s, max(planned_finish) AS f
			FROM schedule_items WHERE project_id = $1 AND parent_id IS NOT NULL AND deleted_at IS NULL
			GROUP BY parent_id
		) c
		WHERE p.id = c.parent_id`, projectID,
	); err != nil {
		return res, err
	}

	for _, a := range plan.Activities {
		for _, l := range a.Links {
			if l.Redundant {
				continue
			}
			var pct *float64
			if l.LagPct != nil {
				v := *l.LagPct
				pct = &v
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO schedule_dependencies (predecessor_id, successor_id, dep_type, lag_days, lag_percent, link_kind)
				VALUES ($1,$2,$3,$4,$5,$6)`,
				actID[l.Pred], actID[a.Code], l.DepType, l.Lag, pct, l.Kind,
			); err != nil {
				return res, mapImportErr(err)
			}
			if l.Kind == importer.KindResource {
				res.ResourceLinks++
			} else {
				res.LogicLinks++
			}
		}
	}

	source := plan.Source
	if source == "" {
		source = "excel_ice_aktarma"
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: actorID.String(), Entity: "schedule_items", EntityID: projectID.String(), Action: audit.ActionInsert,
		After: map[string]any{
			"kaynak": source, "silinen_kalem": removed, "faz": res.Phases, "faaliyet": res.Activities,
			"mantik_baglantisi": res.LogicLinks, "kaynak_baglantisi": res.ResourceLinks,
		},
		IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		return res, err
	}

	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	return res, nil
}

func progressSource(a importer.Activity) string {
	if a.PozID != "" {
		return "derived"
	}
	return "manual"
}

func costOf(a importer.Activity) float64 {
	if a.Cost == nil {
		return 0
	}
	return *a.Cost
}

// mapImportErr — eşzamanlı bir içe aktarmanın WBS kodu çakışması (23505) 409 olur.
func mapImportErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: %s", ErrConflict, pgErr.Detail)
	}
	return err
}
