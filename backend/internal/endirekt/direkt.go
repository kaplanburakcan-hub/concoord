// Direkt giderler: keşif planı ile gerçekleşenin disiplin ve poz bazında
// karşılaştırılması. Veri girişi yoktur; tutarlar hakediş, sipariş faturası,
// personel maaşı ve makine kirasından gelir.
package endirekt

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ipks/ipks/backend/internal/httpx"
)

const direktOnEki = "direkt:"

// GiderYeri — seçim değerini çözer: "" (seçilmedi), endirekt kalem kimliği ya
// da "direkt:<disiplin>". İkisi birden dönmez.
func GiderYeri(s string) (kalem *uuid.UUID, disiplin *string, ok bool) {
	if s == "" {
		return nil, nil, true
	}
	if d, direkt := strings.CutPrefix(s, direktOnEki); direkt {
		d = strings.TrimSpace(d)
		if d == "" || len([]rune(d)) > 100 {
			return nil, nil, false
		}
		return nil, &d, true
	}
	k, err := uuid.Parse(s)
	if err != nil {
		return nil, nil, false
	}
	return &k, nil, true
}

var varsayilanDisiplinler = []string{"Mimari", "Betonarme", "Cephe", "Çatı", "Mekanik", "Elektrik", "Peyzaj", "Diğer"}

