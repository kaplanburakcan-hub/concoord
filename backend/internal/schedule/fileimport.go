package schedule

// Dosyadan iş programı yükleme (.mpp / .xer / .xml). Dosyayı MPXJ tabanlı
// okuyucu (tools/schedule-reader) çözümler; burada WBS ağacına çevrilip
// yazılır. Dosyadaki ek alanlar ve kaynak atamaları kalem üzerinde saklanır,
// orijinal dosya da schedule_imports'ta durur.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/httpx"
)

const (
	maxScheduleFileBytes = 20 << 20
	maxScheduleTasks     = 20000
	maxReaderOutput      = 96 << 20
	readerTimeout        = 2 * time.Minute
)

var (
	// ErrFileFormat — uzantı .mpp, .xer veya .xml değil.
	ErrFileFormat = errors.New("yalnız .mpp, .xer ve .xml dosyaları yüklenebilir")
	// ErrFileUnreadable — dosya okunamadı ya da içinde iş programı yok.
	ErrFileUnreadable = errors.New("dosyada okunabilir bir iş programı bulunamadı")
)

// FileColumn — dosyada dolu olan bir alan (tabloda seçmeli sütun).
type FileColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"` // text | number | money | hours | duration | date | bool
}

type readerTask struct {
	UID            int              `json:"uid"`
	Parent         *int             `json:"parent"`
	Code           *string          `json:"code"`
	Name           *string          `json:"name"`
	Summary        bool             `json:"summary"`
	Milestone      bool             `json:"milestone"`
	Start          *string          `json:"start"`
	Finish         *string          `json:"finish"`
	BaselineStart  *string          `json:"baseline_start"`
	BaselineFinish *string          `json:"baseline_finish"`
	ActualStart    *string          `json:"actual_start"`
	ActualFinish   *string          `json:"actual_finish"`
	DurationDays   *float64         `json:"duration_days"`
	Percent        *float64         `json:"percent"`
	Cost           *float64         `json:"cost"`
	WorkHours      *float64         `json:"work_hours"`
	Values         map[string]any   `json:"values"`
	Assignments    []map[string]any `json:"assignments"`
}

type readerRelation struct {
	Pred    int     `json:"pred"`
	Succ    int     `json:"succ"`
	Type    string  `json:"type"`
	LagDays float64 `json:"lag_days"`
}

type readerResult struct {
	Name      *string          `json:"name"`
	Columns   []FileColumn     `json:"columns"`
	Tasks     []readerTask     `json:"tasks"`
	Relations []readerRelation `json:"relations"`
	Warnings  []string         `json:"warnings"`
}

// ---------------------------------------------------------------------------
// Okuyucu süreci
// ---------------------------------------------------------------------------

// readerSlot — bellek için aynı anda tek Java süreci.
var readerSlot = make(chan struct{}, 1)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type limitedBuffer struct {
	bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.max {
		return 0, errors.New("okuyucu çıktısı çok büyük")
	}
	return b.Buffer.Write(p)
}

func runScheduleReader(ctx context.Context, ext string, data []byte) (*readerResult, error) {
	select {
	case readerSlot <- struct{}{}:
		defer func() { <-readerSlot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	dir, err := os.MkdirTemp("", "schedule-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "input"+ext)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, readerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, envOr("IPKS_JAVA", "java"),
		"-Xmx256m", "-XX:+UseSerialGC", "-XX:TieredStopAtLevel=1", "-Dfile.encoding=UTF-8",
		"-Djava.io.tmpdir="+dir,
		"-cp", envOr("IPKS_SCHEDULE_READER_CP", "/app/schedule-reader/*"),
		"ScheduleReader", path)
	// Okuyucu güvenilmeyen dosya işler: veritabanı/JWT gibi sırlar aktarılmaz.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SystemRoot=" + os.Getenv("SystemRoot"), "LANG=C.UTF-8"}
	stdout := &limitedBuffer{max: maxReaderOutput}
	stderr := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = stdout, stderr

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && ctx.Err() == nil {
			return nil, ErrFileUnreadable
		}
		return nil, fmt.Errorf("iş programı okuyucusu çalıştırılamadı: %w", err)
	}
	var res readerResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return nil, fmt.Errorf("okuyucu çıktısı çözülemedi: %w", err)
	}
	return &res, nil
}

// ---------------------------------------------------------------------------
// Ağaca çevirme (saf)
// ---------------------------------------------------------------------------

type fileItem struct {
	UID, ParentUID                               int
	HasParent                                    bool
	Level                                        int
	Code, Name                                   string
	Summary, Milestone                           bool
	Start, Finish, BaselineStart, BaselineFinish string
	ActualStart, ActualFinish                    string
	DurationDays                                 *int
	Percent                                      *float64
	Weight                                       float64
	Attributes                                   map[string]any
	Assignments                                  []map[string]any
}

