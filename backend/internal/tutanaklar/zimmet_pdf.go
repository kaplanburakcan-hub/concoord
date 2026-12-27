package tutanaklar

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/google/uuid"

	"github.com/ipks/ipks/backend/internal/httpx"
	"github.com/ipks/ipks/backend/internal/reportpdf"
)

// ZimmetPDF — imzaya hazır zimmet teslim formu.
func (h *Handler) ZimmetPDF(w http.ResponseWriter, r *http.Request) {
	pid, ok := parseID(w, r, "projectID")
	if !ok {
		return
	}
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	in := reportpdf.ZimmetFormData{}
	err := h.pool.QueryRow(r.Context(), `
		SELECT pr.name, pr.code, to_char(t.tarih,'DD.MM.YYYY'), t.baslik,
		       COALESCE(p.ad_soyad,''), COALESCE(p.gorev,''), COALESCE(NULLIF(p.firma,''),'Ana Yüklenici'),
		       u.full_name
		FROM saha_tutanaklari t
		JOIN projects pr ON pr.id = t.project_id
		JOIN users u ON u.id = t.created_by
		LEFT JOIN project_personnel p ON p.id = t.personel_id
		WHERE t.id=$1 AND t.project_id=$2 AND t.tip='zimmet' AND t.deleted_at IS NULL AND t.durum<>'reddedildi'`,
		id, pid).Scan(&in.ProjeAd, &in.ProjeKod, &in.Tarih, &in.Baslik, &in.Personel, &in.Gorev, &in.Firma, &in.TeslimEden)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, r, http.StatusNotFound, httpx.CodeNotFound, "Zimmet tutanağı bulunamadı.", nil)
		return
	}
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	kalemler, err := kalemleriYukle(r.Context(), h.pool, []uuid.UUID{id})
	if err != nil {
		httpx.Internal(w, r)
		return
	}
	for _, k := range kalemler[id] {
		in.Kalemler = append(in.Kalemler, reportpdf.ZimmetFormKalem{Ad: k.Ad, Miktar: k.Miktar, Birim: k.Birim, BirimDeger: k.BirimDeger})
	}
	in.Toplam = kalemToplami(kalemler[id])
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="zimmet-formu.pdf"`)
	_, _ = w.Write(reportpdf.BuildZimmetForm(in))
}
