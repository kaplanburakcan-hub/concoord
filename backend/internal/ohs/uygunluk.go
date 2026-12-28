package ohs

// Personel uygunluğu: göreve göre gerekli belge/eğitim, muayene ve KKD'nin
// kişi bazında eksik ya da süresi geçmiş olanları. Belge ve muayene tarihleri
// elle girilir; KKD durumu zimmet tutanaklarından hesaplanır.

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/httpx"
)

const (
	durumTamam      = "tamam"
	durumYaklasiyor = "yaklasiyor"
	durumGecmis     = "suresi_gecmis"
	durumEksik      = "eksik"
	durumUygunDegil = "uygun_degil"

	yaklasmaGun  = 30
	maxTopluKisi = 500
)

type Gereklilik struct {
	ID           string   `json:"id"`
	Tur          string   `json:"tur"`
	Ad           string   `json:"ad"`
	KKDID        *string  `json:"kkd_id"`
	Gorevler     []string `json:"gorevler"`
	GecerlilikAy *int     `json:"gecerlilik_ay"`
	Aktif        bool     `json:"aktif"`
}

type uygunlukKalemi struct {
	GereklilikID string  `json:"gereklilik_id"`
	Durum        string  `json:"durum"`
	Tarih        *string `json:"tarih"`
	Bitis        *string `json:"bitis"`
	KayitID      *string `json:"kayit_id"`
}

type uygunlukKisi struct {
	ID       string           `json:"id"`
	AdSoyad  string           `json:"ad_soyad"`
	Gorev    string           `json:"gorev"`
	Firma    string           `json:"firma"`
	Kalemler []uygunlukKalemi `json:"kalemler"`
}

// kayit — bir gerekliliği karşılayan en güncel kayıt (belge, muayene ya da zimmet).
type kayit struct {
	id    *string
	tarih time.Time
	bitis *time.Time
	sonuc string
}

func gorevAnahtari(s string) string {
	return strings.ToLowerSpecial(unicode.TurkishCase, strings.TrimSpace(s))
}

func gerekliMi(g Gereklilik, gorev string) bool {
	return len(g.Gorevler) == 0 || slices.ContainsFunc(g.Gorevler, func(x string) bool {
		return gorevAnahtari(x) == gorevAnahtari(gorev)
	})
}

// ayEkle — ay sonu taşmadan ay ekler (31 Ocak + 1 ay = Şubat'ın son günü).
func ayEkle(t time.Time, ay int) time.Time {
	s := t.AddDate(0, ay, 0)
	if s.Day() != t.Day() {
		s = s.AddDate(0, 0, -s.Day())
	}
	return s
}

// durumHesapla — kaydın bugün itibarıyla durumunu ve bitiş tarihini döner.
// Bitiş girilmişse o, yoksa tarih + geçerlilik süresi esastır.
func durumHesapla(k *kayit, gecerlilikAy *int, bugun time.Time) (string, *time.Time) {
	if k == nil {
		return durumEksik, nil
	}
	bitis := k.bitis
	if bitis == nil && gecerlilikAy != nil {
		b := ayEkle(k.tarih, *gecerlilikAy)
		bitis = &b
	}
	switch {
	case k.sonuc == "uygun_degil":
		return durumUygunDegil, bitis
	case bitis == nil:
		return durumTamam, nil
	case bitis.Before(bugun):
		return durumGecmis, bitis
	case !bitis.After(bugun.AddDate(0, 0, yaklasmaGun)):
		return durumYaklasiyor, bitis
	}
	return durumTamam, bitis
}

func bugunTarihi() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func gunStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

