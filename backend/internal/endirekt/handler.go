// Package endirekt — endirekt giderler: proje kalem listesi, planlanan tutar
// (adet × süre × birim fiyat) ve kalemlere işlenen gerçekleşen giderler.
// Ödeme tarihi girilen gider cash_events'e çıkış olarak yazılır.
package endirekt

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

const kaynak = "endirekt_gider"

type Handler struct {
	pool *pgxpool.Pool
	rec  *audit.Recorder
}

func NewHandler(pool *pgxpool.Pool, rec *audit.Recorder) *Handler {
	return &Handler{pool: pool, rec: rec}
}

type Kalem struct {
	ID          string   `json:"id"`
	Kategori    string   `json:"kategori"`
	Bolum       string   `json:"bolum"`
	Ad          string   `json:"ad"`
	Birim       string   `json:"birim"`
	Miktar      *float64 `json:"miktar"`
	Sure        *float64 `json:"sure"`
	BirimFiyat  *float64 `json:"birim_fiyat"`
	Planlanan   float64  `json:"planlanan"`
	Gerceklesen float64  `json:"gerceklesen"`
}

type Gider struct {
	ID          string  `json:"id"`
	Tarih       string  `json:"tarih"`
	Tutar       float64 `json:"tutar"`
	Tedarikci   string  `json:"tedarikci"`
	FaturaNo    string  `json:"fatura_no"`
	Aciklama    string  `json:"aciklama"`
	OdemeTarihi string  `json:"odeme_tarihi"`
}

// planlananSQL — süre boşsa tek seferlik kalemdir (çarpan 1).
const planlananSQL = `round(COALESCE(k.miktar,0) * COALESCE(k.sure,1) * COALESCE(k.birim_fiyat,0), 2)`

func parseID(w http.ResponseWriter, r *http.Request, p string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, p))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz kimlik.", map[string]string{p: "geçersiz UUID"})
		return uuid.Nil, false
	}
	return id, true
}

func sqlState(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

func yok(w http.ResponseWriter, r *http.Request, ne string) {
	httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, ne+" bulunamadı.", nil)
}

// yaz — tx içinde değişikliği uygular, denetim izine ekler ve commit eder.
func (h *Handler) yaz(ctx context.Context, entity, id string, action audit.Action, after map[string]interface{}, fn func(pgx.Tx) error) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := fn(tx); err != nil {
		return err
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: m.ActorID, Entity: entity, EntityID: id, Action: action, After: after, IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// List — kategoriler ve projenin kalemleri (planlanan ve gerçekleşen ile).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT k.id::text, k.kategori, k.bolum, k.ad, k.birim, k.miktar::float8, k.sure::float8, k.birim_fiyat::float8,
		       `+planlananSQL+`::float8,
		       COALESCE((SELECT sum(g.tutar) FROM endirekt_giderleri g WHERE g.kalem_id=k.id),0)::float8
		FROM endirekt_kalemleri k
		WHERE k.project_id=$1 ORDER BY k.sira, k.created_at, k.ad`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Kalem])
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if list == nil {
		list = []Kalem{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"kategoriler": Kategoriler, "kalemler": list})
}

// Sablon — standart kalem listesini projeye ekler; var olanlar atlanır.
func (h *Handler) Sablon(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	var eklenen int64
	err := h.yaz(r.Context(), "endirekt_kalemleri", pid.String(), audit.ActionInsert, map[string]interface{}{"sablon": true},
		func(tx pgx.Tx) error {
			sira := 0
			for _, s := range sablon {
				for _, ad := range s.adlar {
					sira += 10
					tag, err := tx.Exec(r.Context(), `
						INSERT INTO endirekt_kalemleri (project_id, kategori, bolum, ad, birim, sira)
						VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
						pid, s.kategori, s.bolum, ad, s.birim, sira)
					if err != nil {
						return err
					}
					eklenen += tag.RowsAffected()
				}
			}
			return nil
		})
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"eklenen": eklenen})
}

