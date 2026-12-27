package personnel

// Excel'den toplu personel yükleme. Satırlar T.C. kimlik no ile eşleşir;
// kimliği olmayan eski kayıt ad + firma ile eşleşip tamamlanır. Boş hücre
// mevcut bilgiyi silmez. dry_run ile yalnız önizleme yapılır.

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ipks/ipks/backend/internal/httpx"
)

const maxImportRows = 5000

type ImportRow struct {
	Satir     int    `json:"satir"` // Excel satır numarası (hata bildirimi için)
	AdSoyad   string `json:"ad_soyad"`
	TC        string `json:"tc_kimlik_no"`
	Firma     string `json:"firma"`
	Gorev     string `json:"gorev"`
	SGKGiris  string `json:"sgk_giris_tarihi"`
	SGKCikis  string `json:"sgk_cikis_tarihi"`
	Telefon   string `json:"telefon"`
}

type ImportResult struct {
	Satir   int    `json:"satir"`
	AdSoyad string `json:"ad_soyad"`
	Durum   string `json:"durum"` // yeni | guncellenecek | hata
	Hata    string `json:"hata,omitempty"`
}

type mevcutKisi struct {
	id, tc, adFirma, cikis string
}

func (h *Handler) ImportPersonel(w http.ResponseWriter, r *http.Request) {
	pid, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation, "Geçersiz proje ID.", nil)
		return
	}
	var req struct {
		Rows   []ImportRow `json:"rows"`
		DryRun bool        `json:"dry_run"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if len(req.Rows) == 0 || len(req.Rows) > maxImportRows {
		httpx.Error(w, r, http.StatusBadRequest, httpx.CodeValidation,
			"Dosyada 1 ile "+strconv.Itoa(maxImportRows)+" arasında personel satırı olmalı.", nil)
		return
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer tx.Rollback(ctx)
	// Aynı projeye eşzamanlı iki yükleme çift kayıt açmasın.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('personel:'||$1::text, 0))`, pid.String()); err != nil {
		httpx.Internal(w, r)
		return
	}

	firmalar := map[string][2]string{} // anahtar → {taşeron id, adı}
	rows, err := tx.Query(ctx, `SELECT id::text, company_name FROM subcontractors WHERE project_id=$1 AND deleted_at IS NULL`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	var id, ad string
	if _, err := pgx.ForEachRow(rows, []any{&id, &ad}, func() error {
		firmalar[foldTR(ad)] = [2]string{id, ad}
		return nil
	}); err != nil {
		httpx.Internal(w, r)
		return
	}

	tcIle, adIle := map[string]mevcutKisi{}, map[string]mevcutKisi{}
	rows, err = tx.Query(ctx, `SELECT id::text, COALESCE(tc_kimlik_no,''), ad_soyad, COALESCE(subcontractor_id::text,''),
		COALESCE(to_char(sgk_cikis_tarihi,'YYYY-MM-DD'),'') FROM project_personnel WHERE project_id=$1`, pid)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	var tc, sub, cikis string
	if _, err := pgx.ForEachRow(rows, []any{&id, &tc, &ad, &sub, &cikis}, func() error {
		k := mevcutKisi{id: id, tc: tc, adFirma: foldTR(ad) + "|" + sub, cikis: cikis}
		if tc != "" {
			tcIle[tc] = k
		} else {
			adIle[k.adFirma] = k
		}
		return nil
	}); err != nil {
		httpx.Internal(w, r)
		return
	}

	out := make([]ImportResult, 0, len(req.Rows))
	gorulen := map[string]int{}
	yeni, guncel, hatali := 0, 0, 0
	bugun := time.Now()
	for _, row := range req.Rows {
		res := ImportResult{Satir: row.Satir, AdSoyad: strings.TrimSpace(row.AdSoyad)}
		row.TC = strings.TrimSpace(row.TC)
		var hatalar []string
		if res.AdSoyad == "" {
			hatalar = append(hatalar, "ad soyad boş")
		}
		if !validTC(row.TC) {
			hatalar = append(hatalar, "T.C. kimlik no geçersiz")
		} else if once, ok := gorulen[row.TC]; ok {
			hatalar = append(hatalar, "T.C. kimlik no "+strconv.Itoa(once)+". satırda da var")
		}
		giris, ok1 := parseTarih(row.SGKGiris)
		cik, ok2 := parseTarih(row.SGKCikis)
		if !ok1 || !ok2 {
			hatalar = append(hatalar, "tarih okunamadı (GG.AA.YYYY)")
		} else if giris != "" && cik != "" && cik < giris {
			hatalar = append(hatalar, "çıkış tarihi girişten önce")
		}
		// Boş firma: mevcut kayıtta dokunulmaz, yeni kayıtta ana yüklenici.
		firmaVar := strings.TrimSpace(row.Firma) != ""
		var subID *string
		firmaAdi := ""
		if firmaVar && foldTR(row.Firma) != "ana yuklenici" {
			f, ok := firmalar[foldTR(row.Firma)]
			if !ok {
				hatalar = append(hatalar, "bu projede '"+strings.TrimSpace(row.Firma)+"' adlı taşeron yok")
			} else {
				subID, firmaAdi = &f[0], f[1]
			}
		}
		if len(hatalar) > 0 {
			res.Durum, res.Hata = "hata", strings.Join(hatalar, "; ")
			hatali++
			out = append(out, res)
			continue
		}
		gorulen[row.TC] = row.Satir

		key := foldTR(res.AdSoyad) + "|" + strOr(subID)
		k, var_ := tcIle[row.TC]
		if !var_ {
			if k, var_ = adIle[key]; var_ {
				delete(adIle, key) // bir eski kayıt yalnız bir satırla eşleşir
			}
		}
		if var_ {
			res.Durum = "guncellenecek"
			guncel++
		} else {
			res.Durum = "yeni"
			yeni++
		}
		out = append(out, res)
		if req.DryRun {
			continue
		}
		gorev := strings.TrimSpace(row.Gorev)
		tel := strings.TrimSpace(row.Telefon)
		if var_ {
			// Yeniden işe giriş: yeni giriş eski çıkıştan sonraysa çıkış silinir.
			yeniCikis := cik
			if yeniCikis == "" && !(giris != "" && k.cikis != "" && giris > k.cikis) {
				yeniCikis = k.cikis
			}
			_, err = tx.Exec(ctx, `
				UPDATE project_personnel SET ad_soyad=$2, tc_kimlik_no=$3,
					gorev=COALESCE(NULLIF($4,''), gorev),
					subcontractor_id=CASE WHEN $5 THEN $6::uuid ELSE subcontractor_id END,
					firma=CASE WHEN $5 THEN NULLIF($7,'') ELSE firma END,
					sgk_giris_tarihi=COALESCE(NULLIF($8,'')::date, sgk_giris_tarihi),
					sgk_cikis_tarihi=NULLIF($9,'')::date,
					telefon=COALESCE(NULLIF($10,''), telefon),
					is_aktif=$11, updated_at=NOW()
				WHERE id=$1`,
				k.id, res.AdSoyad, row.TC, gorev, firmaVar, subID, firmaAdi, giris, yeniCikis, tel,
				!ayrilmis(yeniCikis, bugun))
		} else {
			if gorev == "" {
				gorev = "İşçi"
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO project_personnel (project_id, ad_soyad, tc_kimlik_no, gorev, firma, subcontractor_id,
					sgk_giris_tarihi, sgk_cikis_tarihi, telefon, is_aktif)
				VALUES ($1,$2,$3,$4,NULLIF($5,''),$6::uuid,NULLIF($7,'')::date,NULLIF($8,'')::date,NULLIF($9,''),$10)`,
				pid, res.AdSoyad, row.TC, gorev, firmaAdi, subID, giris, cik, tel, !ayrilmis(cik, bugun))
		}
		if err != nil {
			httpx.Internal(w, r)
			return
		}
	}
	if !req.DryRun {
		if err := tx.Commit(ctx); err != nil {
			httpx.Internal(w, r)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"results": out, "yeni": yeni, "guncellenecek": guncel, "hatali": hatali, "kaydedildi": !req.DryRun,
	})
}

func strOr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