// ListUygunluk — gereklilikler ve aktif personelin her biri için durumu.
func (h *Handler) ListUygunluk(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	_, sub, ok := h.requireScope(w, r, pid)
	if !ok {
		return
	}
	ctx := r.Context()

	gs := []Gereklilik{}
	rows, err := h.pool.Query(ctx, `
		SELECT id::text, tur, ad, kkd_id::text, gorevler, gecerlilik_ay, aktif
		FROM isg_gereklilikler ORDER BY tur, ad`)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	gs, err = pgx.AppendRows(gs, rows, pgx.RowToStructByPos[Gereklilik])
	if err != nil {
		httpx.Internal(w, r)
		return
	}

	kisiler := []uygunlukKisi{}
	rows, err = h.pool.Query(ctx, `
		SELECT pp.id::text, pp.ad_soyad, pp.gorev, COALESCE(s.company_name, pp.firma, '')
		FROM project_personnel pp
		LEFT JOIN subcontractors s ON s.id = pp.subcontractor_id
		WHERE pp.project_id=$1 AND pp.is_aktif
		  AND (pp.sgk_cikis_tarihi IS NULL OR pp.sgk_cikis_tarihi >= CURRENT_DATE)
		  AND ($2::uuid IS NULL OR pp.subcontractor_id=$2)
		ORDER BY pp.ad_soyad`, pid, sub)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var k uygunlukKisi
		if rows.Scan(&k.ID, &k.AdSoyad, &k.Gorev, &k.Firma) != nil {
			httpx.Internal(w, r)
			return
		}
		kisiler = append(kisiler, k)
	}
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}

	// En güncel kayıt, kişi+gereklilik başına.
	kayitlar := map[[2]string]*kayit{}
	rows, err = h.pool.Query(ctx, `
		SELECT DISTINCT ON (k.personel_id, k.gereklilik_id)
		       k.personel_id::text, k.gereklilik_id::text, k.id::text, k.tarih, k.bitis, COALESCE(k.sonuc,'')
		FROM isg_personel_kayitlari k
		JOIN project_personnel pp ON pp.id = k.personel_id
		WHERE pp.project_id=$1
		ORDER BY k.personel_id, k.gereklilik_id, k.tarih DESC`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var pers, ger, id string
		k := &kayit{}
		if rows.Scan(&pers, &ger, &id, &k.tarih, &k.bitis, &k.sonuc) != nil {
			httpx.Internal(w, r)
			return
		}
		k.id = &id
		kayitlar[[2]string{pers, ger}] = k
	}
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}

	// Kişideki KKD: reddedilmemiş, silinmemiş ve iade edilmemiş zimmetler.
	zimmetler := map[[2]string]time.Time{}
	rows, err = h.pool.Query(ctx, `
		SELECT t.personel_id::text, z.kkd_id::text, max(t.tarih)
		FROM zimmet_kalemleri z
		JOIN saha_tutanaklari t ON t.id = z.tutanak_id
		WHERE t.project_id=$1 AND t.tip='zimmet' AND t.deleted_at IS NULL
		  AND t.durum <> 'reddedildi' AND t.iade_tarihi IS NULL
		  AND t.personel_id IS NOT NULL AND z.kkd_id IS NOT NULL
		GROUP BY 1, 2`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var pers, kkd string
		var t time.Time
		if rows.Scan(&pers, &kkd, &t) != nil {
			httpx.Internal(w, r)
			return
		}
		zimmetler[[2]string{pers, kkd}] = t
	}
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}

	bugun := bugunTarihi()
	for i := range kisiler {
		p := &kisiler[i]
		p.Kalemler = []uygunlukKalemi{}
		for _, g := range gs {
			if !g.Aktif || !gerekliMi(g, p.Gorev) {
				continue
			}
			k := kayitlar[[2]string{p.ID, g.ID}]
			if g.KKDID != nil {
				k = nil
				if t, var_ := zimmetler[[2]string{p.ID, *g.KKDID}]; var_ {
					k = &kayit{tarih: t}
				}
			}
			durum, bitis := durumHesapla(k, g.GecerlilikAy, bugun)
			kalem := uygunlukKalemi{GereklilikID: g.ID, Durum: durum, Bitis: gunStr(bitis)}
			if k != nil {
				kalem.Tarih, kalem.KayitID = gunStr(&k.tarih), k.id
			}
			p.Kalemler = append(p.Kalemler, kalem)
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"gereklilikler": gs, "personel": kisiler})
}

