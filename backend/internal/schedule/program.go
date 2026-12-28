package schedule

// İki iş programı türü: idareye sunulan (idari) ve sahada yürütülen
// (uygulama). Tür istekten (?program=) bağlama konur; proje bazlı sorgular
// ve eklemeler bağlamdaki türü kullanır.

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/rbac"
)

const (
	ProgramIdari    = "idari"
	ProgramUygulama = "uygulama"
)

const lockedMessage = "İdari iş programı onaylanmış ve kilitli. Değiştirmek için önce revizyon kilidini açın."

var (
	ErrSourceEmpty  = errors.New("kopyalanacak program boş")
	ErrProgramEmpty = errors.New("onaylanacak program boş")
)

type programKey struct{}

// WithProgram — bağlama program türünü koyar.
func WithProgram(ctx context.Context, program string) context.Context {
	return context.WithValue(ctx, programKey{}, program)
}

func programOf(ctx context.Context) string {
	if p, ok := ctx.Value(programKey{}).(string); ok {
		return p
	}
	return ProgramUygulama
}

// uygulamaPerm — uygulama programını görme izni (müşteri rolünde yoktur).
const uygulamaPerm = "schedule.view_uygulama"

// ProgramMiddleware — ?program=idari|uygulama. Boşsa uygulama; uygulama
// programını göremeyen kullanıcıya idari.
func (h *Handler) ProgramMiddleware(eval *rbac.Evaluator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := r.URL.Query().Get("program")
			switch p {
			case "", ProgramIdari, ProgramUygulama:
			default:
				httpx.ValidationFailed(w, r, map[string]string{"program": "idari veya uygulama olmalı"})
				return
			}
			ctx := context.WithValue(r.Context(), evaluatorKey{}, eval)
			// Kalem bazlı uçlarda proje kimliği yoktur; onlar yazma uçlarıdır.
			if pid, err := uuid.Parse(chi.URLParam(r, "projectID")); err == nil && p != ProgramIdari {
				ok, err := canSeeUygulama(ctx, pid)
				if err != nil {
					httpx.Internal(w, r)
					return
				}
				if !ok {
					if p == ProgramUygulama {
						httpx.Error(w, r, http.StatusForbidden, httpx.CodeForbidden, "Uygulama programını görme yetkiniz yok.", nil)
						return
					}
					p = ProgramIdari
				}
			}
			if p == "" {
				p = ProgramUygulama
			}
			next.ServeHTTP(w, r.WithContext(WithProgram(ctx, p)))
		})
	}
}

type evaluatorKey struct{}

func canSeeUygulama(ctx context.Context, projectID uuid.UUID) (bool, error) {
	eval, ok := ctx.Value(evaluatorKey{}).(*rbac.Evaluator)
	uid, hasUser := auth.UserIDFrom(ctx)
	if !ok || !hasUser {
		return false, nil
	}
	return eval.Can(ctx, uid, &projectID, uygulamaPerm)
}

