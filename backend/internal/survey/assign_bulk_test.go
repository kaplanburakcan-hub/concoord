package survey

import "testing"

func TestUniquePoz(t *testing.T) {
	used := map[string]bool{"15.150": true, "KŞF-001": true}
	for _, c := range []struct{ in, want string }{
		{"15.150", "15.150-2"}, {" 15.150 ", "15.150-3"}, {"Y.16", "Y.16"},
		{"", "KŞF-002"}, {"  ", "KŞF-003"},
	} {
		if got := uniquePoz(c.in, used); got != c.want {
			t.Fatalf("uniquePoz(%q) = %q, beklenen %q", c.in, got, c.want)
		}
	}
}

func TestPozDescription(t *testing.T) {
	if got := pozDescription("Beton", " A Blok "); got != "Beton — A Blok" {
		t.Fatal(got)
	}
	if got := pozDescription("Beton", ""); got != "Beton" {
		t.Fatal(got)
	}
}
