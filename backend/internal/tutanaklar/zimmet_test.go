package tutanaklar

import "testing"

func TestKalemDenetimi(t *testing.T) {
	gecerli := func() []Kalem {
		return []Kalem{{Ad: " Baret ", Miktar: 2, BirimDeger: 150.25}, {Ad: "Yelek", Miktar: 1, Birim: "adet", BirimDeger: 90}}
	}
	ks := gecerli()
	if msg := kalemleriDenetle(ks); msg != "" {
		t.Fatal(msg)
	}
	if ks[0].Ad != "Baret" || ks[0].Birim != "adet" {
		t.Errorf("normalleştirme: %+v", ks[0])
	}
	if got := kalemToplami(ks); got != 390.5 {
		t.Errorf("toplam = %v", got)
	}
	if got := kalemOzeti(ks); got != "Baret (2 adet), Yelek (1 adet)" {
		t.Errorf("özet = %q", got)
	}
	for ad, boz := range map[string]func(*Kalem){
		"değersiz":    func(k *Kalem) { k.BirimDeger = 0 },
		"kuruş altı":  func(k *Kalem) { k.BirimDeger = 0.001 },
		"miktarsız":   func(k *Kalem) { k.Miktar = 0 },
		"adsız":       func(k *Kalem) { k.Ad = " " },
		"bozuk seçim": func(k *Kalem) { s := "x"; k.KKDID = &s },
	} {
		ks := gecerli()
		boz(&ks[0])
		if kalemleriDenetle(ks) == "" {
			t.Errorf("%s kabul edildi", ad)
		}
	}
	if kalemleriDenetle(nil) == "" {
		t.Error("boş liste kabul edildi")
	}
}