type fileLink struct {
	Pred, Succ int
	Type       string
	Lag        int
}

type fileSummary struct {
	Activities int    `json:"activities"`
	Summaries  int    `json:"summaries"`
	Milestones int    `json:"milestones"`
	Relations  int    `json:"relations"`
	Resources  int    `json:"resources"`
	Start      string `json:"start"`
	Finish     string `json:"finish"`
	WeightBy   string `json:"weight_by"` // cost | work | duration
}

type filePlan struct {
	Columns  []FileColumn
	Items    []fileItem // üst kalem alt kalemden önce gelir
	Links    []fileLink
	Summary  fileSummary
	Warnings []string
}

// clean — PostgreSQL text/jsonb NUL baytı kabul etmez.
func clean(s string) string { return strings.ReplaceAll(s, "\x00", "") }

func str(p *string) string {
	if p == nil {
		return ""
	}
	return clean(strings.TrimSpace(*p))
}

func cleanMap(m map[string]any) map[string]any {
	for k, v := range m {
		if s, ok := v.(string); ok {
			m[k] = clean(s)
		}
	}
	return m
}

func val(p *float64) float64 {
	if p == nil || *p < 0 || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return 0
	}
	return math.Min(*p, maxWeight)
}

func buildFilePlan(res *readerResult) (*filePlan, error) {
	if len(res.Tasks) == 0 {
		return nil, ErrFileUnreadable
	}
	if len(res.Tasks) > maxScheduleTasks {
		return nil, fmt.Errorf("%w: en fazla %d satır yüklenebilir", ErrFileUnreadable, maxScheduleTasks)
	}
	plan := &filePlan{Columns: res.Columns, Warnings: res.Warnings}
	if plan.Columns == nil {
		plan.Columns = []FileColumn{}
	}
	if plan.Warnings == nil {
		plan.Warnings = []string{}
	}

	byUID := map[int]readerTask{}
	for _, t := range res.Tasks {
		byUID[t.UID] = t
	}
	children := map[int][]int{}
	var roots []int
	for _, t := range res.Tasks {
		if t.Parent != nil {
			if _, ok := byUID[*t.Parent]; ok && *t.Parent != t.UID {
				children[*t.Parent] = append(children[*t.Parent], t.UID)
				continue
			}
		}
		roots = append(roots, t.UID)
	}

	codes := map[string]bool{}
	resources := map[string]bool{}
	var sumCost, sumWork float64
	var walk func(uid, parent, level int, hasParent bool)
	walk = func(uid, parent, level int, hasParent bool) {
		t := byUID[uid]
		code := str(t.Code)
		if code == "" {
			code = "T" + strconv.Itoa(uid)
		}
		base := code
		for n := 2; codes[code]; n++ {
			code = base + "-" + strconv.Itoa(n)
		}
		codes[code] = true
		name := str(t.Name)
		if name == "" {
			name = "(adsız)"
		}

		// Görev düzeyinde maliyet/adam-saat yoksa atamaların toplamı (P6).
		cost, work := val(t.Cost), val(t.WorkHours)
		var aCost, aWork float64
		for _, a := range t.Assignments {
			cleanMap(a)
			if c, ok := a["cost"].(float64); ok {
				aCost += c
			}
			if w, ok := a["work_hours"].(float64); ok && a["type"] != "MATERIAL" {
				aWork += w
			}
			if n, ok := a["resource"].(string); ok {
				resources[n] = true
			}
		}
		if cost == 0 {
			cost = aCost
		}
		if work == 0 {
			work = aWork
		}

		attrs := cleanMap(t.Values)
		if attrs == nil {
			attrs = map[string]any{}
		}
		if cost > 0 {
			attrs["_cost"] = cost
		}
		if work > 0 {
			attrs["_work_hours"] = work
		}
		it := fileItem{
			UID: uid, ParentUID: parent, HasParent: hasParent, Level: level,
			Code: code, Name: name, Summary: t.Summary || len(children[uid]) > 0, Milestone: t.Milestone,
			Start: str(t.Start), Finish: str(t.Finish),
			BaselineStart: str(t.BaselineStart), BaselineFinish: str(t.BaselineFinish),
			ActualStart: str(t.ActualStart), ActualFinish: str(t.ActualFinish),
			Attributes: attrs, Assignments: t.Assignments,
		}
		if t.DurationDays != nil {
			attrs["_duration_days"] = *t.DurationDays
			d := int(math.Round(val(t.DurationDays)))
			it.DurationDays = &d
		}
		if t.Percent != nil {
			p := math.Max(0, math.Min(100, *t.Percent))
			it.Percent = &p
		}
		if !it.Summary {
			sumCost += cost
			sumWork += work
		}
		plan.Items = append(plan.Items, it)
		for _, c := range children[uid] {
			walk(c, uid, level+1, true)
		}
	}
	for _, r := range roots {
		walk(r, 0, 0, false)
	}
	if len(plan.Items) != len(res.Tasks) {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("Üst-alt ilişkisi bozuk %d satır alınamadı.", len(res.Tasks)-len(plan.Items)))
	}

	// Ağırlık tek bir ölçüye dayanır: maliyet, yoksa adam-saat, yoksa süre.
	switch {
	case sumCost > 0:
		plan.Summary.WeightBy = "cost"
	case sumWork > 0:
		plan.Summary.WeightBy = "work"
	default:
		plan.Summary.WeightBy = "duration"
	}
	s := &plan.Summary
	inPlan := map[int]bool{}
	for i := range plan.Items {
		it := &plan.Items[i]
		inPlan[it.UID] = true
		key := map[string]string{"cost": "_cost", "work": "_work_hours", "duration": "_duration_days"}[s.WeightBy]
		if v, ok := it.Attributes[key].(float64); ok && v > 0 {
			it.Weight = math.Min(v, maxWeight)
		}
		switch {
		case it.Summary:
			s.Summaries++
		case it.Milestone:
			s.Milestones++
		default:
			s.Activities++
		}
		if it.Start != "" && (s.Start == "" || it.Start < s.Start) {
			s.Start = it.Start
		}
		if it.Finish > s.Finish {
			s.Finish = it.Finish
		}
	}
	s.Resources = len(resources)

	seen := map[fileLink]bool{}
	skipped := 0
	for _, r := range res.Relations {
		l := fileLink{Pred: r.Pred, Succ: r.Succ, Type: r.Type}
		valid := inPlan[r.Pred] && inPlan[r.Succ] && r.Pred != r.Succ &&
			(r.Type == "FS" || r.Type == "SS" || r.Type == "FF" || r.Type == "SF")
		if !valid || seen[l] {
			skipped++
			continue
		}
		seen[l] = true
		l.Lag = int(math.Round(math.Max(-36500, math.Min(36500, r.LagDays))))
		plan.Links = append(plan.Links, l)
	}
	s.Relations = len(plan.Links)
	if skipped > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("%d bağlantı yinelendiği ya da karşılığı olmadığı için atlandı.", skipped))
	}
	return plan, nil
}

