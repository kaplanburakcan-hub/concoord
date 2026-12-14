package money

import "testing"

func TestLineTotal(t *testing.T) {
	cases := []struct{ qty, price, want float64 }{
		{215.55, 10.35, 2230.94},
		{1.005, 100, 101},   // miktar önce 1,01 olur
		{2.344, 1000, 2340}, // 3. hane hesaba girmez
		{-1.005, 100, -101},
	}
	for _, c := range cases {
		if got := LineTotal(c.qty, c.price); got != c.want {
			t.Errorf("LineTotal(%v, %v) = %v, beklenen %v", c.qty, c.price, got, c.want)
		}
	}
}
