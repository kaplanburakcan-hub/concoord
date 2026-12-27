package tutanaklar

// KKD listesi — şirket genelinde ortak katalog.

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ipks/ipks/backend/internal/httpx"
)

type KKD struct {
	ID              string   `json:"id"`
	Ad              string   `json:"ad"`
	Kategori        string   `json:"kategori"`
	Birim           string   `json:"birim"`
	Standart        string   `json:"standart"`
	VarsayilanDeger *float64 `json:"varsayilan_deger"`
	Aktif           bool     `json:"aktif"`
}

func (h *Handler) ListKKD(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `SELECT id::text, ad, kategori, birim, standart,
		varsayilan_deger::float8, aktif FROM kkd_katalog ORDER BY kategori, ad`)
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	defer rows.Close()
	out := []KKD{}
	for rows.Next() {
		var k KKD
		if err := rows.Scan(&k.ID, &k.Ad, &k.Kategori, &k.Birim, &k.Standart, &k.VarsayilanDeger, &k.Aktif); err != nil {
			httpx.Internal(w, r)
			return
		}
		out = append(out, k)
	}
	if rows.Err() != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"kkd": out})
}

// SaveKKD — id yoksa ekler, varsa günceller.
func (h *Handler) SaveKKD(w http.ResponseWriter, r *http.Request) {
	var k KKD
	if !httpx.DecodeJSON(w, r, &k) {
		return
	}
	k.Ad, k.Kategori, k.Birim = strings.TrimSpace(k.Ad), strings.TrimSpace(k.Kategori), strings.TrimSpace(k.Birim)
	f := map[string]string{}
	if k.Ad == "" {
		f["ad"] = "ürün adı zorunlu"
	}
	if k.VarsayilanDeger != nil && !(*k.VarsayilanDeger > 0) {
		f["varsayilan_deger"] = "sıfırdan büyük olmalı"
	}
	if len(f) > 0 {
		httpx.ValidationFailed(w, r, f)
		return
	}
	if k.Kategori == "" {
		k.Kategori = "Diğer"
	}
	if k.Birim == "" {
		k.Birim = "adet"
	}
	var err error
	if k.ID == "" {
		_, err = h.pool.Exec(r.Context(), `INSERT INTO kkd_katalog (ad, kategori, birim, standart, varsayilan_deger)
			VALUES ($1,$2,$3,$4,$5)`, k.Ad, k.Kategori, k.Birim, k.Standart, k.VarsayilanDeger)
	} else {
		var ct pgconn.CommandTag
		ct, err = h.pool.Exec(r.Context(), `UPDATE kkd_katalog SET ad=$2, kategori=$3, birim=$4, standart=$5,
			varsayilan_deger=$6, aktif=$7 WHERE id::text=$1`, k.ID, k.Ad, k.Kategori, k.Birim, k.Standart, k.VarsayilanDeger, k.Aktif)
		if err == nil && ct.RowsAffected() == 0 {
			httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Kayıt bulunamadı.", nil)
			return
		}
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		httpx.ValidationFailed(w, r, map[string]string{"ad": "bu adla bir KKD zaten var"})
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}