// RequireUnlocked — proje bazlı yazma uçlarında kilitli idari programı
// baştan reddeder. Kalem bazlı uçları veritabanı tetikleyicisi korur.
func (h *Handler) RequireUnlocked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if programOf(r.Context()) == ProgramIdari {
			pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
			if err == nil {
				lock, err := h.lockInfo(r.Context(), pid)
				if err != nil {
					httpx.Internal(w, r)
					return
				}
				if lock != nil {
					httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, lockedMessage, nil)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// UygulamaOnly — otomatik oluşturma (keşiften, süreli öngörü) idari programda
// yoktur; idari program dosyadan yüklenir ya da elle düzenlenir.
func (h *Handler) UygulamaOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if programOf(r.Context()) == ProgramIdari {
			httpx.Error(w, r, http.StatusUnprocessableEntity, httpx.CodeValidation,
				"İdari programda otomatik oluşturma yoktur; dosyadan yükleyin ya da elle düzenleyin.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLockedErr(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "IPK01"
}

// LockDTO — idari programın onay bilgisi.
type LockDTO struct {
	LockedAt string `json:"locked_at"`
	LockedBy string `json:"locked_by"`
}

func (h *Handler) lockInfo(ctx context.Context, projectID uuid.UUID) (*LockDTO, error) {
	var d LockDTO
	err := h.pool.QueryRow(ctx, `
		SELECT to_char(l.locked_at,'YYYY-MM-DD'), COALESCE(u.full_name, '')
		FROM schedule_locks l LEFT JOIN users u ON u.id = l.locked_by
		WHERE l.project_id = $1`, projectID).Scan(&d.LockedAt, &d.LockedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// Lock — idari programı onaylar: o anki hâlini revizyon olarak dondurur ve
// değişikliğe kapatır.
func (h *Handler) Lock(ctx context.Context, projectID, actorID uuid.UUID, note *string) error {
	ctx = WithProgram(ctx, ProgramIdari)
	n, err := h.scheduleItemCount(ctx, projectID)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrProgramEmpty
	}
	tag, err := h.pool.Exec(ctx,
		`INSERT INTO schedule_locks (project_id, locked_by) VALUES ($1,$2) ON CONFLICT DO NOTHING`, projectID, actorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if note == nil || *note == "" {
		s := "İdari onay"
		note = &s
	}
	if _, err := h.FreezeBaseline(ctx, projectID, actorID, note); err != nil {
		// Revizyon yazılamadıysa onay da geçerli sayılmaz.
		_, _ = h.pool.Exec(ctx, `DELETE FROM schedule_locks WHERE project_id=$1`, projectID)
		return err
	}
	m := audit.MetaFrom(ctx)
	h.rec.Record(ctx, audit.Entry{
		ActorID: actorID.String(), Entity: "schedule_locks", EntityID: projectID.String(), Action: audit.ActionInsert,
		IP: m.IP, ReqID: m.ReqID,
	})
	return nil
}

// Unlock — revizyon için kilidi açar; dondurulmuş revizyonlar durur.
func (h *Handler) Unlock(ctx context.Context, projectID, actorID uuid.UUID) error {
	tag, err := h.pool.Exec(ctx, `DELETE FROM schedule_locks WHERE project_id=$1`, projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	m := audit.MetaFrom(ctx)
	h.rec.Record(ctx, audit.Entry{
		ActorID: actorID.String(), Entity: "schedule_locks", EntityID: projectID.String(), Action: audit.ActionDelete,
		IP: m.IP, ReqID: m.ReqID,
	})
	return nil
}

// CopyFromOther — diğer türdeki programı (kalemler, bağımlılıklar, poz
// bağlantıları) bağlamdaki türe kopyalar. İdariye kopyalarken sahaya ait
// gerçekleşen tarih ve elle girilen ilerleme taşınmaz.
func (h *Handler) CopyFromOther(ctx context.Context, projectID, actorID uuid.UUID, replace bool) (int64, error) {
	target := programOf(ctx)
	source := ProgramIdari
	if target == ProgramIdari {
		source = ProgramUygulama
	}

	n, err := h.scheduleItemCount(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if n > 0 && !replace {
		return 0, ErrScheduleNotEmpty
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE sched_map (old uuid PRIMARY KEY, new uuid NOT NULL) ON COMMIT DROP`); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO sched_map
		SELECT id, gen_random_uuid() FROM schedule_items
		WHERE project_id=$1 AND program_type=$2 AND deleted_at IS NULL`, projectID, source)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrSourceEmpty
	}
	if n > 0 {
		if _, err := clearSchedule(ctx, tx, projectID); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO schedule_items (
			id, project_id, program_type, parent_id, wbs_code, name, sort_order, is_milestone,
			baseline_start, baseline_finish, actual_start, actual_finish, progress_source, manual_progress, weight,
			source_code, activity_type, team, quantity, unit, base_productivity, crew_size, duration_days,
			planned_start, planned_finish, attributes, assignments, import_id)
		SELECT m.new, s.project_id, $1::text, pm.new, s.wbs_code, s.name, s.sort_order, s.is_milestone,
			s.baseline_start, s.baseline_finish,
			CASE WHEN $1::text = 'idari' THEN NULL ELSE s.actual_start END,
			CASE WHEN $1::text = 'idari' THEN NULL ELSE s.actual_finish END,
			s.progress_source,
			CASE WHEN $1::text = 'idari' THEN NULL ELSE s.manual_progress END,
			s.weight, s.source_code, s.activity_type, s.team, s.quantity, s.unit, s.base_productivity,
			s.crew_size, s.duration_days, s.planned_start, s.planned_finish, s.attributes, s.assignments, s.import_id
		FROM schedule_items s
		JOIN sched_map m ON m.old = s.id
		LEFT JOIN sched_map pm ON pm.old = s.parent_id`, target); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO schedule_dependencies (predecessor_id, successor_id, dep_type, lag_days, link_kind)
		SELECT p.new, s.new, d.dep_type, d.lag_days, d.link_kind
		FROM schedule_dependencies d
		JOIN sched_map p ON p.old = d.predecessor_id
		JOIN sched_map s ON s.old = d.successor_id`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO schedule_item_pozlar (schedule_item_id, poz_id)
		SELECT m.new, sip.poz_id FROM schedule_item_pozlar sip JOIN sched_map m ON m.old = sip.schedule_item_id`); err != nil {
		return 0, err
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: actorID.String(), Entity: "schedule_items", EntityID: projectID.String(), Action: audit.ActionInsert,
		After: map[string]any{"kaynak": source + " programından kopya", "hedef": target, "kalem_sayisi": tag.RowsAffected()},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), tx.Commit(ctx)
}

// POST /projects/{projectID}/schedule/lock
func (h *Handler) LockHTTP(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Note *string `json:"note"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.Lock(r.Context(), pid, uid, req.Note); err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"locked": true})
}

// DELETE /projects/{projectID}/schedule/lock
func (h *Handler) UnlockHTTP(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	if err := h.Unlock(r.Context(), pid, uid); err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"locked": false})
}

// POST /projects/{projectID}/schedule/copy?program=<hedef>&replace=true
func (h *Handler) CopyHTTP(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	// İdariye kopyalama uygulama programını okur.
	if ok, err := canSeeUygulama(r.Context(), pid); err != nil {
		httpx.Internal(w, r)
		return
	} else if !ok {
		httpx.Error(w, r, http.StatusForbidden, httpx.CodeForbidden, "Uygulama programını görme yetkiniz yok.", nil)
		return
	}
	n, err := h.CopyFromOther(r.Context(), pid, uid, r.URL.Query().Get("replace") == "true")
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"copied": n})
}