// ---------------------------------------------------------------------------
// Kayıt
// ---------------------------------------------------------------------------

type scheduleFile struct {
	Name, Format string
	Content      []byte
}

// applyFile — planı ve orijinal dosyayı tek transaction'da yazar.
func (h *Handler) applyFile(ctx context.Context, projectID, actorID uuid.UUID, file scheduleFile, plan *filePlan, replace bool) (ImportResult, error) {
	var res ImportResult
	n, err := h.scheduleItemCount(ctx, projectID)
	if err != nil {
		return res, err
	}
	if n > 0 && !replace {
		return res, ErrScheduleNotEmpty
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx)

	var removed int64
	if replace {
		if removed, err = clearSchedule(ctx, tx, projectID); err != nil {
			return res, err
		}
	}
	var importID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO schedule_imports (project_id, file_name, file_format, content, columns, created_by)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		projectID, file.Name, file.Format, file.Content, plan.Columns, actorID,
	).Scan(&importID); err != nil {
		return res, err
	}

	ids := map[int]uuid.UUID{}
	for i, it := range plan.Items {
		var parent *uuid.UUID
		if it.HasParent {
			p := ids[it.ParentUID]
			parent = &p
		}
		// Arayüz ve Gantt baseline_* okur: dosyada baseline yoksa program tarihi.
		bs, bf := it.BaselineStart, it.BaselineFinish
		if bs == "" {
			bs = it.Start
		}
		if bf == "" {
			bf = it.Finish
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO schedule_items (
				project_id, parent_id, wbs_code, name, sort_order, is_milestone,
				baseline_start, baseline_finish, actual_start, actual_finish, planned_start, planned_finish,
				progress_source, manual_progress, weight, duration_days, source_code,
				attributes, assignments, import_id, program_type)
			VALUES ($1,$2,$3,$4,$5,$6,
				NULLIF($7,'')::date, NULLIF($8,'')::date, NULLIF($9,'')::date, NULLIF($10,'')::date,
				NULLIF($11,'')::date, NULLIF($12,'')::date,
				'manual', $13, $14, $15, $3, $16, $17, $18, $19)
			RETURNING id`,
			projectID, parent, it.Code, it.Name, i+1, it.Milestone,
			bs, bf, it.ActualStart, it.ActualFinish, it.Start, it.Finish,
			it.Percent, it.Weight, it.DurationDays, it.Attributes, it.Assignments, importID, programOf(ctx),
		).Scan(&id); err != nil {
			return res, mapImportErr(err)
		}
		ids[it.UID] = id
		if it.Summary {
			res.Phases++
		} else {
			res.Activities++
		}
	}
	for _, l := range plan.Links {
		if _, err := tx.Exec(ctx, `
			INSERT INTO schedule_dependencies (predecessor_id, successor_id, dep_type, lag_days)
			VALUES ($1,$2,$3,$4)`, ids[l.Pred], ids[l.Succ], l.Type, l.Lag); err != nil {
			return res, mapImportErr(err)
		}
		res.LogicLinks++
	}

	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: actorID.String(), Entity: "schedule_items", EntityID: projectID.String(), Action: audit.ActionInsert,
		After: map[string]any{
			"kaynak": "dosyadan_yukleme", "dosya": file.Name, "ozet_kalem": res.Phases, "faaliyet": res.Activities,
			"baglanti": res.LogicLinks, "silinen_kalem": removed,
		},
		IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		return res, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, err
	}
	return res, nil
}

// Columns — ekrandaki (silinmemiş) kalemlerin geldiği dosyaların sütunları.
func (h *Handler) Columns(ctx context.Context, projectID uuid.UUID) ([]FileColumn, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT i.columns FROM schedule_imports i
		WHERE i.project_id=$1 AND EXISTS (
			SELECT 1 FROM schedule_items s WHERE s.import_id=i.id AND s.program_type=$2 AND s.deleted_at IS NULL)
		ORDER BY i.created_at DESC`, projectID, programOf(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileColumn{}
	seen := map[string]bool{}
	for rows.Next() {
		var cols []FileColumn
		if err := rows.Scan(&cols); err != nil {
			return nil, err
		}
		for _, c := range cols {
			if !seen[c.Key] {
				seen[c.Key] = true
				out = append(out, c)
			}
		}
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------------

func fileError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrFileFormat) || errors.Is(err, ErrFileUnreadable) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, httpx.CodeValidation, err.Error(), nil)
		return
	}
	writeErr(w, r, err)
}