// Disiplinler — projenin keşif kategorileri; keşif yoksa standart liste.
func Disiplinler(ctx context.Context, pool *pgxpool.Pool, pid uuid.UUID) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT kategori FROM project_survey_items WHERE project_id=$1
		GROUP BY kategori ORDER BY kategori`, pid)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return varsayilanDisiplinler, nil
	}
	return list, nil
}

type DirektPoz struct {
	ID        string  `json:"id"`
	PozNo     string  `json:"poz_no"`
	Tanim     string  `json:"tanim"`
	Planlanan float64 `json:"planlanan"`
	Hakedis   float64 `json:"hakedis"`
}

type DirektBelge struct {
	Tur      string  `json:"tur"` // hakedis | fatura | personel | makine
	Aciklama string  `json:"aciklama"`
	Tutar    float64 `json:"tutar"`
	Yol      string  `json:"yol"` // uygulama içi bağlantı; boş olabilir
}

type Disiplin struct {
	Ad        string        `json:"ad"` // boş: dağıtılmamış
	Planlanan float64       `json:"planlanan"`
	Taseron   float64       `json:"taseron"`
	Satinalma float64       `json:"satinalma"`
	Personel  float64       `json:"personel"`
	Makine    float64       `json:"makine"`
	Pozlar    []*DirektPoz  `json:"pozlar"`
	Belgeler  []DirektBelge `json:"belgeler"`
}

// Direkt — disiplin bazında planlanan ve gerçekleşen direkt giderler.
func (h *Handler) Direkt(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	out, err := h.direkt(r.Context(), pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

type direktOzet struct {
	Disiplinler []*Disiplin `json:"disiplinler"`
	// Planlanana girmeyen dövizli keşif kalemi sayısı.
	DovizliKalem int `json:"dovizli_kalem"`
	// Ne endirekt kaleme ne disipline bağlanmış maaş ve kira.
	SecilmemisMaas float64 `json:"secilmemis_maas"`
	SecilmemisKira float64 `json:"secilmemis_kira"`
}

func (h *Handler) direkt(ctx context.Context, pid uuid.UUID) (*direktOzet, error) {
	out := &direktOzet{Disiplinler: []*Disiplin{}}
	disiplinler := map[string]*Disiplin{}
	al := func(ad string) *Disiplin {
		d := disiplinler[ad]
		if d == nil {
			d = &Disiplin{Ad: ad, Pozlar: []*DirektPoz{}, Belgeler: []DirektBelge{}}
			disiplinler[ad] = d
		}
		return d
	}

	// Keşif: plan ve pozlar.
	type kesifPoz struct {
		poz      *DirektPoz
		disiplin string
	}
	pozlar := map[string]kesifPoz{}    // keşif kalemi kimliği
	pozNo := map[string][]string{}     // poz no → keşif kalemleri
	isPozu := map[string]string{}      // work_item → keşif kalemi
	rows, err := h.pool.Query(ctx, `
		SELECT id::text, kategori, COALESCE(poz_no,''), tanim, round(miktar*birim_fiyat,2)::float8,
		       para_birimi IN ('TRY','TL'), COALESCE(work_item_id::text,'')
		FROM project_survey_items WHERE project_id=$1 ORDER BY kategori, sira, tanim`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p DirektPoz
		var kat, wid string
		var tl bool
		if err := rows.Scan(&p.ID, &kat, &p.PozNo, &p.Tanim, &p.Planlanan, &tl, &wid); err != nil {
			rows.Close()
			return nil, err
		}
		if !tl {
			p.Planlanan = 0
			out.DovizliKalem++
		}
		d := al(kat)
		d.Planlanan += p.Planlanan
		d.Pozlar = append(d.Pozlar, &p)
		pozlar[p.ID] = kesifPoz{&p, kat}
		if p.PozNo != "" {
			pozNo[p.PozNo] = append(pozNo[p.PozNo], p.ID)
		}
		if wid != "" {
			isPozu[wid] = p.ID
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Malzeme/işçilik ayrı atamaları.
	rows, err = h.pool.Query(ctx, `
		SELECT a.work_item_id::text, a.survey_item_id::text FROM survey_assignments a
		JOIN project_survey_items s ON s.id=a.survey_item_id
		WHERE s.project_id=$1 AND a.work_item_id IS NOT NULL`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var wid, sid string
		if err := rows.Scan(&wid, &sid); err != nil {
			rows.Close()
			return nil, err
		}
		isPozu[wid] = sid
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Kesinleşen taşeron hakedişleri (endirekt atamalı pozlar hariç).
	rows, err = h.pool.Query(ctx, `
		SELECT p.id::text, s.company_name, p.period_no, w.id::text, w.poz_no, i.this_amount::float8
		FROM progress_payment_items i
		JOIN progress_payments p ON p.id=i.progress_payment_id
		JOIN work_items w ON w.id=i.work_item_id
		JOIN subcontractors s ON s.id=p.subcontractor_id
		WHERE p.project_id=$1 AND p.status='Finalized' AND p.deleted_at IS NULL AND i.this_amount<>0
		  AND NOT EXISTS (SELECT 1 FROM endirekt_taseron t WHERE t.work_item_id=i.work_item_id)
		ORDER BY p.finalized_at DESC, s.company_name`, pid)
	if err != nil {
		return nil, err
	}
	type hakedisAnahtari struct{ disiplin, id string }
	hakedisSirasi := []hakedisAnahtari{}
	hakedisler := map[hakedisAnahtari]*DirektBelge{}
	for rows.Next() {
		var ppID, firma, wid, no string
		var donem int
		var tutar float64
		if err := rows.Scan(&ppID, &firma, &donem, &wid, &no, &tutar); err != nil {
			rows.Close()
			return nil, err
		}
		// Keşifle bağ yoksa poz numarası tek kaleme karşılık geliyorsa o sayılır.
		sid := isPozu[wid]
		if sid == "" && len(pozNo[no]) == 1 {
			sid = pozNo[no][0]
		}
		kat := ""
		if k, var_ := pozlar[sid]; var_ {
			kat = k.disiplin
			k.poz.Hakedis += tutar
		}
		al(kat).Taseron += tutar
		a := hakedisAnahtari{kat, ppID}
		if hakedisler[a] == nil {
			hakedisler[a] = &DirektBelge{Tur: "hakedis", Aciklama: fmt.Sprintf("%s · %d. hakediş", firma, donem), Yol: "/hakedis/" + ppID}
			hakedisSirasi = append(hakedisSirasi, a)
		}
		hakedisler[a].Tutar += tutar
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, a := range hakedisSirasi {
		d := al(a.disiplin)
		d.Belgeler = append(d.Belgeler, *hakedisler[a])
	}

	// Endirekt kaleme bağlanmamış sipariş faturaları.
	rows, err = h.pool.Query(ctx, `
		SELECT COALESCE(o.direkt_disiplin,''), o.id::text, o.po_no, o.supplier_name, f.fatura_no, f.tutar::float8
		FROM po_faturalari f JOIN purchase_orders o ON o.id=f.po_id
		WHERE o.project_id=$1 AND o.deleted_at IS NULL AND o.endirekt_kalem_id IS NULL
		ORDER BY f.tarih DESC`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var kat, poID, poNo, firma, fatura string
		var tutar float64
		if err := rows.Scan(&kat, &poID, &poNo, &firma, &fatura, &tutar); err != nil {
			rows.Close()
			return nil, err
		}
		d := al(kat)
		d.Satinalma += tutar
		d.Belgeler = append(d.Belgeler, DirektBelge{Tur: "fatura", Aciklama: firma + " · fatura " + fatura + " · " + poNo,
			Tutar: tutar, Yol: "/satinalma/siparisler/" + poID})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	maaslar, _, err := h.maaslar(ctx, pid, bugunUTC())
	if err != nil {
		return nil, err
	}
	kisi := map[string]int{}
	for _, m := range maaslar {
		if m.KalemID == "" {
			out.SecilmemisMaas += m.Toplam
		} else if kat, direkt := strings.CutPrefix(m.KalemID, direktOnEki); direkt {
			al(kat).Personel += m.Toplam
			kisi[kat]++
		}
	}
	for kat, n := range kisi {
		d := al(kat)
		d.Belgeler = append(d.Belgeler, DirektBelge{Tur: "personel", Aciklama: fmt.Sprintf("Direkt personel maaşı (%d kişi)", n), Tutar: d.Personel})
	}
	makineler, err := h.kiralar(ctx, pid, bugunUTC())
	if err != nil {
		return nil, err
	}
	for _, m := range makineler {
		if m.KalemID == "" {
			out.SecilmemisKira += m.Toplam
		} else if kat, direkt := strings.CutPrefix(m.KalemID, direktOnEki); direkt {
			d := al(kat)
			d.Makine += m.Toplam
			d.Belgeler = append(d.Belgeler, DirektBelge{Tur: "makine", Aciklama: m.Ad + " · kira", Tutar: m.Toplam})
		}
	}

	yuvarla := func(v float64) float64 { return math.Round(v*100) / 100 }
	for _, d := range disiplinler {
		d.Planlanan, d.Taseron, d.Satinalma = yuvarla(d.Planlanan), yuvarla(d.Taseron), yuvarla(d.Satinalma)
		d.Personel, d.Makine = yuvarla(d.Personel), yuvarla(d.Makine)
		out.Disiplinler = append(out.Disiplinler, d)
	}
	// Ada göre; dağıtılmamış en sonda.
	slices.SortFunc(out.Disiplinler, func(a, b *Disiplin) int {
		if (a.Ad == "") != (b.Ad == "") {
			if a.Ad == "" {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.Ad, b.Ad)
	})
	out.SecilmemisMaas, out.SecilmemisKira = yuvarla(out.SecilmemisMaas), yuvarla(out.SecilmemisKira)
	return out, nil
}