type kalemReq struct {
	ID         string   `json:"id"`
	Kategori   string   `json:"kategori"`
	Bolum      string   `json:"bolum"`
	Ad         string   `json:"ad"`
	Birim      string   `json:"birim"`
	Miktar     *float64 `json:"miktar"`
	Sure       *float64 `json:"sure"`
	BirimFiyat *float64 `json:"birim_fiyat"`
}

func kalemDenetle(k *kalemReq) map[string]string {
	k.Ad, k.Bolum, k.Birim = strings.TrimSpace(k.Ad), strings.TrimSpace(k.Bolum), strings.TrimSpace(k.Birim)
	if k.Birim == "" {
		k.Birim = "adet"
	}
	f := map[string]string{}
	if !slices.ContainsFunc(Kategoriler, func(c Kategori) bool { return c.Kod == k.Kategori }) {
		f["kategori"] = "kategori seçin"
	}
	if k.Ad == "" || len([]rune(k.Ad)) > 200 {
		f["ad"] = "ad zorunlu (en fazla 200 karakter)"
	}
	for ad, x := range map[string]struct {
		v   *float64
		max float64
	}{"miktar": {k.Miktar, 1e9}, "sure": {k.Sure, 1000}, "birim_fiyat": {k.BirimFiyat, 1e10}} {
		if x.v != nil && (*x.v < 0 || *x.v > x.max) {
			f[ad] = "geçersiz değer"
		}
	}
	return f
}

// SaveKalem — kalem ekler ya da günceller (id doluysa).
func (h *Handler) SaveKalem(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	var k kalemReq
	if !httpx.DecodeJSON(w, r, &k) {
		return
	}
	f := kalemDenetle(&k)
	id, action := uuid.New(), audit.ActionInsert
	if k.ID != "" {
		var err error
		if id, err = uuid.Parse(k.ID); err != nil {
			f["id"] = "geçersiz kimlik"
		}
		action = audit.ActionUpdate
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	err := h.yaz(r.Context(), "endirekt_kalemleri", id.String(), action,
		map[string]interface{}{"ad": k.Ad, "miktar": k.Miktar, "sure": k.Sure, "birim_fiyat": k.BirimFiyat},
		func(tx pgx.Tx) error {
			if action == audit.ActionInsert {
				_, err := tx.Exec(r.Context(), `
					INSERT INTO endirekt_kalemleri (id, project_id, kategori, bolum, ad, birim, miktar, sure, birim_fiyat, sira)
					SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9, COALESCE(max(sira),0)+10 FROM endirekt_kalemleri WHERE project_id=$2`,
					id, pid, k.Kategori, k.Bolum, k.Ad, k.Birim, k.Miktar, k.Sure, k.BirimFiyat)
				return err
			}
			tag, err := tx.Exec(r.Context(), `
				UPDATE endirekt_kalemleri SET bolum=$3, ad=$4, birim=$5, miktar=$6, sure=$7, birim_fiyat=$8
				WHERE id=$1 AND project_id=$2`, id, pid, k.Bolum, k.Ad, k.Birim, k.Miktar, k.Sure, k.BirimFiyat)
			if err == nil && tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			return err
		})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Kalem")
	case sqlState(err) == "23505":
		httpx.ValidationFailed(w, r, map[string]string{"ad": "bu bölümde aynı adlı kalem var"})
	case err != nil:
		httpx.Internal(w, r)
	default:
		httpx.JSON(w, http.StatusOK, map[string]any{"id": id})
	}
}

