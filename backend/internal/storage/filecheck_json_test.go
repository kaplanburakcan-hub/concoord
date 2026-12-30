package storage

import (
	"bytes"
	"testing"
)

// 3B model paketi (.json) yüklenebilmeli; çalıştırılabilir içerik hâlâ reddedilmeli.
func TestValidateUpload_JSONModelPaketi(t *testing.T) {
	ok := bytes.NewReader([]byte(`{"files":{"model/meta.json":"{}"}}`))
	if _, err := ValidateUpload(ok, "kars-model-bundle.json"); err != nil {
		t.Fatalf("json paketi reddedildi: %v", err)
	}
	exe := bytes.NewReader(append([]byte("MZ"), make([]byte, 600)...))
	if _, err := ValidateUpload(exe, "model.json"); err == nil {
		t.Fatal("çalıştırılabilir içerik .json adıyla kabul edildi")
	}
}
