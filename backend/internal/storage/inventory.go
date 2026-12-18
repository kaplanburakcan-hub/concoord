package storage

// GEÇİCİ: dosya envanteri (salt okuma). Hangi dosyaların veritabanında kayıtlı
// olduğunu ve R2'de bulunup bulunmadığını özetler. Hiçbir şey değiştirmez.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// InventoryHandler — GET ?limit=200&check_r2=true
func InventoryHandler(pool *pgxpool.Pool, dst *Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 || limit > 2000 {
			limit = 200
		}
		checkR2 := q.Get("check_r2") != "false"

		out := map[string]any{}

		var total, totalBytes int64
		if err := pool.QueryRow(ctx,
			`SELECT count(*), COALESCE(sum(size_bytes),0)::bigint FROM files`).Scan(&total, &totalBytes); err != nil {
			writeInvErr(w, err)
			return
		}
		out["toplam_dosya"] = total
		out["toplam_mb"] = float64(totalBytes) / 1e6

		// Proje bazında (storage_key: project/{id}/...).
		type group struct {
			Ad   string  `json:"ad"`
			Adet int64   `json:"adet"`
			MB   float64 `json:"mb"`
		}
		rows, err := pool.Query(ctx, `SELECT split_part(storage_key,'/',2) AS grup, count(*), COALESCE(sum(size_bytes),0)::bigint
			FROM files WHERE storage_key LIKE 'project/%' GROUP BY 1 ORDER BY 2 DESC`)
		if err != nil {
			writeInvErr(w, err)
			return
		}
		var projects []group
		for rows.Next() {
			var g group
			var b int64
			if err := rows.Scan(&g.Ad, &g.Adet, &b); err != nil {
				rows.Close()
				writeInvErr(w, err)
				return
			}
			g.MB = float64(b) / 1e6
			projects = append(projects, g)
		}
		rows.Close()
		out["projeler"] = projects

		// Dosya türüne göre.
		rows, err = pool.Query(ctx, `SELECT mime, count(*), COALESCE(sum(size_bytes),0)::bigint
			FROM files GROUP BY mime ORDER BY 2 DESC LIMIT 25`)
		if err != nil {
			writeInvErr(w, err)
			return
		}
		var mimes []group
		for rows.Next() {
			var g group
			var b int64
			if err := rows.Scan(&g.Ad, &g.Adet, &b); err != nil {
				rows.Close()
				writeInvErr(w, err)
				return
			}
			g.MB = float64(b) / 1e6
			mimes = append(mimes, g)
		}
		rows.Close()
		out["turler"] = mimes

		// En yeni kayıtlardan örnek; R2'de olup olmadığı isteğe bağlı kontrol edilir.
		rows, err = pool.Query(ctx, `SELECT storage_key, original_name, mime, size_bytes, created_at
			FROM files ORDER BY created_at DESC LIMIT $1`, limit)
		if err != nil {
			writeInvErr(w, err)
			return
		}
		type item struct {
			Key   string    `json:"anahtar"`
			Ad    string    `json:"ad"`
			Mime  string    `json:"tur"`
			Bayt  int64     `json:"bayt"`
			Tarih time.Time `json:"tarih"`
			R2Var *bool     `json:"r2_var,omitempty"`
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.Key, &it.Ad, &it.Mime, &it.Bayt, &it.Tarih); err != nil {
				rows.Close()
				writeInvErr(w, err)
				return
			}
			items = append(items, it)
		}
		rows.Close()

		var missing int
		if checkR2 {
			for i := range items {
				_, exists, err := dst.HeadObject(ctx, items[i].Key)
				if err != nil {
					// Ağ hatasında bilinmiyor olarak işaretle.
					continue
				}
				v := exists
				items[i].R2Var = &v
				if !exists {
					missing++
				}
			}
			out["ornek_r2_eksik"] = missing
		}
		out["ornek"] = items
		out["ornek_adet"] = len(items)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}

func writeInvErr(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
