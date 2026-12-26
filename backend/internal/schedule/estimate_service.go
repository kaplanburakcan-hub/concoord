package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/schedule/estimate"
)

type estimateReq struct {
	StartDate   string                       `json:"start_date"` // yer teslimi
	HoursPerDay float64                      `json:"hours_per_day"`
	DaysPerWeek int                          `json:"days_per_week"`
	Overrides   map[string]estimate.Override `json:"overrides"`
	Replace     bool                         `json:"replace"`
	NoNorms     bool                         `json:"no_norms"`
}

type estimateResp struct {
	estimate.Result
	Norms []estimate.Norm `json:"norms"`
}

func (req estimateReq) params() (estimate.Params, map[string]string) {
	p := estimate.Params{HoursPerDay: req.HoursPerDay, DaysPerWeek: req.DaysPerWeek, NoNorms: req.NoNorms}
	errs := map[string]string{}
	t, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil || t.Year() < 2000 || t.Year() > 2100 {
		errs["start_date"] = "yer teslimi tarihi YYYY-AA-GG olmalı"
	}
	p.Start = t
	if req.HoursPerDay < 0 || req.HoursPerDay > 24 {
		errs["hours_per_day"] = "1–24 olmalı"
	}
	if req.DaysPerWeek != 0 && (req.DaysPerWeek < 5 || req.DaysPerWeek > 7) {
		errs["days_per_week"] = "5, 6 veya 7 olmalı"
	}
	return p, errs
}

// BuildEstimate — keşif ve normları okuyup öngörüyü hesaplar; yazmaz.
func (h *Handler) BuildEstimate(ctx context.Context, projectID uuid.UUID, p estimate.Params, ov map[string]estimate.Override) (estimate.Result, []estimate.Norm, error) {
	var res estimate.Result
	survey, err := h.loadSurveyItems(ctx, projectID)
	if err != nil {
		return res, nil, err
	}
	if len(survey) == 0 {
		return res, nil, ErrNoSurveyItems
	}
	units := map[uuid.UUID]string{}
	pozNos := map[uuid.UUID]string{}
	rows, err := h.pool.Query(ctx,
		`SELECT id, birim, COALESCE(btrim(poz_no),'') FROM project_survey_items WHERE project_id=$1`, projectID)
	if err != nil {
		return res, nil, err
	}
	defer rows.Close()
	wanted := []string{}
	for rows.Next() {
		var id uuid.UUID
		var u, pz string
		if err := rows.Scan(&id, &u, &pz); err != nil {
			return res, nil, err
		}
		units[id], pozNos[id] = u, pz
		if pz != "" {
			wanted = append(wanted, pz)
		}
	}
	if err := rows.Err(); err != nil {
		return res, nil, err
	}

	// Adla eşleşen normlar + yalnız keşifte geçen poz numaralarının analizleri.
	nrows, err := h.pool.Query(ctx, `
		SELECT id, kategori, imalat, birim, adam_saat, source, poz_no, poz_only FROM (
			SELECT id::text AS id, kategori, imalat_aciklamasi AS imalat, COALESCE(birim,'') AS birim,
			       ortalama_adam_saat::float8 AS adam_saat, source, COALESCE(poz_no,'') AS poz_no,
			       (source = 'kullanici' AND kategori LIKE 'PROJE %') AS poz_only, sort_order
			FROM manhour_norms WHERE ortalama_adam_saat > 0
			UNION ALL
			SELECT 'poz:'||poz_no, 'POZ ANALİZİ', poz_no||' · '||tanim, birim, adam_saat::float8, source,
			       poz_no, true, 0
			FROM manhour_poz_norms WHERE poz_no = ANY($1)
		) n ORDER BY poz_only, sort_order, imalat`, wanted)
	if err != nil {
		return res, nil, err
	}
	defer nrows.Close()
	norms := []estimate.Norm{}
	for nrows.Next() {
		var nm estimate.Norm
		if err := nrows.Scan(&nm.ID, &nm.Kategori, &nm.Imalat, &nm.Birim, &nm.AdamSaat,
			&nm.Source, &nm.PozNo, &nm.PozOnly); err != nil {
			return res, nil, err
		}
		norms = append(norms, nm)
	}
	if err := nrows.Err(); err != nil {
		return res, nil, err
	}

	// Keşiften WBS oluşturma ile aynı kategori/kalem sırası.
	byID := map[uuid.UUID]SurveyItem{}
	for _, s := range survey {
		byID[s.ID] = s
	}
	var items []estimate.Item
	for _, cat := range BuildSurveyPlan(survey) {
		for _, pi := range cat.Items {
			s := byID[pi.SurveyItemID]
			it := estimate.Item{
				ID: s.ID.String(), Kategori: cat.Name, Tanim: s.Tanim, Birim: units[s.ID],
				Miktar: s.Miktar, Tutar: pi.Weight, PozNo: pozNos[s.ID],
			}
			if s.WorkItemID != nil {
				it.PozID = s.WorkItemID.String()
			}
			items = append(items, it)
		}
	}
	return estimate.Build(items, norms, ov, p), norms, nil
}

