package budget

import "testing"

func fullTemplate() []Line {
	return TemplateLines()
}

func TestValidateAcceptsTemplate(t *testing.T) {
	if errs := Validate(fullTemplate()); len(errs) != 0 {
		t.Fatalf("şablon geçerli olmalı: %v", errs)
	}
}

func TestValidateRejectsEmptyMainGroup(t *testing.T) {
	var lines []Line
	for _, l := range fullTemplate() {
		if l.GroupCode != "B" {
			lines = append(lines, l)
		}
	}
	errs := Validate(lines)
	if _, ok := errs["group_B"]; !ok {
		t.Fatalf("B grubu boşalınca hata bekleniyordu: %v", errs)
	}
}

func TestValidateAllowsRemovingButKeepsOneLinePerGroup(t *testing.T) {
	var lines []Line
	for _, l := range fullTemplate() {
		if l.LineCode == "A1" || l.LineCode == "A2" {
			continue // A'dan iki kalem silindi, A3..A8 kaldı
		}
		lines = append(lines, l)
	}
	if errs := Validate(lines); len(errs) != 0 {
		t.Fatalf("grupta kalan kalem varken silme geçerli olmalı: %v", errs)
	}
}

func TestValidateAddsCustomLineAndChild(t *testing.T) {
	lines := fullTemplate()
	lines = append(lines, Line{GroupCode: "A", LineCode: "A9", Name: "Yeni iş kalemi", Kind: "amount"})
	lines = append(lines, Line{GroupCode: "A", LineCode: "A2.1", ParentCode: "A2", Name: "Mimari alt iş", Kind: "amount", Amount: 100})
	if errs := Validate(lines); len(errs) != 0 {
		t.Fatalf("yeni kalem ve alt kalem geçerli olmalı: %v", errs)
	}
}

func TestValidateRejectsBadChild(t *testing.T) {
	lines := fullTemplate()
	lines = append(lines, Line{GroupCode: "B", LineCode: "B9", ParentCode: "A2", Name: "x", Kind: "amount"})
	if _, ok := Validate(lines)["B9"]; !ok {
		t.Fatal("farklı gruptaki üst kalem reddedilmeliydi")
	}
	lines = fullTemplate()
	lines = append(lines, Line{GroupCode: "D", LineCode: "D9", ParentCode: "D6", Name: "x", Kind: "amount"})
	if _, ok := Validate(lines)["D9"]; !ok {
		t.Fatal("yüzde kalemine alt kalem reddedilmeliydi")
	}
}

func TestValidateRejectsDuplicateCode(t *testing.T) {
	lines := append(fullTemplate(), Line{GroupCode: "A", LineCode: "A1", Name: "kopya", Kind: "amount"})
	if _, ok := Validate(lines)["A1"]; !ok {
		t.Fatal("tekrarlayan kod reddedilmeliydi")
	}
}

// Üst kalemin tutarı alt kalemlerin toplamıdır; alt kalemler genel toplamı ikinci kez şişirmez.
func TestParentAmountIsSumOfChildren(t *testing.T) {
	lines := []Line{
		{GroupCode: "A", LineCode: "A2", Name: "Mimari", Kind: "amount", Amount: 999},
		{GroupCode: "A", LineCode: "A2.1", ParentCode: "A2", Name: "İç", Kind: "amount", Amount: 300},
		{GroupCode: "A", LineCode: "A2.2", ParentCode: "A2", Name: "Dış", Kind: "amount", Amount: 200},
	}
	s := Compute(lines)
	if lines[0].Amount != 500 {
		t.Fatalf("üst kalem alt toplamı 500 olmalı, %v", lines[0].Amount)
	}
	if s.Direct != 500 {
		t.Fatalf("A grubu 500 olmalı (alt kalemler ayrıca sayılmamalı), %v", s.Direct)
	}
}
