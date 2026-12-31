// Package projects — Faz 2 proje çekirdeği: proje CRUD (künye) + milestone
// yönetimi. Üyelik/rol atama Faz 1 admin ucunda kalır. Tüm yazımlar audit'lenir
// ve kritik güncellemeler optimistic locking (row_version) ile korunur (Plan §5.1).
package projects

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/rbac"
	"github.com/ipks/ipks/backend/internal/storage"
	"github.com/ipks/ipks/backend/internal/validate"
)

type Handler struct {
	pool  *pgxpool.Pool
	store *storage.Client
	eval  *rbac.Evaluator
	rec   *audit.Recorder
	log   *slog.Logger
}

func NewHandler(pool *pgxpool.Pool, store *storage.Client, eval *rbac.Evaluator, rec *audit.Recorder, log *slog.Logger) *Handler {
	return &Handler{pool: pool, store: store, eval: eval, rec: rec, log: log}
}

// ---------------------------------------------------------------------------
// Projeler
// ---------------------------------------------------------------------------

type projectDTO struct {
	ID               uuid.UUID  `json:"id"`
	Code             string     `json:"code"`
	Name             string     `json:"name"`
	Location         *string    `json:"location,omitempty"`
	ClientName       *string    `json:"client_name,omitempty"`
	ContractorName   *string    `json:"contractor_name,omitempty"`
	BudgetTotal      *float64   `json:"budget_total,omitempty"`
	ContractAmount   *float64   `json:"contract_amount,omitempty"`
	KesinTeminatOrani *float64  `json:"kesin_teminat_orani"`
	Currency         string     `json:"currency"`
	StartDate        *time.Time `json:"start_date,omitempty"`
	EndDate          *time.Time `json:"end_date,omitempty"`
	Status           string     `json:"status"`
	AccentColor      *string    `json:"accent_color,omitempty"`
	SiteHandoverDate *time.Time `json:"site_handover_date,omitempty"`
	ClientRepName    *string    `json:"client_rep_name,omitempty"`
	SiteManagerName  *string    `json:"site_manager_name,omitempty"`
	// Künye çeşitlendirmesi (Plan: Proje Künyesi genişletme) — üçü de opsiyonel.
	ProjeTuru           *string  `json:"proje_turu,omitempty"`
	ToplamInsaatAlaniM2 *float64 `json:"toplam_insaat_alani_m2,omitempty"`
	KatBlokBilgisi      *string  `json:"kat_blok_bilgisi,omitempty"`
	// Yapısal konum (Ülke/İl/İlçe + opsiyonel koordinat) — Konum/Vaziyet
	// Planı Görseli'nin manuel yükleme kutusunun yerini alır; koordinat ya
	// da il/ilçe kaydedilince otomatik statik harita bir kez yakalanır
	// (bkz. documents kategorisi "KonumHaritasi", locationmap.go).
	Ulke       *string   `json:"ulke,omitempty"`
	Il         *string   `json:"il,omitempty"`
	Ilce       *string   `json:"ilce,omitempty"`
	Enlem      *float64  `json:"enlem,omitempty"`
	Boylam     *float64  `json:"boylam,omitempty"`
	RowVersion int       `json:"row_version"`
	CreatedAt  time.Time `json:"created_at"`
	// BudgetFromRevision — Yapım Bütçesi, Proje Bütçesi revizyonundan geliyor;
	// künyede elle değiştirilemez. Yalnız tekil proje yanıtlarında doldurulur.
	BudgetFromRevision bool `json:"budget_from_revision"`
}

const budgetRevisionExists = `SELECT EXISTS(SELECT 1 FROM project_budgets WHERE project_id=$1)`

const projectCols = `id, code, name, location, client_name, contractor_name, budget_total::float8, contract_amount::float8,
	currency, start_date, end_date, status, accent_color,
	site_handover_date, client_rep_name, site_manager_name,
	proje_turu, toplam_insaat_alani_m2::float8, kat_blok_bilgisi,
	ulke, il, ilce, enlem::float8, boylam::float8, row_version, created_at,
	kesin_teminat_orani::float8`