// estimatePlan — öngörüyü içe aktarma planına çevirir; kayıt yolu ortaktır.
func estimatePlan(res estimate.Result) *schedulePlan {
	plan := &schedulePlan{Source: "kesif_norm_ongorusu"}
	for _, r := range res.Rows {
		qty, cost := r.Miktar, r.Tutar
		a := planActivity{
			Code: r.Code, Name: r.Name, Phase: r.Kategori, Quantity: &qty, Unit: r.Birim,
			Cost: &cost, PlannedStart: r.Start, PlannedFinish: r.Finish, PozID: r.PozID,
			Attributes: map[string]any{"_cost": r.Tutar},
		}
		if r.Days > 0 {
			days := r.Days
			a.DurationDays = &days
		}
		if r.AdamSaat > 0 {
			a.Attributes["_work_hours"] = math.Round(r.AdamSaat*10) / 10
		}
		if r.Crew > 0 {
			crew := r.Crew
			a.CrewSize = &crew
		}
		for _, l := range r.Links {
			a.Links = append(a.Links, planLink{Pred: l.Pred, DepType: l.DepType, Lag: l.Lag, Kind: linkLogic})
		}
		plan.Activities = append(plan.Activities, a)
	}
	return plan
}

func (h *Handler) readEstimate(w http.ResponseWriter, r *http.Request) (uuid.UUID, estimate.Result, []estimate.Norm, bool, bool) {
	var none estimate.Result
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return pid, none, nil, false, false
	}
	var req estimateReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		httpx.ValidationFailed(w, r, map[string]string{"body": "istek çözümlenemedi"})
		return pid, none, nil, false, false
	}
	p, errs := req.params()
	if len(errs) > 0 {
		httpx.ValidationFailed(w, r, errs)
		return pid, none, nil, false, false
	}
	res, norms, err := h.BuildEstimate(r.Context(), pid, p, req.Overrides)
	if err != nil {
		writeErr(w, r, err)
		return pid, none, nil, false, false
	}
	return pid, res, norms, req.Replace, true
}

// POST /projects/{projectID}/schedule/estimate — yazmaz.
func (h *Handler) EstimateHTTP(w http.ResponseWriter, r *http.Request) {
	_, res, norms, _, ok := h.readEstimate(w, r)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, estimateResp{Result: res, Norms: norms})
}

// POST /projects/{projectID}/schedule/estimate/apply — aynı girdilerle
// yeniden hesaplayıp yazar.
func (h *Handler) EstimateApplyHTTP(w http.ResponseWriter, r *http.Request) {
	pid, res, _, replace, ok := h.readEstimate(w, r)
	if !ok {
		return
	}
	uid, ok := requireUser(w, r)
	if !ok {
		return
	}
	plan := estimatePlan(res)
	plan.Replace = replace
	out, err := h.applyPlan(r.Context(), pid, uid, plan)
	if errors.Is(err, ErrImportEmpty) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, httpx.CodeValidation, err.Error(), nil)
		return
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, out)
}
