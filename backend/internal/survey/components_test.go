package survey

import "testing"

func TestSplitPrice(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	if total, m, i := SplitPrice(100, nil, nil); total != 100 || m != nil || i != nil {
		t.Fatalf("ayrılmamış: %v %v %v", total, m, i)
	}
	if total, _, _ := SplitPrice(100, f(60.1), f(20.2)); total != 80.3 {
		t.Fatalf("toplam: %v", total)
	}
	if total, m, i := SplitPrice(100, f(60), nil); total != 60 || *m != 60 || i != nil {
		t.Fatalf("yalnız malzeme: %v", total)
	}
}

func TestComponentReqValidate(t *testing.T) {
	p := 5.0
	ok := componentReq{Component: CompIscilik, Source: "ekip", CrewName: "Kalıp ekibi"}
	if f := ok.Validate(); len(f) != 0 {
		t.Fatal(f)
	}
	for _, bad := range []componentReq{
		{Component: CompIscilik, Source: "stok", UnitPrice: &p},
		{Component: CompMalzeme, Source: "ekip", UnitPrice: &p},
		{Component: CompMalzeme, Source: "tedarikci", UnitPrice: &p},
		{Component: CompMalzeme, Source: "stok"},
	} {
		if len(bad.Validate()) == 0 {
			t.Fatalf("geçmemeli: %+v", bad)
		}
	}
}