func scanProject(row pgx.Row, p *projectDTO) error {
	return row.Scan(&p.ID, &p.Code, &p.Name, &p.Location, &p.ClientName, &p.ContractorName, &p.BudgetTotal, &p.ContractAmount,
		&p.Currency, &p.StartDate, &p.EndDate, &p.Status, &p.AccentColor,
		&p.SiteHandoverDate, &p.ClientRepName, &p.SiteManagerName,
		&p.ProjeTuru, &p.ToplamInsaatAlaniM2, &p.KatBlokBilgisi,
		&p.Ulke, &p.Il, &p.Ilce, &p.Enlem, &p.Boylam, &p.RowVersion, &p.CreatedAt, &p.KesinTeminatOrani)
}

var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// ListProjects — proje seçicinin kaynağı. Kullanıcı yalnızca ÜYESİ olduğu
// projeleri görür (Plan §3). İstisna: projects.view iznine GLOBAL (proje
// bağımsız) GRANT sahibi kullanıcı (bootstrap admin) tüm projeleri görür.
func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFrom(r.Context())
	if !ok {
		httpx.Error(w, r, http.StatusUnauthorized, httpx.CodeUnauthorized, "Kimlik doğrulama gerekli.", nil)
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT `+projectCols+`
		FROM projects p
		WHERE p.deleted_at IS NULL AND (
			EXISTS (SELECT 1 FROM project_members pm
			        WHERE pm.project_id = p.id AND pm.user_id = $1 AND pm.deleted_at IS NULL)
			OR EXISTS (SELECT 1 FROM user_permissions up
			           JOIN permissions pe ON pe.id = up.permission_id
			           WHERE up.user_id = $1 AND up.project_id IS NULL
			             AND up.effect = 'GRANT' AND pe.code = 'projects.view')
		)
		ORDER BY p.created_at DESC`, uid)
	if err != nil {
		h.log.Error("proje listesi", "err", err)
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	out := []projectDTO{}
	for rows.Next() {
		var p projectDTO
		if err := scanProject(rows, &p); err != nil {
			httpx.Internal(w, r)
			return
		}
		if err := h.hideBudget(r.Context(), uid, &p); err != nil {
			httpx.Internal(w, r)
			return
		}
		out = append(out, p)
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"projects": out})
}

type createProjectReq struct {
	Code                string   `json:"code"`
	Name                string   `json:"name"`
	Location            *string  `json:"location"`
	ClientName          *string  `json:"client_name"`
	ContractorName      *string  `json:"contractor_name"` // yüklenici — zorunlu
	BudgetTotal         *float64 `json:"budget_total"`
	ContractAmount      *float64 `json:"contract_amount"`
	KesinTeminatOrani   *float64 `json:"kesin_teminat_orani"`
	Currency            *string  `json:"currency"`
	StartDate           *string  `json:"start_date"` // YYYY-MM-DD
	EndDate             *string  `json:"end_date"`
	Status              *string  `json:"status"`
	AccentColor         *string  `json:"accent_color"`
	SiteHandoverDate    *string  `json:"site_handover_date"`
	ClientRepName       *string  `json:"client_rep_name"`
	SiteManagerName     *string  `json:"site_manager_name"`
	ProjeTuru           *string  `json:"proje_turu"`
	ToplamInsaatAlaniM2 *float64 `json:"toplam_insaat_alani_m2"`
	KatBlokBilgisi      *string  `json:"kat_blok_bilgisi"`
	Ulke                *string  `json:"ulke"`
	Il                  *string  `json:"il"`
	Ilce                *string  `json:"ilce"`
	Enlem               *float64 `json:"enlem"`
	Boylam              *float64 `json:"boylam"`
	// Vergi — yalnızca kullanıcı vergi alanlarına dokunduysa gönderilir.
	Vergi *VergiBilgisi `json:"vergi"`
}

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req createProjectReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	currency := "TRY"
	if req.Currency != nil && strings.TrimSpace(*req.Currency) != "" {
		currency = strings.ToUpper(strings.TrimSpace(*req.Currency))
	}
	status := "Planning"
	if req.Status != nil && *req.Status != "" {
		status = *req.Status
	}
	if fields := ValidateProject(req.Code, req.Name, currency, status, ActiveExtra{
		SiteHandoverDate: strDeref(req.SiteHandoverDate),
		ClientRepName:    strDeref(req.ClientRepName),
		SiteManagerName:  strDeref(req.SiteManagerName),
	}); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	if !ContractCurrencies[currency] {
		httpx.ValidationFailed(w, r, map[string]string{"currency": "TRY, EUR veya USD olmalı"})
		return
	}
	if fields := ValidateContractor(strDeref(req.ContractorName)); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	if req.Vergi != nil {
		if fields := req.Vergi.Normalize(); len(fields) > 0 {
			httpx.ValidationFailed(w, r, fields)
			return
		}
	}
	if req.AccentColor != nil && strings.TrimSpace(*req.AccentColor) != "" && !hexColorRe.MatchString(strings.TrimSpace(*req.AccentColor)) {
		httpx.ValidationFailed(w, r, map[string]string{"accent_color": "geçerli bir hex renk kodu girin (#RRGGBB)"})
		return
	}
	if fields := ValidateDates(strDeref(req.StartDate), strDeref(req.EndDate)); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	if fields := ValidateAmounts(req.BudgetTotal, req.ContractAmount); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	if fields := ValidateKesinTeminatOrani(req.KesinTeminatOrani); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}

	uid, _ := auth.UserIDFrom(r.Context())

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	var p projectDTO
	err = scanProject(tx.QueryRow(r.Context(), `
		INSERT INTO projects (code, name, location, client_name, contractor_name, budget_total, contract_amount, currency,
			start_date, end_date, status, accent_color, site_handover_date, client_rep_name, site_manager_name,
			proje_turu, toplam_insaat_alani_m2, kat_blok_bilgisi, ulke, il, ilce, enlem, boylam, kesin_teminat_orani)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8, NULLIF($9,'')::date, NULLIF($10,'')::date, $11, NULLIF($12,''),
			NULLIF($13,'')::date, NULLIF($14,''), NULLIF($15,''), NULLIF($16,''), $17, NULLIF($18,''),
			NULLIF($19,''), NULLIF($20,''), NULLIF($21,''), $22, $23, $24)
		RETURNING `+projectCols,
		req.Code, req.Name, req.Location, req.ClientName, strings.TrimSpace(strDeref(req.ContractorName)), req.BudgetTotal, req.ContractAmount, currency,
		strDeref(req.StartDate), strDeref(req.EndDate), status, strDeref(req.AccentColor),
		strDeref(req.SiteHandoverDate), strDeref(req.ClientRepName), strDeref(req.SiteManagerName),
		strDeref(req.ProjeTuru), req.ToplamInsaatAlaniM2, strDeref(req.KatBlokBilgisi),
		strDeref(req.Ulke), strDeref(req.Il), strDeref(req.Ilce), req.Enlem, req.Boylam, req.KesinTeminatOrani), &p)
	if err != nil {
		if isUniqueViolation(err) {
			httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, "Bu proje kodu zaten kullanımda.", nil)
			return
		}
		h.log.Error("proje oluşturma", "err", err)
		httpx.Internal(w, r)
		return
	}

	// Künye sözleşme bedeli → Ana Sözleşme kaydıyla eşitle.
	if err := syncMainContractAmount(r.Context(), tx, p.ID, p.ContractAmount, p.Currency, uid); err != nil {
		h.log.Error("ana sözleşme eşitleme (oluşturma)", "err", err)
		httpx.Internal(w, r)
		return
	}

	if req.Vergi != nil {
		if err := saveTaxInfo(r.Context(), tx, p.ID, *req.Vergi, p.Currency, uid); err != nil {
			h.log.Error("vergi bilgisi (oluşturma)", "err", err)
			httpx.Internal(w, r)
			return
		}
	}

	// Oluşturanı ProjectManager olarak projeye ekle → yeni projeyi yönetebilsin.
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO project_members (project_id, user_id, role_id)
		SELECT $1, $2, r.id FROM roles r WHERE r.code = 'ProjectManager'
		ON CONFLICT (project_id, user_id) WHERE deleted_at IS NULL DO NOTHING`,
		p.ID, uid); err != nil {
		h.log.Error("oluşturan üyelik", "err", err)
		httpx.Internal(w, r)
		return
	}

	m := audit.MetaFrom(r.Context())
	if err := h.rec.RecordTx(r.Context(), tx, audit.Entry{
		ActorID: m.ActorID, Entity: "projects", EntityID: p.ID.String(), Action: audit.ActionInsert,
		After: map[string]interface{}{"code": p.Code, "name": p.Name, "status": p.Status},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]interface{}{"project": p})

	if hasMapLocation(p.Ulke, p.Il, p.Enlem, p.Boylam) {
		go h.captureLocationMapOnce(p.ID, mapProvince(p.Ulke, p.Il), p.Enlem, p.Boylam, uid)
	}
}

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	var p projectDTO
	err := scanProject(h.pool.QueryRow(r.Context(),
		`SELECT `+projectCols+` FROM projects WHERE id=$1 AND deleted_at IS NULL`, pid), &p)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := h.pool.QueryRow(r.Context(), budgetRevisionExists, pid).Scan(&p.BudgetFromRevision); err != nil {
		httpx.Internal(w, r)
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	if err := h.hideBudget(r.Context(), uid, &p); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"project": p})
}

