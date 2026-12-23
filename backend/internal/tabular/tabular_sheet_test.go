package tabular

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestReadSheetByNameSkipsFirstSheet(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="Özet" sheetId="1" r:id="rId1"/><sheet name="İş Programı" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>özet</t></is></c></row></sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>kod</t></is></c></row></sheetData></worksheet>`,
	}
	for name, content := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()

	rows, err := ReadSheet(buf.Bytes(), "İş Programı")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0][0] != "kod" {
		t.Fatalf("ikinci sayfa okunmalıydı: %v", rows)
	}

	if _, err := ReadSheet(buf.Bytes(), "Yok"); err == nil {
		t.Fatal("olmayan sayfa adı hata dönmeli")
	}
}
