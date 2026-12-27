// Package personnel — Personel kaydı ve günlük puantaj CRUD.
package personnel

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/rbac"
)

type Handler struct {
	db   *pgxpool.Pool
	eval *rbac.Evaluator
}

func NewHandler(pool *pgxpool.Pool, eval *rbac.Evaluator) *Handler {
	return &Handler{db: pool, eval: eval}
}

// ── Personel ──────────────────────────────────────────────────────────────────

type Personel struct {
	ID        string `json:"id,omitempty"`
	ProjectID string `json:"project_id,omitempty"`
	AdSoyad   string `json:"ad_soyad"`
	Gorev     string `json:"gorev"`
	Firma     string `json:"firma"`
	// SubcontractorID: personelin bağlı olduğu taşeron; nil = ana yüklenici.
	// Seçilirse firma metni taşeronun adından sunucuda türetilir.
	SubcontractorID *string `json:"subcontractor_id"`
	IsAktif         bool    `json:"is_aktif"`
	Sira            int     `json:"sira"`
	// SGK bilgileri. Güncellemede gönderilmeyen (nil) alan korunur, "" siler.
	TC       *string `json:"tc_kimlik_no,omitempty"`
	SGKGiris *string `json:"sgk_giris_tarihi,omitempty"`
	SGKCikis *string `json:"sgk_cikis_tarihi,omitempty"`
	Telefon  *string `json:"telefon,omitempty"`
}

// sgkDuzenle — gönderilen SGK alanlarını doğrular ve normalleştirir.
func sgkDuzenle(p *Personel) map[string]string {
	f := map[string]string{}
	if p.TC != nil {
		*p.TC = strings.TrimSpace(*p.TC)
		if *p.TC != "" && !validTC(*p.TC) {
			f["tc_kimlik_no"] = "geçersiz T.C. kimlik no"
		}
	}
	for k, v := range map[string]*string{"sgk_giris_tarihi": p.SGKGiris, "sgk_cikis_tarihi": p.SGKCikis} {
		if v == nil {
			continue
		}
		t, ok := parseTarih(*v)
		if !ok {
			f[k] = "geçerli bir tarih girin"
		}
		*v = t
	}
	if p.SGKGiris != nil && p.SGKCikis != nil && *p.SGKGiris != "" && *p.SGKCikis != "" && *p.SGKCikis < *p.SGKGiris {
		f["sgk_cikis_tarihi"] = "giriş tarihinden önce olamaz"
	}
	if p.SGKCikis != nil && ayrilmis(*p.SGKCikis, time.Now()) {
		p.IsAktif = false
	}
	return f
}

func tcCakismasi(err error) bool {
	var pg interface{ SQLState() string }
	return errors.As(err, &pg) && pg.SQLState() == "23505"
}

// resolveFirma — subcontractor_id verilmişse taşeronun projeye ait olduğunu
// doğrular ve firma metnini adından türetir.
func (h *Handler) resolveFirma(r *http.Request, pid uuid.UUID, p *Personel) (map[string]string, error) {
	if p.SubcontractorID == nil || *p.SubcontractorID == "" {
		// Taşeron seçilmedi = ana yüklenici. Serbest firma metni kabul edilmez:
		// bağ yalnızca subcontractor_id ile tutulur (tutarsızlığı önler).
		p.SubcontractorID = nil
		p.Firma = ""
		return nil, nil
	}
	sid, err := uuid.Parse(*p.SubcontractorID)
	if err != nil {
		return map[string]string{"subcontractor_id": "geçersiz UUID"}, nil
	}
	var name string
	err = h.db.QueryRow(r.Context(),
		`SELECT company_name FROM subcontractors WHERE id=$1 AND project_id=$2 AND deleted_at IS NULL`,
		sid, pid).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]string{"subcontractor_id": "taşeron bu projeye ait değil"}, nil
	}
	if err != nil {
		return nil, err
	}
	p.Firma = name
	return nil, nil
}

