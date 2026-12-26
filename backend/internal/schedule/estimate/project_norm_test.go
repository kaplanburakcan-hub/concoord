package estimate

import "testing"

// Proje normu yalnız kodu ve adı tutan kaleme uygulanır; adla eşleşmeye girmez.
func TestProjectNorms(t *testing.T) {
	norms := []Norm{
		{ID: "a", Imalat: "Damper motorlu yangın damperi 400x350", Birim: "adet", Source: "kullanici", PozNo: "X-1", PozOnly: true},
		{ID: "b", Imalat: "Kablolu uzaktan kumanda", Birim: "adet", Source: "kullanici", PozNo: "X-1", PozOnly: true},
	}
	it := Item{PozNo: "X-1", Tanim: "Kablolu Uzaktan Kumanda", Birim: "AD"}
	if n, ok := matchPoz(it, norms); !ok || n.ID != "b" {
		t.Fatalf("aynı kodda adı tutan seçilmeli: %v %v", n.ID, ok)
	}
	other := Item{PozNo: "X-1", Tanim: "Lavabo bataryası", Birim: "adet"}
	if _, ok := matchPoz(other, norms); ok {
		t.Fatal("adı tutmayan kaleme proje normu uygulanmamalı")
	}
	if _, _, ok := match(Item{Tanim: "Kablolu uzaktan kumanda", Birim: "adet"}, norms); ok {
		t.Fatal("proje normu adla eşleşmeye girmemeli")
	}
}