// hideBudget — Yapım Bütçesi yalnız bütçe sayfasını görebilenlere döner
// (müşteri rolü görmez).
func (h *Handler) hideBudget(ctx context.Context, uid uuid.UUID, p *projectDTO) error {
	ok, err := h.eval.Can(ctx, uid, &p.ID, "budget.view_summary")
	if err != nil {
		return err
	}
	if !ok {
		p.BudgetTotal = nil
	}
	return nil
}

type updateProjectReq struct {
	Name                *string  `json:"name"`
	Location            *string  `json:"location"`
	ClientName          *string  `json:"client_name"`
	ContractorName      *string  `json:"contractor_name"`
	BudgetTotal         *float64 `json:"budget_total"`
	ContractAmount      *float64 `json:"contract_amount"`
	KesinTeminatOrani   *float64 `json:"kesin_teminat_orani"`
	Currency            *string  `json:"currency"`
	StartDate           *string  `json:"start_date"`
	EndDate             *string  `json:"end_date"`
	Status              *string  `json:"status"`
	AccentColor         *string  `json:"accent_color"`
	SiteHandoverDate    *string  `json:"site_handover_date"`
	ClientRepName       *string  `json:"client_rep_name"`
	SiteManagerName     *string  `json:"site_manager_name"`
	ProjeTuru           *string  `json:"proje_turu"`
	ToplamInsaatAlaniM2 *float64 `json:"toplam_insaat_alani_m2"`
	KatBlokBilgisi      *string  `json:"kat_blok_bilgisi"`
	Ulke                *string  `json:"ulke"`
	Il                  *string  `json:"il"`
	Ilce                *string  `json:"ilce"`
	Enlem               *float64 `json:"enlem"`
	Boylam              *float64 `json:"boylam"`
	RowVersion          int      `json:"row_version"`
}