func readScheduleUpload(w http.ResponseWriter, r *http.Request) (scheduleFile, *filePlan, bool) {
	var file scheduleFile
	r.Body = http.MaxBytesReader(w, r.Body, maxScheduleFileBytes+1<<16)
	if err := r.ParseMultipartForm(maxScheduleFileBytes); err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"file": "dosya okunamadı (en fazla 20 MB)"})
		return file, nil, false
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"file": "dosya gerekli"})
		return file, nil, false
	}
	defer f.Close()
	name := clean(filepath.Base(hdr.Filename))
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".mpp" && ext != ".xer" && ext != ".xml" {
		fileError(w, r, ErrFileFormat)
		return file, nil, false
	}
	data, err := io.ReadAll(f)
	if err != nil {
		httpx.Internal(w, r)
		return file, nil, false
	}
	res, err := runScheduleReader(r.Context(), ext, data)
	if err != nil {
		fileError(w, r, err)
		return file, nil, false
	}
	plan, err := buildFilePlan(res)
	if err != nil {
		fileError(w, r, err)
		return file, nil, false
	}
	return scheduleFile{Name: name, Format: ext[1:], Content: data}, plan, true
}

// POST /projects/{projectID}/schedule/file/preview — yazmaz.
func (h *Handler) FilePreviewHTTP(w http.ResponseWriter, r *http.Request) {
	if _, ok := parseID(w, r, "projectID"); !ok {
		return
	}
	file, plan, ok := readScheduleUpload(w, r)
	if !ok {
		return
	}
	type row struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Level  int    `json:"level"`
		Start  string `json:"start"`
		Finish string `json:"finish"`
	}
	sample := []row{}
	for _, it := range plan.Items[:min(len(plan.Items), 40)] {
		sample = append(sample, row{it.Code, it.Name, it.Level, it.Start, it.Finish})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"file_name": file.Name, "summary": plan.Summary, "columns": plan.Columns,
		"warnings": plan.Warnings, "sample": sample, "total": len(plan.Items),
	})
}

// POST /projects/{projectID}/schedule/file/apply
func (h *Handler) FileApplyHTTP(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	file, plan, ok := readScheduleUpload(w, r)
	if !ok {
		return
	}
	out, err := h.applyFile(r.Context(), pid, uid, file, plan, r.FormValue("replace") == "true")
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, out)
}

// GET /projects/{projectID}/schedule/columns
func (h *Handler) ColumnsHTTP(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	cols, err := h.Columns(r.Context(), pid)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"columns": cols})
}
