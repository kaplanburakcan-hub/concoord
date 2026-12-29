// Package endirekt — endirekt giderler: proje kalem listesi, planlanan tutar
// (adet × süre × birim fiyat) ve kalemlere işlenen gerçekleşen giderler.
// Ödeme tarihi girilen gider cash_events'e çıkış olarak yazılır.
package endirekt

import (
	"context"
	"errors"
	"math"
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
	IsSuresince bool     `json:"is_suresince"`
	BirimFiyat  *float64 `json:"birim_fiyat"`
	Planlanan   float64  `json:"planlanan"`
	Gerceklesen float64  `json:"gerceklesen"`
	// MaasGideri: Gerceklesen içindeki otomatik maaş tahakkuku.
	MaasGideri float64 `json:"maas_gideri"`
	// KiraGideri: Gerceklesen içindeki makine kirası (hesap + fatura).
	KiraGideri float64 `json:"kira_gideri"`
	// FaturaGideri: Gerceklesen içindeki sipariş faturaları.
	FaturaGideri float64 `json:"fatura_gideri"`
	// HakedisGideri: Gerceklesen içindeki kesinleşen taşeron hakedişleri.
	HakedisGideri float64 `json:"hakedis_gideri"`
	// Taseron: kaleme atanmış taşeron adları.
	Taseron string `json:"taseron"`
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

type SiparisFaturasi struct {
	POID      string  `json:"po_id"`
	PONo      string  `json:"po_no"`
	Tedarikci string  `json:"tedarikci"`
	FaturaNo  string  `json:"fatura_no"`
	Tarih     string  `json:"tarih"`
	Tutar     float64 `json:"tutar"`
}

// planlananSQL — $2 işin süresi (ay; bilinmiyorsa NULL). "İş süresince" kalemde
// çarpan işin süresidir; birimi "ay" olanda miktar zaten aydır, ayrıca sorulmaz.
// Süre boşsa kalem tek seferliktir (çarpan 1).
const planlananSQL = `round(
	CASE WHEN k.is_suresince AND k.birim='ay' AND $2::int IS NOT NULL THEN 1 ELSE COALESCE(k.miktar,0) END
	* COALESCE(CASE WHEN k.is_suresince THEN $2::int END, k.sure, 1)
	* COALESCE(k.birim_fiyat,0), 2)`

// IsSuresi: işin süresi ve hangi kayıttan alındığı.
type IsSuresi struct {
	Ay     *int   `json:"ay"`
	Gun    int    `json:"gun"`
	Kaynak string `json:"kaynak"`
}

// ayaCevir: gün sayısını en yakın tam aya yuvarlar (en az 1).
func ayaCevir(gun int) int {
	return max(1, int(math.Round(float64(gun)/30.4375)))
}

// isSuresi — ana sözleşmedeki iş süresi ile proje başlangıç–bitiş tarihlerinden
// uzun olanı; süre uzatımı hangisine işlenmişse hesaba girer.
func (h *Handler) isSuresi(ctx context.Context, pid uuid.UUID) (IsSuresi, error) {
	var sozlesme, proje int
	err := h.pool.QueryRow(ctx, `
		SELECT COALESCE((SELECT max(is_suresi_gun) FROM project_main_contracts WHERE project_id=$1),0),
		       COALESCE((SELECT end_date - start_date FROM projects WHERE id=$1),0)`, pid).Scan(&sozlesme, &proje)
	if err != nil {
		return IsSuresi{}, err
	}
	s := IsSuresi{Gun: sozlesme, Kaynak: "Ana Sözleşme iş süresi"}
	if proje > sozlesme {
		s = IsSuresi{Gun: proje, Kaynak: "proje başlangıç–bitiş tarihleri"}
	}
	if s.Gun <= 0 {
		return IsSuresi{}, nil
	}
	ay := ayaCevir(s.Gun)
	s.Ay = &ay
	return s, nil
}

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
	sure, err := h.isSuresi(r.Context(), pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT k.id::text, k.kategori, k.bolum, k.ad, k.birim, k.miktar::float8, k.sure::float8, k.is_suresince, k.birim_fiyat::float8,
		       `+planlananSQL+`::float8,
		       COALESCE((SELECT sum(g.tutar) FROM endirekt_giderleri g WHERE g.kalem_id=k.id),0)::float8,
		       0::float8, 0::float8,
		       COALESCE((SELECT sum(f.tutar) FROM po_faturalari f JOIN purchase_orders o ON o.id=f.po_id
		                 WHERE o.endirekt_kalem_id=k.id AND o.deleted_at IS NULL),0)::float8,
		       `+hakedisToplamSQL+`, `+taseronAdlariSQL+`
		FROM endirekt_kalemleri k
		WHERE k.project_id=$1 ORDER BY k.sira, k.created_at, k.ad`, pid, sure.Ay)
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
	// Personel maaşları bağlı oldukları kalemin gerçekleşenine eklenir.
	maaslar, _, err := h.maaslar(r.Context(), pid, bugunUTC())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	maas := map[string]float64{}
	baglanmamis := 0.0
	for _, m := range maaslar {
		if m.KalemID == "" {
			baglanmamis += m.Toplam
		}
		maas[m.KalemID] += m.Toplam
	}
	makineler, err := h.kiralar(r.Context(), pid, bugunUTC())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	kiralar := map[string]float64{}
	baglanmamisKira := 0.0
	for _, m := range makineler {
		if m.KalemID == "" {
			baglanmamisKira += m.Toplam
		}
		kiralar[m.KalemID] += m.Toplam
	}
	for i := range list {
		id := list[i].ID
		list[i].MaasGideri = math.Round(maas[id]*100) / 100
		list[i].KiraGideri = math.Round(kiralar[id]*100) / 100
		list[i].Gerceklesen = math.Round((list[i].Gerceklesen+list[i].FaturaGideri+list[i].HakedisGideri+maas[id]+kiralar[id])*100) / 100
	}
	disiplinler, err := Disiplinler(r.Context(), h.pool, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"disiplinler": disiplinler, "kategoriler": Kategoriler, "kalemler": list, "is_suresi": sure,
		"baglanmamis_maas": math.Round(baglanmamis*100) / 100,
		"baglanmamis_kira": math.Round(baglanmamisKira*100) / 100})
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
						INSERT INTO endirekt_kalemleri (project_id, kategori, bolum, ad, birim, sira, is_suresince)
						VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`,
						pid, s.kategori, s.bolum, ad, s.birim, sira, slices.Contains(aylikKategoriler, s.kategori))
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
	// Gönderilmezse: yeni kalemde başlığa göre, güncellemede eski değer.
	IsSuresince *bool `json:"is_suresince"`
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
		map[string]interface{}{"ad": k.Ad, "miktar": k.Miktar, "sure": k.Sure, "birim_fiyat": k.BirimFiyat, "is_suresince": k.IsSuresince},
		func(tx pgx.Tx) error {
			if action == audit.ActionInsert {
				_, err := tx.Exec(r.Context(), `
					INSERT INTO endirekt_kalemleri (id, project_id, kategori, bolum, ad, birim, miktar, sure, birim_fiyat, is_suresince, sira)
					SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,COALESCE($10::boolean,$11), COALESCE(max(sira),0)+10 FROM endirekt_kalemleri WHERE project_id=$2`,
					id, pid, k.Kategori, k.Bolum, k.Ad, k.Birim, k.Miktar, k.Sure, k.BirimFiyat,
					k.IsSuresince, slices.Contains(aylikKategoriler, k.Kategori))
				return err
			}
			tag, err := tx.Exec(r.Context(), `
				UPDATE endirekt_kalemleri SET bolum=$3, ad=$4, birim=$5, miktar=$6, sure=$7, birim_fiyat=$8,
					is_suresince=COALESCE($9::boolean, is_suresince)
				WHERE id=$1 AND project_id=$2`, id, pid, k.Bolum, k.Ad, k.Birim, k.Miktar, k.Sure, k.BirimFiyat, k.IsSuresince)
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
	var faturali bool
	if err := h.pool.QueryRow(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM purchase_orders o JOIN po_faturalari f ON f.po_id=o.id
		WHERE o.endirekt_kalem_id=$1 AND o.project_id=$2 AND o.deleted_at IS NULL)`, id, pid).Scan(&faturali); err != nil {
		httpx.Internal(w, r)
		return
	}
	if faturali {
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict,
			"Bu kaleme bağlı siparişlerde fatura var; önce siparişin kalem bağını değiştirin.", nil)
		return
	}
	err := h.yaz(r.Context(), "endirekt_kalemleri", id.String(), audit.ActionDelete, nil, func(tx pgx.Tx) error {
		// Pozu sözleşme ekranından silinmiş, hakedişe girmemiş atamalar silmeyi engellemesin.
		if _, err := tx.Exec(r.Context(), `
			DELETE FROM endirekt_taseron t USING work_items w
			WHERE t.kalem_id=$1 AND w.id=t.work_item_id AND w.deleted_at IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM progress_payment_items i WHERE i.work_item_id=w.id)`, id); err != nil {
			return err
		}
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
		httpx.Error(w, r, http.StatusConflict, httpx.CodeConflict, "Bu kaleme gider girilmiş ya da taşeron atanmış; önce onları kaldırın.", nil)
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
	// Sipariş faturaları salt okunur gösterilir (aynı tutar elle tekrar girilmesin).
	rows, err = h.pool.Query(r.Context(), `
		SELECT o.id::text, o.po_no, o.supplier_name, f.fatura_no, to_char(f.tarih,'YYYY-MM-DD'), f.tutar::float8
		FROM po_faturalari f JOIN purchase_orders o ON o.id=f.po_id
		WHERE o.endirekt_kalem_id=$1 AND o.project_id=$2 AND o.deleted_at IS NULL
		ORDER BY f.tarih DESC, f.created_at DESC`, id, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	faturalar, err := pgx.CollectRows(rows, pgx.RowToStructByPos[SiparisFaturasi])
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if faturalar == nil {
		faturalar = []SiparisFaturasi{}
	}
	atamalar, hakedisler, err := h.taseronlar(r.Context(), pid, id)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"giderler": list, "faturalar": faturalar,
		"taseronlar": atamalar, "hakedisler": hakedisler})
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
