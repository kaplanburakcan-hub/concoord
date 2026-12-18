package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeS3 — yalnızca testte kullanılan minimal S3 benzeri sunucu (path-style).
type fakeS3 struct {
	mu   sync.Mutex
	data map[string][]byte // "bucket/key" → içerik
	ct   map[string]string
	puts int
}

func newFakeS3() *fakeS3 { return &fakeS3{data: map[string][]byte{}, ct: map[string]string{}} }

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/")
	switch {
	case r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2":
		bucket := p
		prefix := r.URL.Query().Get("prefix")
		var b strings.Builder
		b.WriteString(`<?xml version="1.0"?><ListBucketResult><IsTruncated>false</IsTruncated>`)
		for k, v := range f.data {
			if !strings.HasPrefix(k, bucket+"/") {
				continue
			}
			key := strings.TrimPrefix(k, bucket+"/")
			if strings.HasPrefix(key, prefix) {
				fmt.Fprintf(&b, "<Contents><Key>%s</Key><Size>%d</Size></Contents>", key, len(v))
			}
		}
		b.WriteString(`</ListBucketResult>`)
		w.Write([]byte(b.String()))
	case r.Method == http.MethodHead:
		v, ok := f.data[p]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(v)))
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodGet:
		v, ok := f.data[p]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", f.ct[p])
		w.Header().Set("Content-Length", fmt.Sprint(len(v)))
		w.Write(v)
	case r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		sum := sha256.Sum256(body)
		want := r.Header.Get("X-Amz-Content-Sha256")
		if want != hex.EncodeToString(sum[:]) && want != "UNSIGNED-PAYLOAD" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.data[p] = body
		f.ct[p] = r.Header.Get("Content-Type")
		f.puts++
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestMigrateObjectsCopiesAndSkipsExisting(t *testing.T) {
	srcSrv := httptest.NewServer(nil)
	srcFake := newFakeS3()
	srcSrv.Config.Handler = srcFake
	defer srcSrv.Close()
	dstSrv := httptest.NewServer(nil)
	dstFake := newFakeS3()
	dstSrv.Config.Handler = dstFake
	defer dstSrv.Close()

	srcFake.data["ipks/project/p1/a.pdf"] = []byte("PDF-A")
	srcFake.ct["ipks/project/p1/a.pdf"] = "application/pdf"
	srcFake.data["ipks/project/p1/b.png"] = []byte("PNG-B")
	srcFake.ct["ipks/project/p1/b.png"] = "image/png"
	srcFake.data["ipks/project/p2/c.txt"] = []byte("OTHER")

	src := New(Config{Endpoint: strings.TrimPrefix(srcSrv.URL, "http://"), AccessKey: "a", SecretKey: "s", Bucket: "ipks"})
	dst := New(Config{Endpoint: strings.TrimPrefix(dstSrv.URL, "http://"), AccessKey: "a", SecretKey: "s", Bucket: "ipks"})
	ctx := context.Background()

	// Kuru çalıştırma: listeler, kopyalamaz.
	rep, err := MigrateObjects(ctx, src, dst, "project/p1/", "", 100, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Listed != 2 || rep.Copied != 0 || dstFake.puts != 0 {
		t.Fatalf("dry run: %+v puts=%d", rep, dstFake.puts)
	}

	// Gerçek kopyalama: yalnızca prefix'teki iki nesne.
	rep, err = MigrateObjects(ctx, src, dst, "project/p1/", "", 100, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Copied != 2 || rep.Failed != 0 {
		t.Fatalf("copy: %+v", rep)
	}
	if string(dstFake.data["ipks/project/p1/a.pdf"]) != "PDF-A" || dstFake.ct["ipks/project/p1/a.pdf"] != "application/pdf" {
		t.Fatalf("a.pdf içerik/ct yanlış: %q %q", dstFake.data["ipks/project/p1/a.pdf"], dstFake.ct["ipks/project/p1/a.pdf"])
	}
	if _, ok := dstFake.data["ipks/project/p2/c.txt"]; ok {
		t.Fatal("prefix dışı nesne kopyalandı")
	}

	// Tekrar: hedefte aynı boyutta olanlar atlanır.
	rep, err = MigrateObjects(ctx, src, dst, "project/p1/", "", 100, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Copied != 0 || rep.Existing != 2 {
		t.Fatalf("rerun: %+v", rep)
	}
}
