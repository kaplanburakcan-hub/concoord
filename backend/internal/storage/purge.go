package storage

// GEÇİCİ: R2'de bulunmayan (eski MinIO'da kalan) dosyaların veritabanı kayıtlarını
// temizler. Varsayılan KURU ÇALIŞTIRMA: işlem sonunda geri alınır, yalnızca sayılar
// döner. Gerçek silme için ?confirm=true gerekir. Tek işlemde (transaction) yapılır;
// herhangi bir hata olursa hiçbir şey silinmez.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PurgeHandler — POST ?confirm=true (yoksa kuru çalıştırma)
func PurgeHandler(pool *pgxpool.Pool, dst *Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		confirm := r.URL.Query().Get("confirm") == "true"

		// 1) R2'de olmayan dosyaları bul.
		rows, err := pool.Query(ctx, `SELECT id::text, storage_key FROM files`)
		if err != nil {
			writePurgeErr(w, http.StatusInternalServerError, err)
			return
		}
		var ids []string
		var keys []string
		for rows.Next() {
			var id, key string
			if err := rows.Scan(&id, &key); err != nil {
				rows.Close()
				writePurgeErr(w, http.StatusInternalServerError, err)
				return
			}
			ids = append(ids, id)
			keys = append(keys, key)
		}
		rows.Close()

		var target []string
		for i, key := range keys {
			_, exists, err := dst.HeadObject(ctx, key)
			if err != nil {
				writePurgeErr(w, http.StatusBadGateway, fmt.Errorf("R2 kontrolü başarısız (%s): %w", key, err))
				return
			}
			if !exists {
				target = append(target, ids[i])
			}
		}

		rep, err := purgeTx(ctx, pool, target, confirm)
		if err != nil {
			writePurgeErr(w, http.StatusConflict, err)
			return
		}
		rep["mod"] = map[bool]string{true: "GERÇEK SİLME", false: "KURU ÇALIŞTIRMA (değişiklik yok)"}[confirm]
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	}
}

func purgeTx(ctx context.Context, pool *pgxpool.Pool, fileIDs []string, confirm bool) (map[string]any, error) {
	rep := map[string]any{"hedef_dosya": len(fileIDs)}
	if len(fileIDs) == 0 {
		return rep, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) // confirm değilse ya da hata varsa geri al

	// Hedef dosyalara bağlı belgeler.
	docIDs, err := idList(ctx, tx, `SELECT DISTINCT document_id::text FROM document_versions WHERE file_id = ANY($1::uuid[])`, fileIDs)
	if err != nil {
		return nil, err
	}
	rep["silinecek_belge"] = len(docIDs)

	// Bu belgelerin hedef dışı (R2'de olan) sürümü varsa güvenlik için dur.
	var keepVersions int
	if len(docIDs) > 0 {
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM document_versions WHERE document_id = ANY($1::uuid[]) AND NOT (file_id = ANY($2::uuid[]))`,
			docIDs, fileIDs).Scan(&keepVersions); err != nil {
			return nil, err
		}
	}
	if keepVersions > 0 {
		return nil, fmt.Errorf("güvenlik durdurması: silinecek belgelerin hedef dışı %d sürümü var", keepVersions)
	}

	var n int64
	tag, err := tx.Exec(ctx, `DELETE FROM document_versions WHERE file_id = ANY($1::uuid[])`, fileIDs)
	if err != nil {
		return nil, err
	}
	n = tag.RowsAffected()
	rep["silinen_belge_surumu"] = n

	tag, err = tx.Exec(ctx, `DELETE FROM documents WHERE id = ANY($1::uuid[])`, docIDs)
	if err != nil {
		return nil, err
	}
	rep["silinen_belge"] = tag.RowsAffected()

	// Rapor kayıtları kalır, yalnızca PDF bağlantısı boşaltılır.
	for _, s := range []struct{ tbl, col string }{
		{"weekly_reports", "generated_pdf_file_id"},
		{"monthly_reports", "generated_pdf_file_id"},
		{"ohs_penalties", "pdf_file_id"},
	} {
		tag, err = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %s = ANY($1::uuid[])`, s.tbl, s.col, s.col), fileIDs)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.tbl, err)
		}
		rep["bağlantısı_boşaltılan_"+s.tbl] = tag.RowsAffected()
	}

	tag, err = tx.Exec(ctx, `DELETE FROM files WHERE id = ANY($1::uuid[])`, fileIDs)
	if err != nil {
		return nil, err
	}
	rep["silinen_dosya_kaydi"] = tag.RowsAffected()

	if !confirm {
		return rep, nil // Rollback defer ile yapılır.
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rep, nil
}

func idList(ctx context.Context, tx pgx.Tx, sql string, arg any) ([]string, error) {
	rows, err := tx.Query(ctx, sql, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func writePurgeErr(w http.ResponseWriter, status int, err error) {
	if err == nil {
		err = errors.New("bilinmeyen hata")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
