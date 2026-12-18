package storage

// GEÇİCİ: eski MinIO nesnelerini yeni S3 uyumlu depoya (R2) kopyalamak için.
// Taşıma tamamlanınca bu dosya ve bağlı uç kaldırılmalıdır.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// maxMigrateObject — tek nesne için bellek sınırı (taşıma belleğe alır).
const maxMigrateObject = 200 << 20

// ObjInfo — listelenen nesne.
type ObjInfo struct {
	Key  string
	Size int64
}

type listResult struct {
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
	Contents              []struct {
		Key  string `xml:"Key"`
		Size int64  `xml:"Size"`
	} `xml:"Contents"`
}

// ListObjects — bucket içinde prefix ile nesneleri listeler (ListObjectsV2, sayfalı).
func (c *Client) ListObjects(ctx context.Context, prefix, token string, maxKeys int) ([]ObjInfo, string, bool, error) {
	q := url.Values{}
	q.Set("list-type", "2")
	q.Set("max-keys", strconv.Itoa(maxKeys))
	if prefix != "" {
		q.Set("prefix", prefix)
	}
	if token != "" {
		q.Set("continuation-token", token)
	}
	u := c.scheme() + "://" + c.cfg.Endpoint + "/" + c.cfg.Bucket + "?" + encodeQuery(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", false, err
	}
	c.signHeader(req, emptySHA256Hex, []string{"host", "x-amz-content-sha256", "x-amz-date"})
	res, err := c.http.Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return nil, "", false, fmt.Errorf("ListObjects: %s: %s", res.Status, strings.TrimSpace(string(b)))
	}
	var lr listResult
	if err := xml.NewDecoder(res.Body).Decode(&lr); err != nil {
		return nil, "", false, fmt.Errorf("ListObjects xml: %w", err)
	}
	out := make([]ObjInfo, 0, len(lr.Contents))
	for _, o := range lr.Contents {
		out = append(out, ObjInfo{Key: o.Key, Size: o.Size})
	}
	return out, lr.NextContinuationToken, lr.IsTruncated, nil
}

// HeadObject — nesne varsa boyutunu döner; yoksa exists=false.
func (c *Client) HeadObject(ctx context.Context, key string) (size int64, exists bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.objectURL(c.cfg.Endpoint, key), nil)
	if err != nil {
		return 0, false, err
	}
	c.signHeader(req, emptySHA256Hex, []string{"host", "x-amz-content-sha256", "x-amz-date"})
	res, err := c.http.Do(req)
	if err != nil {
		return 0, false, err
	}
	res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return 0, false, nil
	}
	if res.StatusCode/100 != 2 {
		return 0, false, fmt.Errorf("HeadObject %s: %s", key, res.Status)
	}
	return res.ContentLength, true, nil
}

// MigrateReport — taşıma özeti.
type MigrateReport struct {
	Listed    int      `json:"listed"`
	Copied    int      `json:"copied"`
	Existing  int      `json:"existing"`
	Failed    int      `json:"failed"`
	NextToken string   `json:"next_token,omitempty"`
	Truncated bool     `json:"truncated"`
	Errors    []string `json:"errors,omitempty"`
}

// MigrateObjects — src'deki prefix altındaki nesneleri dst'ye kopyalar.
// Hedefte aynı boyutta nesne varsa atlanır. dryRun ise yalnızca listeler.
func MigrateObjects(ctx context.Context, src, dst *Client, prefix, token string, limit int, dryRun bool) (MigrateReport, error) {
	var rep MigrateReport
	const page = 1000
	if limit <= 0 || limit > 5000 {
		limit = 100
	}
	objs, next, truncated, err := src.ListObjects(ctx, prefix, token, min(page, limit))
	if err != nil {
		return rep, err
	}
	rep.Listed = len(objs)
	rep.NextToken = next
	rep.Truncated = truncated
	if dryRun {
		return rep, nil
	}
	for _, o := range objs {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		dsize, exists, err := dst.HeadObject(ctx, o.Key)
		if err != nil {
			rep.Failed++
			rep.Errors = append(rep.Errors, o.Key+": "+err.Error())
			continue
		}
		if exists && dsize == o.Size {
			rep.Existing++
			continue
		}
		if err := copyOne(ctx, src, dst, o); err != nil {
			rep.Failed++
			rep.Errors = append(rep.Errors, o.Key+": "+err.Error())
			continue
		}
		rep.Copied++
	}
	return rep, nil
}

func copyOne(ctx context.Context, src, dst *Client, o ObjInfo) error {
	if o.Size > maxMigrateObject {
		return fmt.Errorf("nesne çok büyük (%d bayt)", o.Size)
	}
	obj, err := src.GetObject(ctx, o.Key)
	if err != nil {
		return err
	}
	defer obj.Body.Close()
	data, err := io.ReadAll(io.LimitReader(obj.Body, maxMigrateObject+1))
	if err != nil {
		return err
	}
	if int64(len(data)) != o.Size {
		return fmt.Errorf("okunan boyut %d, beklenen %d", len(data), o.Size)
	}
	sum := sha256.Sum256(data)
	if err := dst.PutObject(ctx, o.Key, obj.ContentType, bytes.NewReader(data), int64(len(data)), hex.EncodeToString(sum[:])); err != nil {
		return err
	}
	dsize, exists, err := dst.HeadObject(ctx, o.Key)
	if err != nil {
		return err
	}
	if !exists || dsize != o.Size {
		return fmt.Errorf("doğrulama başarısız (hedef boyut %d)", dsize)
	}
	return nil
}

// MigrateHandler — GEÇİCİ uç: ?prefix=&token=&limit=&dry_run=true|false
func MigrateHandler(src, dst *Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		dry := q.Get("dry_run") != "false"
		rep, err := MigrateObjects(r.Context(), src, dst, q.Get("prefix"), q.Get("token"), limit, dry)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "partial": rep})
			return
		}
		_ = json.NewEncoder(w).Encode(rep)
	}
}
