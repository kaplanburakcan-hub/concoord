// Personel maaşlarının endirekt "gerçekleşen"e tahakkuku. Kayıt üretilmez;
// her okumada hesaplanır, böylece maaş ya da tarih düzeltmesi anında yansır.
// Kapsam: yüklenicinin kendi personeli (taşeron personeli hariç).
package endirekt

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/audit"
	"github.com/ipks/ipks/backend/internal/auth"
	"github.com/ipks/ipks/backend/internal/httpx"
)

type ucret struct {
	Gecerli time.Time
	Brut    float64
}

// tahakkuk — [bas, son] günleri için maaş toplamı. Tam ay tam maaştır; eksik ay
// gün oranıyla. ucretler tarihe göre artan sıralı; ilk kayıttan önceki günlerde
// ilk bilinen maaş geçerlidir.
func tahakkuk(ucretler []ucret, bas, son time.Time, katsayi float64) float64 {
	if len(ucretler) == 0 || son.Before(bas) {
		return 0
	}
	toplam, i := 0.0, 0
	for g := bas; !g.After(son); g = g.AddDate(0, 0, 1) {
		for i+1 < len(ucretler) && !ucretler[i+1].Gecerli.After(g) {
			i++
		}
		aydakiGun := time.Date(g.Year(), g.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		toplam += ucretler[i].Brut / float64(aydakiGun)
	}
	return math.Round(toplam*katsayi*100) / 100
}

type MaasSatiri struct {
	PersonelID   string  `json:"personel_id"`
	AdSoyad      string  `json:"ad_soyad"`
	Gorev        string  `json:"gorev"`
	Baslangic    string  `json:"baslangic"`
	Bitis        string  `json:"bitis"`
	KalemID      string  `json:"kalem_id"`
	Brut         float64 `json:"brut"`
	GecerliTarih string  `json:"gecerli_tarih"`
	Toplam       float64 `json:"toplam"`
	Uyari        string  `json:"uyari"`
}

// maaslar — projenin kendi personeli ve bugüne kadarki maaş tahakkuku.
func (h *Handler) maaslar(ctx context.Context, pid uuid.UUID, bugun time.Time) ([]MaasSatiri, float64, error) {
	var katsayi float64
	if err := h.pool.QueryRow(ctx, `SELECT isveren_katsayisi::float8 FROM projects WHERE id=$1`, pid).Scan(&katsayi); err != nil {
		return nil, 0, err
	}
	ucretler := map[string][]ucret{}
	rows, err := h.pool.Query(ctx, `
		SELECT u.personel_id::text, u.gecerli_tarih, u.brut::float8
		FROM personel_ucretleri u JOIN project_personnel p ON p.id=u.personel_id
		WHERE p.project_id=$1 ORDER BY u.personel_id, u.gecerli_tarih`, pid)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var id string
		var u ucret
		if err := rows.Scan(&id, &u.Gecerli, &u.Brut); err != nil {
			rows.Close()
			return nil, 0, err
		}
		ucretler[id] = append(ucretler[id], u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	rows, err = h.pool.Query(ctx, `
		SELECT id::text, ad_soyad, gorev, COALESCE(sgk_giris_tarihi, created_at::date), sgk_cikis_tarihi,
		       is_aktif, COALESCE(endirekt_kalem_id::text, 'direkt:'||direkt_disiplin, '')
		FROM project_personnel
		WHERE project_id=$1 AND subcontractor_id IS NULL ORDER BY sira, ad_soyad`, pid)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list := []MaasSatiri{}
	for rows.Next() {
		var m MaasSatiri
		var bas time.Time
		var cikis *time.Time
		var aktif bool
		if err := rows.Scan(&m.PersonelID, &m.AdSoyad, &m.Gorev, &bas, &cikis, &aktif, &m.KalemID); err != nil {
			return nil, 0, err
		}
		m.Baslangic = bas.Format(time.DateOnly)
		son := bugun
		if cikis != nil {
			m.Bitis = cikis.Format(time.DateOnly)
			if cikis.Before(son) {
				son = *cikis
			}
		}
		u := ucretler[m.PersonelID]
		if len(u) > 0 {
			// Ekranda en son girilen maaş gösterilir.
			m.Brut, m.GecerliTarih = u[len(u)-1].Brut, u[len(u)-1].Gecerli.Format(time.DateOnly)
		}
		if !aktif && cikis == nil {
			// Ne zaman ayrıldığı bilinmeyen personelin maaşı işletilmez.
			m.Uyari = "Pasif, ama SGK çıkış tarihi yok; maaş işlemiyor."
		} else {
			m.Toplam = tahakkuk(u, bas, son, katsayi)
		}
		list = append(list, m)
	}
	return list, katsayi, rows.Err()
}

func bugunUTC() time.Time {
	y, a, g := time.Now().Date()
	return time.Date(y, a, g, 0, 0, 0, 0, time.UTC)
}

// Maaslar — personel bazında maaş listesi (kişisel veri: düzenleme yetkisi ister).
func (h *Handler) Maaslar(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	list, katsayi, err := h.maaslar(r.Context(), pid, bugunUTC())
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"katsayi": katsayi, "personel": list})
}

