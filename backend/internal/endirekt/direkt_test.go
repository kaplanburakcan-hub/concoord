package endirekt

import "testing"

func TestGiderYeri(t *testing.T) {
	if k, d, ok := GiderYeri(""); !ok || k != nil || d != nil {
		t.Fatal("boş: seçilmedi olmalı")
	}
	if k, d, ok := GiderYeri("direkt:Kaba Yapı"); !ok || k != nil || d == nil || *d != "Kaba Yapı" {
		t.Fatal("direkt disiplin çözülmedi")
	}
	if k, d, ok := GiderYeri("06802be9-d6e4-4bc8-abb4-6aaa6bfc840f"); !ok || k == nil || d != nil {
		t.Fatal("kalem kimliği çözülmedi")
	}
	for _, s := range []string{"direkt:", "abc"} {
		if _, _, ok := GiderYeri(s); ok {
			t.Fatalf("%q reddedilmeliydi", s)
		}
	}
}