func (h *Handler) ListPersonel(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT pp.id, pp.project_id, pp.ad_soyad, pp.gorev,
		       COALESCE(s.company_name, pp.firma, ''), pp.subcontractor_id::text, pp.is_aktif, pp.sira,
		       pp.tc_kimlik_no, to_char(pp.sgk_giris_tarihi,'YYYY-MM-DD'),
		       to_char(pp.sgk_cikis_tarihi,'YYYY-MM-DD'), pp.telefon
		FROM project_personnel pp
		LEFT JOIN subcontractors s ON s.id = pp.subcontractor_id
		WHERE pp.project_id=$1
		ORDER BY pp.sira, pp.ad_soyad`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()

	// Kimlik no ve telefon kişisel veridir: tamamını yalnız düzenleme yetkisi görür.
	tam := false
	if uid, ok := auth.UserIDFrom(r.Context()); ok {
		tam, _ = h.eval.Can(r.Context(), uid, &pid, "projects.edit")
	}

	list := []Personel{}
	for rows.Next() {
		var p Personel
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.AdSoyad, &p.Gorev, &p.Firma, &p.SubcontractorID, &p.IsAktif, &p.Sira,
			&p.TC, &p.SGKGiris, &p.SGKCikis, &p.Telefon); err != nil {
			httpx.Internal(w, r)
			return
		}
		if !tam {
			p.Telefon = nil
			if p.TC != nil {
				m := maskTC(*p.TC)
				p.TC = &m
			}
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"personnel": list})
}

func (h *Handler) CreatePersonel(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	var body Personel
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	if body.AdSoyad == "" {
		httpx.ValidationFailed(w, r, map[string]string{"ad_soyad": "Boş bırakılamaz"})
		return
	}
	if body.Gorev == "" {
		body.Gorev = "İşçi"
	}
	if f := sgkDuzenle(&body); len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	if fields, err := h.resolveFirma(r, pid, &body); err != nil {
		httpx.Internal(w, r)
		return
	} else if fields != nil {
		httpx.ValidationFailed(w, r, fields)
		return
	}

	var id string
	err = h.db.QueryRow(r.Context(), `
		INSERT INTO project_personnel (project_id, ad_soyad, gorev, firma, subcontractor_id, is_aktif, sira,
			tc_kimlik_no, sgk_giris_tarihi, sgk_cikis_tarihi, telefon)
		VALUES ($1,$2,$3,$4,$5::uuid,$6,$7,NULLIF($8,''),NULLIF($9,'')::date,NULLIF($10,'')::date,NULLIF($11,'')) RETURNING id`,
		pid, body.AdSoyad, body.Gorev, nilStr(body.Firma), body.SubcontractorID, body.IsAktif, body.Sira,
		strOr(body.TC), strOr(body.SGKGiris), strOr(body.SGKCikis), strOr(body.Telefon),
	).Scan(&id)
	if tcCakismasi(err) {
		httpx.ValidationFailed(w, r, map[string]string{"tc_kimlik_no": "bu kimlik no projede zaten kayıtlı"})
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (h *Handler) UpdatePersonel(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	personelID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz personel ID.", nil)
		return
	}
	var body Personel
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	if fields, err := h.resolveFirma(r, pid, &body); err != nil {
		httpx.Internal(w, r)
		return
	} else if fields != nil {
		httpx.ValidationFailed(w, r, fields)
		return
	}
	if f := sgkDuzenle(&body); len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	tag, err := h.db.Exec(r.Context(), `
		UPDATE project_personnel SET
		    ad_soyad=COALESCE(NULLIF($3,''), ad_soyad),
		    gorev=COALESCE(NULLIF($4,''), gorev),
		    firma=$5, subcontractor_id=$6::uuid, is_aktif=$7, sira=$8, updated_at=NOW(),
		    tc_kimlik_no=CASE WHEN $9::text IS NULL THEN tc_kimlik_no ELSE NULLIF($9,'') END,
		    sgk_giris_tarihi=CASE WHEN $10::text IS NULL THEN sgk_giris_tarihi ELSE NULLIF($10,'')::date END,
		    sgk_cikis_tarihi=CASE WHEN $11::text IS NULL THEN sgk_cikis_tarihi ELSE NULLIF($11,'')::date END,
		    telefon=CASE WHEN $12::text IS NULL THEN telefon ELSE NULLIF($12,'') END
		WHERE id=$1 AND project_id=$2`,
		personelID, pid, body.AdSoyad, body.Gorev, nilStr(body.Firma), body.SubcontractorID, body.IsAktif, body.Sira,
		body.TC, body.SGKGiris, body.SGKCikis, body.Telefon,
	)
	if tcCakismasi(err) {
		httpx.ValidationFailed(w, r, map[string]string{"tc_kimlik_no": "bu kimlik no projede zaten kayıtlı"})
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Personel bulunamadı.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) DeletePersonel(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	personelID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz personel ID.", nil)
		return
	}
	tag, err := h.db.Exec(r.Context(),
		`DELETE FROM project_personnel WHERE id=$1 AND project_id=$2`, personelID, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Personel bulunamadı.", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Puantaj ───────────────────────────────────────────────────────────────────

type PuantajEntry struct {
	ID         string  `json:"id,omitempty"`
	PersonelID string  `json:"personel_id"`
	Tarih      string  `json:"tarih"`
	Durum      string  `json:"durum"`
	MesaiSaat  float64 `json:"mesai_saat"`
	NotMetin   string  `json:"not_metin"`
}

// GetPuantaj — belirli tarih aralığındaki tüm girişleri döner.
func (h *Handler) GetPuantaj(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "from ve to parametreleri gereklidir.", nil)
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT id, personel_id, TO_CHAR(tarih,'YYYY-MM-DD'), durum, mesai_saat, COALESCE(not_metin,'')
		FROM project_puantaj
		WHERE project_id=$1 AND tarih BETWEEN $2::date AND $3::date
		ORDER BY tarih, personel_id`, pid, from, to)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()

	entries := []PuantajEntry{}
	for rows.Next() {
		var e PuantajEntry
		if err := rows.Scan(&e.ID, &e.PersonelID, &e.Tarih, &e.Durum, &e.MesaiSaat, &e.NotMetin); err != nil {
			httpx.Internal(w, r)
			return
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// UpsertPuantaj — tek bir giriş ekler/günceller (personel_id + tarih unique).
func (h *Handler) UpsertPuantaj(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	var body PuantajEntry
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	if body.PersonelID == "" || body.Tarih == "" {
		httpx.ValidationFailed(w, r, map[string]string{
			"personel_id": "Gereklidir",
			"tarih":       "Gereklidir",
		})
		return
	}
	validDurum := map[string]bool{"mevcut": true, "devamsiz": true, "izinli": true, "raporlu": true}
	if !validDurum[body.Durum] {
		body.Durum = "mevcut"
	}
	personelID, err := uuid.Parse(body.PersonelID)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz personel ID.", nil)
		return
	}

	// Düzenleme penceresi: sadece bugün ve dün. Daha eski günler, gerçek
	// sahadaki gibi, yönetici müdahalesi olmadan değiştirilemez.
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if body.Tarih != today && body.Tarih != yesterday {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Sadece bugün ve dün için puantaj girişi yapılabilir. Daha eski günler için yöneticinize başvurun.", nil)
		return
	}

	// İlgili güne ait günlük rapor zaten gönderilmişse (Submitted), puantaj
	// da o günün kaydı sayılır ve değiştirilemez.
	var submitted bool
	if err := h.db.QueryRow(r.Context(), `
		SELECT EXISTS (
		    SELECT 1 FROM daily_reports dr
		    WHERE dr.project_id=$1 AND dr.report_date=$2::date AND dr.deleted_at IS NULL
		      AND dr.status='Submitted'
		      AND dr.revision_no = (
		          SELECT max(x.revision_no) FROM daily_reports x
		          WHERE x.project_id=dr.project_id AND x.report_date=dr.report_date
		            AND x.deleted_at IS NULL))`,
		pid, body.Tarih).Scan(&submitted); err != nil {
		httpx.Internal(w, r)
		return
	}
	if submitted {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"İlgili günlük rapor basıldı, geçmişe dönük veri değişikliği yapmak için yöneticinize başvurun.", nil)
		return
	}

	// Personel Yönetimi'nde pasife alınmış personele puantaj girişi
	// yapılamaz — frontend zaten bu satırları gizler, burası son savunma
	// hattı (doğrudan API çağrısıyla da atlatılamasın diye).
	var isAktif bool
	if err := h.db.QueryRow(r.Context(), `
		SELECT is_aktif FROM project_personnel WHERE id=$1 AND project_id=$2`,
		personelID, pid).Scan(&isAktif); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Personel bulunamadı.", nil)
			return
		}
		httpx.Internal(w, r)
		return
	}
	if !isAktif {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Bu personel pasif durumda, puantaj girişi yapılamaz.", nil)
		return
	}

	var id string
	err = h.db.QueryRow(r.Context(), `
		INSERT INTO project_puantaj (project_id, personel_id, tarih, durum, mesai_saat, not_metin)
		VALUES ($1,$2,$3::date,$4,$5,$6)
		ON CONFLICT (personel_id, tarih) DO UPDATE SET
		    durum=EXCLUDED.durum, mesai_saat=EXCLUDED.mesai_saat,
		    not_metin=EXCLUDED.not_metin, updated_at=NOW()
		RETURNING id`,
		pid, personelID, body.Tarih, body.Durum, body.MesaiSaat, nilStr(body.NotMetin),
	).Scan(&id)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id})
}

func nilStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
