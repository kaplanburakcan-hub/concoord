package budget

import "testing"

func TestComputeWithContract(t *testing.T) {
	rate := 5.0
	lines := func() []Line {
		return []Line{
			{GroupCode: "A", LineCode: "A1", Kind: "amount", Amount: 800},
			{GroupCode: "G", LineCode: "G1", Kind: "percent", RatePct: &rate},
		}
	}
	bedel := 1000.0
	l := lines()
	if s := ComputeWithContract(l, &bedel); s.Profit != 200 || s.GrandTotal != 1000 || l[1].Amount != 200 {
		t.Fatalf("kar: %+v %+v", s, l[1])
	}
	bedel = 700
	if s := ComputeWithContract(lines(), &bedel); s.Profit != -100 || s.GrandTotal != 700 {
		t.Fatalf("zarar: %+v", s)
	}
	if s := ComputeWithContract(lines(), nil); s.Profit != 40 || s.GrandTotal != 840 {
		t.Fatalf("bedelsiz: %+v", s)
	}
}
