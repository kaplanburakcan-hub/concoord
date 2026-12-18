package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// HTTPS uç noktasında (R2) PutObject gövde özeti yerine UNSIGNED-PAYLOAD gönderir;
// HTTP'de (yerel MinIO) hesaplanan özet kullanılır.
func TestPutObjectPayloadHeader(t *testing.T) {
	cases := []struct {
		name   string
		useSSL bool
		want   string
	}{
		{"https_unsigned", true, "UNSIGNED-PAYLOAD"},
		{"http_hash", false, "deadbeef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				got = r.Header.Get("X-Amz-Content-Sha256")
				w.WriteHeader(200)
			})
			var srv *httptest.Server
			if tc.useSSL {
				srv = httptest.NewTLSServer(h)
			} else {
				srv = httptest.NewServer(h)
			}
			defer srv.Close()
			host := strings.TrimPrefix(strings.TrimPrefix(srv.URL, "https://"), "http://")
			c := New(Config{Endpoint: host, AccessKey: "a", SecretKey: "s", Bucket: "ipks", UseSSL: tc.useSSL})
			c.http = srv.Client()
			if err := c.PutObject(context.Background(), "k", "image/png", bytes.NewReader([]byte("abc")), 3, "deadbeef"); err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("header %q, want %q", got, tc.want)
			}
		})
	}
}