type uygunlukKayitReq struct {
	PersonelIDs  []string `json:"personel_ids"`
	GereklilikID string   `json:"gereklilik_id"`
	Tarih        string   `json:"tarih"`
	Bitis        string   `json:"bitis"`
	Sonuc        string   `json:"sonuc"`
}

// SaveUygunlukKayit — seçilen kişilere aynı belge/muayene tarihini işler.
// Aynı tarihli kayıt varsa güncellenir (yanlış girişi düzeltmek için).
func (h *Handler) SaveUygunlukKayit(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	uid, sub, ok := h.requireScope(w, r, pid)
	if !ok {
		return
	}
	var req uygunlukKayitReq
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	f := map[string]string{}
	if len(req.PersonelIDs) == 0 || len(req.PersonelIDs) > maxTopluKisi {
		f["personel_ids"] = "1 ile 500 arasında kişi seçin"
	}
	ids := make([]uuid.UUID, 0, len(req.PersonelIDs))
	for _, s := range req.PersonelIDs {
		id, err := uuid.Parse(s)
		if err != nil {
			f["personel_ids"] = "geçersiz kimlik"
			break
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	gid, err := uuid.Parse(req.GereklilikID)
	if err != nil {
		f["gereklilik_id"] = "gereklilik seçin"
	}
	tarih, err := time.Parse(time.DateOnly, req.Tarih)
	if err != nil || tarih.After(bugunTarihi()) {
		f["tarih"] = "bugün ya da geçmiş bir tarih girin"
	}
	var bitis *time.Time
	if req.Bitis != "" {
		b, err := time.Parse(time.DateOnly, req.Bitis)
		if err != nil || b.Before(tarih) {
			f["bitis"] = "bitiş tarihi belge tarihinden önce olamaz"
		}
		bitis = &b
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}

	ctx := r.Context()
	var tur string
	err = h.pool.QueryRow(ctx, `SELECT tur FROM isg_gereklilikler WHERE id=$1 AND aktif`, gid).Scan(&tur)
	if errors.Is(err, pgx.ErrNoRows) || tur == "kkd" {
		httpx.ValidationFailed(w, r, map[string]string{"gereklilik_id": "KKD durumu zimmetten gelir; belge ya da muayene seçin"})
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	var sonuc *string
	if tur == "muayene" {
		if req.Sonuc != "uygun" && req.Sonuc != "uygun_degil" {
			httpx.ValidationFailed(w, r, map[string]string{"sonuc": "muayene sonucunu seçin"})
			return
		}
		sonuc = &req.Sonuc
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `
		INSERT INTO isg_personel_kayitlari (personel_id, gereklilik_id, tarih, bitis, sonuc, created_by)
		SELECT pp.id, $3, $4, $5, $6, $7 FROM project_personnel pp
		WHERE pp.id = ANY($1) AND pp.project_id=$2 AND ($8::uuid IS NULL OR pp.subcontractor_id=$8)
		ON CONFLICT (personel_id, gereklilik_id, tarih)
		DO UPDATE SET bitis=EXCLUDED.bitis, sonuc=EXCLUDED.sonuc, created_by=EXCLUDED.created_by`,
		ids, pid, gid, tarih, bitis, sonuc, uid, sub)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() != int64(len(ids)) {
		httpx.ValidationFailed(w, r, map[string]string{"personel_ids": "seçilen kişilerden bazıları bu projede bulunamadı"})
		return
	}
	// Denetim izine muayene sonucu yazılmaz (kişisel sağlık verisi).
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: m.ActorID, Entity: "isg_personel_kayitlari", EntityID: gid.String(), Action: audit.ActionInsert,
		After: map[string]interface{}{"personel_ids": ids, "tarih": req.Tarih},
		IP:    m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"kaydedilen": tag.RowsAffected()})
}

// DeleteUygunlukKayit — yanlış girilen kaydı siler.
func (h *Handler) DeleteUygunlukKayit(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	_, sub, ok := h.requireScope(w, r, pid)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `
		DELETE FROM isg_personel_kayitlari k USING project_personnel pp
		WHERE k.id=$1 AND pp.id=k.personel_id AND pp.project_id=$2
		  AND ($3::uuid IS NULL OR pp.subcontractor_id=$3)`, id, pid, sub)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Kayıt bulunamadı.", nil)
		return
	}
	m := audit.MetaFrom(ctx)
	if err := h.rec.RecordTx(ctx, tx, audit.Entry{
		ActorID: m.ActorID, Entity: "isg_personel_kayitlari", EntityID: id.String(), Action: audit.ActionDelete,
		IP: m.IP, ReqID: m.ReqID,
	}); err != nil {
		httpx.Internal(w, r)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SaveGereklilik — gereklilik ekler ya da günceller (id doluysa). Liste tüm
// projelerde ortaktır. KKD'de ad, KKD listesinden alınır.
func (h *Handler) SaveGereklilik(w http.ResponseWriter, r *http.Request) {
	if _, ok := parseID(w, r, "projectID"); !ok {
		return
	}
	var g Gereklilik
	if !httpx.DecodeJSON(w, r, &g) {
		return
	}
	g.Ad = strings.TrimSpace(g.Ad)
	gorevler := []string{}
	for _, x := range g.Gorevler {
		if x = strings.TrimSpace(x); x != "" && !slices.Contains(gorevler, x) {
			gorevler = append(gorevler, x)
		}
	}
	f := map[string]string{}
	if g.Tur != "belge" && g.Tur != "muayene" && g.Tur != "kkd" {
		f["tur"] = "tür seçin"
	}
	if g.GecerlilikAy != nil && (*g.GecerlilikAy < 1 || *g.GecerlilikAy > 600) {
		f["gecerlilik_ay"] = "1 ile 600 ay arasında olmalı ya da boş bırakılmalı"
	}
	ctx := r.Context()
	if g.Tur == "kkd" {
		g.Ad = ""
		if g.KKDID != nil {
			if kid, err := uuid.Parse(*g.KKDID); err == nil {
				err = h.pool.QueryRow(ctx, `SELECT ad FROM kkd_katalog WHERE id=$1`, kid).Scan(&g.Ad)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					httpx.Internal(w, r)
					return
				}
			}
		}
		if g.Ad == "" {
			f["kkd_id"] = "KKD seçin"
		}
	} else {
		g.KKDID = nil
		if g.Ad == "" {
			f["ad"] = "ad zorunlu"
		}
	}
	var id *uuid.UUID
	if g.ID != "" {
		x, err := uuid.Parse(g.ID)
		if err != nil {
			f["id"] = "geçersiz kimlik"
		}
		id = &x
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}

	var err error
	if id == nil {
		_, err = h.pool.Exec(ctx, `
			INSERT INTO isg_gereklilikler (tur, ad, kkd_id, gorevler, gecerlilik_ay, aktif)
			VALUES ($1,$2,$3,$4,$5,$6)`, g.Tur, g.Ad, g.KKDID, gorevler, g.GecerlilikAy, g.Aktif)
	} else {
		// Tür değiştirilmez: eski kayıtların anlamı bozulur.
		tag, e := h.pool.Exec(ctx, `
			UPDATE isg_gereklilikler SET ad=$2, kkd_id=$3, gorevler=$4, gecerlilik_ay=$5, aktif=$6
			WHERE id=$1 AND tur=$7`, *id, g.Ad, g.KKDID, gorevler, g.GecerlilikAy, g.Aktif, g.Tur)
		err = e
		if e == nil && tag.RowsAffected() == 0 {
			httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Gereklilik bulunamadı.", nil)
			return
		}
	}
	if isUniqueViolation(err) {
		httpx.ValidationFailed(w, r, map[string]string{"ad": "bu adda bir gereklilik zaten var"})
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}