type maasReq struct {
	KalemID      string   `json:"kalem_id"`
	Brut         *float64 `json:"brut"`
	GecerliTarih string   `json:"gecerli_tarih"`
}

// SaveMaas — personelin endirekt kalemini ve (verildiyse) brüt maaşını kaydeder.
func (h *Handler) SaveMaas(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "personelID")
	if !ok {
		return
	}
	var m maasReq
	if !httpx.DecodeJSON(w, r, &m) {
		return
	}
	f := map[string]string{}
	kalem, disiplin, gecerli := GiderYeri(m.KalemID)
	if !gecerli {
		f["kalem_id"] = "geçersiz kalem"
	}
	if m.Brut != nil {
		if !(*m.Brut >= 0) || *m.Brut > 1e10 {
			f["brut"] = "geçersiz tutar"
		}
		if _, err := time.Parse(time.DateOnly, m.GecerliTarih); err != nil {
			f["gecerli_tarih"] = "geçerlilik tarihi girin"
		}
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	uid, _ := auth.UserIDFrom(r.Context())
	err := h.yaz(r.Context(), "personel_ucretleri", id.String(), audit.ActionUpdate,
		map[string]interface{}{"kalem_id": m.KalemID, "brut": m.Brut, "gecerli_tarih": m.GecerliTarih},
		func(tx pgx.Tx) error {
			// Kalem aynı projenin olmalı; personel taşerona bağlı olmamalı.
			tag, err := tx.Exec(r.Context(), `
				UPDATE project_personnel SET endirekt_kalem_id=$3, direkt_disiplin=$4
				WHERE id=$1 AND project_id=$2 AND subcontractor_id IS NULL
				  AND ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM endirekt_kalemleri WHERE id=$3 AND project_id=$2))`,
				id, pid, kalem, disiplin)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
			if m.Brut == nil {
				return nil
			}
			_, err = tx.Exec(r.Context(), `
				INSERT INTO personel_ucretleri (personel_id, gecerli_tarih, brut, created_by)
				VALUES ($1,$2::date,$3,$4)
				ON CONFLICT (personel_id, gecerli_tarih) DO UPDATE SET brut=EXCLUDED.brut`,
				id, m.GecerliTarih, *m.Brut, uid)
			return err
		})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		yok(w, r, "Personel ya da kalem")
	case err != nil:
		httpx.Internal(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// SaveKatsayi — brüt maaştan işveren maliyetine geçiş katsayısı.
func (h *Handler) SaveKatsayi(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	var body struct {
		Katsayi float64 `json:"katsayi"`
	}
	if !httpx.DecodeJSON(w, r, &body) {
		return
	}
	if !(body.Katsayi >= 1 && body.Katsayi <= 3) {
		httpx.ValidationFailed(w, r, map[string]string{"katsayi": "1 ile 3 arasında olmalı"})
		return
	}
	err := h.yaz(r.Context(), "projects", pid.String(), audit.ActionUpdate,
		map[string]interface{}{"isveren_katsayisi": body.Katsayi}, func(tx pgx.Tx) error {
			_, err := tx.Exec(r.Context(), `UPDATE projects SET isveren_katsayisi=$2 WHERE id=$1`, pid, body.Katsayi)
			return err
		})
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