func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	var req updateProjectReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	var before projectDTO
	err = scanProject(tx.QueryRow(r.Context(),
		`SELECT `+projectCols+` FROM projects WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, pid), &before)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if req.RowVersion != 0 && req.RowVersion != before.RowVersion {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Kayıt başkası tarafından güncellendi.", map[string]int{"current_version": before.RowVersion})
		return
	}

	name := before.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	currency := before.Currency
	if req.Currency != nil && strings.TrimSpace(*req.Currency) != "" {
		currency = strings.ToUpper(strings.TrimSpace(*req.Currency))
	}
	// Eski kayıtlardaki farklı para birimi korunabilir; yeni seçim üçüyle sınırlı.
	if currency != before.Currency && !ContractCurrencies[currency] {
		httpx.ValidationFailed(w, r, map[string]string{"currency": "TRY, EUR veya USD olmalı"})
		return
	}
	status := before.Status
	if req.Status != nil && *req.Status != "" {
		status = *req.Status
	}
	siteHandoverDate := ""
	if before.SiteHandoverDate != nil {
		siteHandoverDate = before.SiteHandoverDate.Format("2006-01-02")
	}
	if req.SiteHandoverDate != nil {
		siteHandoverDate = strDeref(req.SiteHandoverDate)
	}
	clientRepName := strDeref(before.ClientRepName)
	if req.ClientRepName != nil {
		clientRepName = strDeref(req.ClientRepName)
	}
	siteManagerName := strDeref(before.SiteManagerName)
	if req.SiteManagerName != nil {
		siteManagerName = strDeref(req.SiteManagerName)
	}
	if fields := ValidateProject(before.Code, name, currency, status, ActiveExtra{
		SiteHandoverDate: siteHandoverDate,
		ClientRepName:    clientRepName,
		SiteManagerName:  siteManagerName,
	}); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	location := before.Location
	if req.Location != nil {
		location = req.Location
	}
	clientName := before.ClientName
	if req.ClientName != nil {
		clientName = req.ClientName
	}
	contractorName := before.ContractorName
	if req.ContractorName != nil {
		// Yüklenici alanı boşaltılamaz (zorunlu); eski kayıtlarda NULL ise
		// yalnızca bu alan gönderildiğinde doldurulması istenir.
		if fields := ValidateContractor(*req.ContractorName); len(fields) > 0 {
			httpx.ValidationFailed(w, r, fields)
			return
		}
		trimmed := strings.TrimSpace(*req.ContractorName)
		contractorName = &trimmed
	}
	budget := before.BudgetTotal
	var revVar bool
	if err := tx.QueryRow(r.Context(), budgetRevisionExists, pid).Scan(&revVar); err != nil {
		httpx.Internal(w, r)
		return
	}
	if req.BudgetTotal != nil {
		// Yapım bütçesi bütçe revizyonlarından türetilir: revizyon varken elle
		// değiştirilemez (değer bütçe ekranındaki son revizyonla senkron kalır).
		degisti := before.BudgetTotal == nil || *before.BudgetTotal != *req.BudgetTotal
		if degisti && revVar {
			httpx.ValidationFailed(w, r, map[string]string{"budget_total": "Yapım bütçesi Proje Bütçesi ekranındaki son revizyondan gelir; buradan değiştirilemez"})
			return
		}
		budget = req.BudgetTotal
	}
	contractAmount := before.ContractAmount
	if req.ContractAmount != nil {
		contractAmount = req.ContractAmount
	}
	// Gönderilmeyen (ya da boş) tarih eski değerinde kalır.
	bas, bit := strDeref(req.StartDate), strDeref(req.EndDate)
	if bas == "" && before.StartDate != nil {
		bas = before.StartDate.Format(time.DateOnly)
	}
	if bit == "" && before.EndDate != nil {
		bit = before.EndDate.Format(time.DateOnly)
	}
	if fields := ValidateDates(bas, bit); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	if fields := ValidateAmounts(budget, contractAmount); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	kesinOran := before.KesinTeminatOrani
	if req.KesinTeminatOrani != nil {
		kesinOran = req.KesinTeminatOrani
	}
	if fields := ValidateKesinTeminatOrani(kesinOran); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	accentColor := before.AccentColor
	if req.AccentColor != nil {
		trimmed := strings.TrimSpace(*req.AccentColor)
		if trimmed == "" {
			accentColor = nil // boş değer = varsayılan temaya dön
		} else if !hexColorRe.MatchString(trimmed) {
			httpx.ValidationFailed(w, r, map[string]string{"accent_color": "geçerli bir hex renk kodu girin (#RRGGBB)"})
			return
		} else {
			accentColor = &trimmed
		}
	}
	projeTuru := before.ProjeTuru
	if req.ProjeTuru != nil {
		trimmed := strings.TrimSpace(*req.ProjeTuru)
		if trimmed == "" {
			projeTuru = nil
		} else {
			projeTuru = &trimmed
		}
	}
	toplamAlan := before.ToplamInsaatAlaniM2
	if req.ToplamInsaatAlaniM2 != nil {
		toplamAlan = req.ToplamInsaatAlaniM2
	}
	katBlok := before.KatBlokBilgisi
	if req.KatBlokBilgisi != nil {
		trimmed := strings.TrimSpace(*req.KatBlokBilgisi)
		if trimmed == "" {
			katBlok = nil
		} else {
			katBlok = &trimmed
		}
	}
	ulke := before.Ulke
	if req.Ulke != nil {
		trimmed := strings.TrimSpace(*req.Ulke)
		if trimmed == "" {
			ulke = nil
		} else {
			ulke = &trimmed
		}
	}
	il := before.Il
	if req.Il != nil {
		trimmed := strings.TrimSpace(*req.Il)
		if trimmed == "" {
			il = nil
		} else {
			il = &trimmed
		}
	}
	ilce := before.Ilce
	if req.Ilce != nil {
		trimmed := strings.TrimSpace(*req.Ilce)
		if trimmed == "" {
			ilce = nil
		} else {
			ilce = &trimmed
		}
	}
	enlem := before.Enlem
	if req.Enlem != nil {
		enlem = req.Enlem
	}
	boylam := before.Boylam
	if req.Boylam != nil {
		boylam = req.Boylam
	}
	// İl/ülke değiştiyse ve yeni koordinat verilmediyse eski nokta geçersizdir.
	konumDegisti := strDeref(ulke) != strDeref(before.Ulke) && !(isTurkey(ulke) && isTurkey(before.Ulke)) ||
		strDeref(il) != strDeref(before.Il)
	if konumDegisti && req.Enlem == nil && req.Boylam == nil {
		enlem, boylam = nil, nil
	}

	var after projectDTO
	err = scanProject(tx.QueryRow(r.Context(), `
		UPDATE projects SET
			name=$2, location=$3, client_name=$4, budget_total=$5, contract_amount=$6, currency=$7,
			contractor_name=$23,
			start_date=COALESCE(NULLIF($8,'')::date, start_date),
			end_date=COALESCE(NULLIF($9,'')::date, end_date),
			status=$10, accent_color=$11,
			site_handover_date=NULLIF($12,'')::date, client_rep_name=NULLIF($13,''), site_manager_name=NULLIF($14,''),
			proje_turu=$15, toplam_insaat_alani_m2=$16, kat_blok_bilgisi=$17,
			ulke=$18, il=$19, ilce=$20, enlem=$21, boylam=$22,
			kesin_teminat_orani=$24,
			row_version=row_version+1
		WHERE id=$1
		RETURNING `+projectCols,
		pid, name, location, clientName, budget, contractAmount, currency,
		strDeref(req.StartDate), strDeref(req.EndDate), status, accentColor,
		siteHandoverDate, clientRepName, siteManagerName,
		projeTuru, toplamAlan, katBlok,
		ulke, il, ilce, enlem, boylam, contractorName, kesinOran), &after)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	// Künye sözleşme bedeli → Ana Sözleşme kaydıyla eşitle.
	uidU, _ := auth.UserIDFrom(r.Context())
	if err := syncMainContractAmount(r.Context(), tx, pid, after.ContractAmount, after.Currency, uidU); err != nil {
		h.log.Error("ana sözleşme eşitleme (güncelleme)", "err", err)
		httpx.Internal(w, r)
		return
	}

	m := audit.MetaFrom(r.Context())
	if err := h.rec.RecordTx(r.Context(), tx, audit.Entry{
		ActorID: m.ActorID, Entity: "projects", EntityID: pid.String(), Action: audit.ActionUpdate,
		Before: map[string]interface{}{"name": before.Name, "status": before.Status},
		After:  map[string]interface{}{"name": after.Name, "status": after.Status},
		IP:     m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	after.BudgetFromRevision = revVar
	// Konum ya da koordinat değiştiyse eski harita kaldırılıp yenisi
	// arka planda yakalanır; değişmediyse ve harita yoksa bir kez üretilir.
	mapStale := konumDegisti || !floatEq(before.Enlem, after.Enlem) || !floatEq(before.Boylam, after.Boylam)
	if mapStale {
		if _, err := h.pool.Exec(r.Context(), `
			UPDATE documents SET deleted_at=now()
			WHERE entity_type='project' AND entity_id=$1 AND doc_category=$2 AND deleted_at IS NULL`,
			pid, locationMapCategory); err != nil {
			h.log.Error("eski konum haritası kaldırılamadı", "err", err)
		}
	}
	if hasMapLocation(after.Ulke, after.Il, after.Enlem, after.Boylam) {
		go h.captureLocationMapOnce(pid, mapProvince(after.Ulke, after.Il), after.Enlem, after.Boylam, uidU)
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"project": after})
}

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	ct, err := tx.Exec(r.Context(),
		`UPDATE projects SET deleted_at=now(), status='Archived' WHERE id=$1 AND deleted_at IS NULL`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if ct.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
		return
	}
	m := audit.MetaFrom(r.Context())
	if err := h.rec.RecordTx(r.Context(), tx, audit.Entry{
		ActorID: m.ActorID, Entity: "projects", EntityID: pid.String(), Action: audit.ActionDelete,
		IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "archived"})
}

// ---------------------------------------------------------------------------
// Milestone'lar
// ---------------------------------------------------------------------------

type milestoneDTO struct {
	ID          uuid.UUID  `json:"id"`
	ProjectID   uuid.UUID  `json:"project_id"`
	Name        string     `json:"name"`
	PlannedDate *time.Time `json:"planned_date,omitempty"`
	ActualDate  *time.Time `json:"actual_date,omitempty"`
	WeightPct   *float64   `json:"weight_pct,omitempty"`
	Status      string     `json:"status"`
	SortOrder   int        `json:"sort_order"`
	RowVersion  int        `json:"row_version"`
	CreatedAt   time.Time  `json:"created_at"`
}

const milestoneCols = `id, project_id, name, planned_date, actual_date, weight_pct::float8,
	status, sort_order, row_version, created_at`

func scanMilestone(row pgx.Row, mst *milestoneDTO) error {
	return row.Scan(&mst.ID, &mst.ProjectID, &mst.Name, &mst.PlannedDate, &mst.ActualDate,
		&mst.WeightPct, &mst.Status, &mst.SortOrder, &mst.RowVersion, &mst.CreatedAt)
}

func (h *Handler) ListMilestones(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(),
		`SELECT `+milestoneCols+` FROM milestones
		 WHERE project_id=$1 AND deleted_at IS NULL
		 ORDER BY sort_order, planned_date NULLS LAST, created_at`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	out := []milestoneDTO{}
	for rows.Next() {
		var mst milestoneDTO
		if err := scanMilestone(rows, &mst); err != nil {
			httpx.Internal(w, r)
			return
		}
		out = append(out, mst)
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"milestones": out})
}

type milestoneReq struct {
	Name        string   `json:"name"`
	PlannedDate *string  `json:"planned_date"`
	ActualDate  *string  `json:"actual_date"`
	WeightPct   *float64 `json:"weight_pct"`
	Status      *string  `json:"status"`
	SortOrder   *int     `json:"sort_order"`
	RowVersion  int      `json:"row_version"`
}

func (h *Handler) CreateMilestone(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	var req milestoneReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	status := "Planned"
	if req.Status != nil && *req.Status != "" {
		status = *req.Status
	}
	if fields := ValidateMilestone(req.Name, status, req.WeightPct); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	if plannedDate := strDeref(req.PlannedDate); plannedDate != "" {
		t, perr := time.Parse("2006-01-02", plannedDate)
		if perr != nil {
			httpx.ValidationFailed(w, r, map[string]string{"planned_date": "geçersiz tarih biçimi"})
			return
		}
		if errs, kerr := validate.NotAfterKesinKabul(r.Context(), h.pool, pid, t, "planned_date"); kerr != nil {
			httpx.Internal(w, r)
			return
		} else if len(errs) > 0 {
			httpx.ValidationFailed(w, r, errs)
			return
		}
	}
	order := 0
	if req.SortOrder != nil {
		order = *req.SortOrder
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	var mst milestoneDTO
	err = scanMilestone(tx.QueryRow(r.Context(), `
		INSERT INTO milestones (project_id, name, planned_date, actual_date, weight_pct, status, sort_order)
		VALUES ($1,$2, NULLIF($3,'')::date, NULLIF($4,'')::date, $5, $6, $7)
		RETURNING `+milestoneCols,
		pid, req.Name, strDeref(req.PlannedDate), strDeref(req.ActualDate),
		req.WeightPct, status, order), &mst)
	if err != nil {
		if isFKViolation(err) {
			httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Proje bulunamadı.", nil)
			return
		}
		httpx.Internal(w, r)
		return
	}
	m := audit.MetaFrom(r.Context())
	_ = h.rec.RecordTx(r.Context(), tx, audit.Entry{
		ActorID: m.ActorID, Entity: "milestones", EntityID: mst.ID.String(), Action: audit.ActionInsert,
		After: map[string]interface{}{"project_id": pid, "name": mst.Name, "status": mst.Status},
		IP:    m.IP, ReqID: m.ReqID,
	})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]interface{}{"milestone": mst})
}

func (h *Handler) UpdateMilestone(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	mid, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var req milestoneReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())

	var before milestoneDTO
	err = scanMilestone(tx.QueryRow(r.Context(),
		`SELECT `+milestoneCols+` FROM milestones
		 WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL FOR UPDATE`, mid, pid), &before)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Milestone bulunamadı.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if req.RowVersion != 0 && req.RowVersion != before.RowVersion {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Kayıt başkası tarafından güncellendi.", map[string]int{"current_version": before.RowVersion})
		return
	}
	name := before.Name
	if req.Name != "" {
		name = strings.TrimSpace(req.Name)
	}
	status := before.Status
	if req.Status != nil && *req.Status != "" {
		status = *req.Status
	}
	if fields := ValidateMilestone(name, status, req.WeightPct); len(fields) > 0 {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	weight := before.WeightPct
	if req.WeightPct != nil {
		weight = req.WeightPct
	}
	order := before.SortOrder
	if req.SortOrder != nil {
		order = *req.SortOrder
	}
	if plannedDate := strDeref(req.PlannedDate); plannedDate != "" {
		t, perr := time.Parse("2006-01-02", plannedDate)
		if perr != nil {
			httpx.ValidationFailed(w, r, map[string]string{"planned_date": "geçersiz tarih biçimi"})
			return
		}
		if errs, kerr := validate.NotAfterKesinKabul(r.Context(), h.pool, pid, t, "planned_date"); kerr != nil {
			httpx.Internal(w, r)
			return
		} else if len(errs) > 0 {
			httpx.ValidationFailed(w, r, errs)
			return
		}
	}

	var after milestoneDTO
	err = scanMilestone(tx.QueryRow(r.Context(), `
		UPDATE milestones SET
			name=$3, status=$4, weight_pct=$5, sort_order=$6,
			planned_date=COALESCE(NULLIF($7,'')::date, planned_date),
			actual_date=COALESCE(NULLIF($8,'')::date, actual_date),
			row_version=row_version+1
		WHERE id=$1 AND project_id=$2
		RETURNING `+milestoneCols,
		mid, pid, name, status, weight, order,
		strDeref(req.PlannedDate), strDeref(req.ActualDate)), &after)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	m := audit.MetaFrom(r.Context())
	_ = h.rec.RecordTx(r.Context(), tx, audit.Entry{
		ActorID: m.ActorID, Entity: "milestones", EntityID: mid.String(), Action: audit.ActionUpdate,
		Before: map[string]interface{}{"name": before.Name, "status": before.Status},
		After:  map[string]interface{}{"name": after.Name, "status": after.Status},
		IP:     m.IP, ReqID: m.ReqID,
	})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"milestone": after})
}

func (h *Handler) DeleteMilestone(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	mid, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	ct, err := h.pool.Exec(r.Context(),
		`UPDATE milestones SET deleted_at=now() WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL`, mid, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if ct.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Milestone bulunamadı.", nil)
		return
	}
	m := audit.MetaFrom(r.Context())
	h.rec.Record(r.Context(), audit.Entry{
		ActorID: m.ActorID, Entity: "milestones", EntityID: mid.String(), Action: audit.ActionDelete,
		IP: m.IP, ReqID: m.ReqID,
	})
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ---------------------------------------------------------------------------
// yardımcılar
// ---------------------------------------------------------------------------

func isTurkey(ulke *string) bool {
	s := strDeref(ulke)
	return s == "" || strings.EqualFold(s, "Türkiye") || strings.EqualFold(s, "Turkiye")
}

// mapProvince — il merkezine dayalı harita yalnızca Türkiye için üretilir
// (yurt dışındaki bir şehir adı bir il adıyla karışmasın).
func mapProvince(ulke, il *string) *string {
	if !isTurkey(ulke) {
		return nil
	}
	return il
}

func hasMapLocation(ulke, il *string, lat, lon *float64) bool {
	return mapProvince(ulke, il) != nil || (lat != nil && lon != nil)
}

func floatEq(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func strDeref(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

func parseID(w http.ResponseWriter, r *http.Request, param string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, param))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz kimlik.", map[string]string{param: "geçersiz UUID"})
		return uuid.Nil, false
	}
	return id, true
}

func isUniqueViolation(err error) bool { return sqlState(err) == "23505" }
func isFKViolation(err error) bool     { return sqlState(err) == "23503" }

func sqlState(err error) string {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return pgErr.SQLState()
	}
	return ""
}