// DeleteKalem — gideri olmayan kalemi siler.
func (h *Handler) DeleteKalem(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	err := h.yaz(r.Context(), "endirekt_kalemleri", id.String(), audit.ActionDelete, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `DELETE FROM endirekt_kalemleri WHERE id=$1 AND project_id=$2`, id, pid)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Kalem")
	case sqlState(err) == "23503":
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, "Bu kaleme gider girilmiş; önce giderleri silin.", nil)
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ListGiderler — bir kalemin giderleri.
func (h *Handler) ListGiderler(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT g.id::text, to_char(g.tarih,'YYYY-MM-DD'), g.tutar::float8, g.tedarikci, g.fatura_no, g.aciklama,
		       COALESCE(to_char(g.odeme_tarihi,'YYYY-MM-DD'),'')
		FROM endirekt_giderleri g JOIN endirekt_kalemleri k ON k.id=g.kalem_id
		WHERE k.id=$1 AND k.project_id=$2 ORDER BY g.tarih DESC, g.created_at DESC`, id, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Gider])
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if list == nil {
		list = []Gider{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"giderler": list})
}

type giderReq struct {
	Tarih       string  `json:"tarih"`
	Tutar       float64 `json:"tutar"`
	Tedarikci   string  `json:"tedarikci"`
	FaturaNo    string  `json:"fatura_no"`
	Aciklama    string  `json:"aciklama"`
	OdemeTarihi string  `json:"odeme_tarihi"`
}

// CreateGider — kaleme gerçekleşen gider işler.
func (h *Handler) CreateGider(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	kalemID, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var g giderReq
	if !httpx.DecodeJSON(w, r, &g) {
		return
	}
	f := map[string]string{}
	if _, err := time.Parse(time.DateOnly, g.Tarih); err != nil {
		f["tarih"] = "geçerli bir tarih girin"
	}
	if !(g.Tutar >= 0.01) || g.Tutar > 1e12 {
		f["tutar"] = "tutar sıfırdan büyük olmalı"
	}
	if g.OdemeTarihi != "" {
		if _, err := time.Parse(time.DateOnly, g.OdemeTarihi); err != nil {
			f["odeme_tarihi"] = "geçerli bir tarih girin"
		}
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	id := uuid.New()
	err := h.yaz(r.Context(), "endirekt_giderleri", id.String(), audit.ActionInsert,
		map[string]interface{}{"kalem_id": kalemID, "tarih": g.Tarih, "tutar": g.Tutar},
		func(tx pgx.Tx) error {
			var ad string
			if err := tx.QueryRow(r.Context(), `SELECT ad FROM endirekt_kalemleri WHERE id=$1 AND project_id=$2 FOR SHARE`,
				kalemID, pid).Scan(&ad); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO endirekt_giderleri (id, kalem_id, tarih, tutar, tedarikci, fatura_no, aciklama, odeme_tarihi, created_by)
				VALUES ($1,$2,$3::date,$4,$5,$6,$7,NULLIF($8,'')::date,$9)`,
				id, kalemID, g.Tarih, g.Tutar, strings.TrimSpace(g.Tedarikci), strings.TrimSpace(g.FaturaNo),
				strings.TrimSpace(g.Aciklama), g.OdemeTarihi, uid); err != nil {
				return err
			}
			if g.OdemeTarihi == "" {
				return nil
			}
			_, err := tx.Exec(r.Context(), `
				INSERT INTO cash_events (project_id, direction, source_entity, source_id, description, amount, event_date, created_by)
				VALUES ($1,'out',$2,$3,$4,$5,$6::date,$7)`,
				pid, kaynak, id, "Endirekt gider — "+ad, g.Tutar, g.OdemeTarihi, uid)
			return err
		})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Kalem")
	case err != nil:
		httpx.Internal(w, r)
	default:
		httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
	}
}

// DeleteGider — gideri ve varsa nakit akış satırını siler.
func (h *Handler) DeleteGider(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "giderID")
	if !ok {
		return
	}
	err := h.yaz(r.Context(), "endirekt_giderleri", id.String(), audit.ActionDelete, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `
			DELETE FROM endirekt_giderleri g USING endirekt_kalemleri k
			WHERE g.id=$1 AND k.id=g.kalem_id AND k.project_id=$2`, id, pid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		_, err = tx.Exec(r.Context(), `DELETE FROM cash_events WHERE source_entity=$1 AND source_id=$2`, kaynak, id)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Gider")
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
