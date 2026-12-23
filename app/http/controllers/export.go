package controllers

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/http"
)

// batas baris sekali ekspor
const maxExport = 100000

// nomor gaya sel, sesuai urutan cellXfs di xlsxStyles
const (
	styleText    = 0
	styleHeader  = 1
	styleInt     = 2
	styleDecimal = 3
	styleDate    = 4
)

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`

const xlsxTypes = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`

const xlsxRootRels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`

const xlsxBookRels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`

const xlsxStyles = `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="1"><numFmt numFmtId="164" formatCode="dd mmm yyyy"/></numFmts><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFDBEAFE"/><bgColor indexed="64"/></patternFill></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="5"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/><xf numFmtId="3" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/><xf numFmtId="4" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/><xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

// validDate hanya menerima tanggal berformat 2006-01-02, selain itu dianggap kosong.
func validDate(s string) string {
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return ""
	}
	return s
}

// filterQuery menyusun parameter pencarian dan tanggal untuk tautan.
func filterQuery(q string, spec listSpec) url.Values {
	v := url.Values{}
	for key, val := range map[string]string{"q": q, "dari": spec.Dari, "sampai": spec.Sampai} {
		if val != "" {
			v.Set(key, val)
		}
	}
	return v
}

func escapeXML(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// colName mengubah 0, 1, 2 menjadi A, B, C.
func colName(i int) string {
	name := ""
	for i >= 0 {
		name = string(rune('A'+i%26)) + name
		i = i/26 - 1
	}
	return name
}

func textCell(ref, s string, style int) string {
	return `<c r="` + ref + `" s="` + strconv.Itoa(style) + `" t="inlineStr"><is><t xml:space="preserve">` + escapeXML(s) + `</t></is></c>`
}

func numberCell(ref, v string, style int) string {
	return `<c r="` + ref + `" s="` + strconv.Itoa(style) + `"><v>` + v + `</v></c>`
}

// dataCell menulis angka dan tanggal sebagai nilai asli, selain itu sebagai teks.
func dataCell(ref, s string, isNumber, isDate bool) string {
	if isNumber {
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			style := styleInt
			if n != float64(int64(n)) {
				style = styleDecimal
			}
			return numberCell(ref, strconv.FormatFloat(n, 'f', -1, 64), style)
		}
	}
	if isDate {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			// Excel menghitung tanggal sebagai jumlah hari sejak 30 Des 1899
			days := (t.Unix() - time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Unix()) / 86400
			return numberCell(ref, strconv.FormatInt(days, 10), styleDate)
		}
	}
	return textCell(ref, s, styleText)
}

// buildXLSX menyusun file Excel satu lembar: judul tebal, lebar kolom pas,
// baris judul dibekukan, dan tombol filter.
func buildXLSX(spec listSpec, data [][]cell) ([]byte, error) {
	widths := make([]int, len(spec.Headers))
	var rowsXML strings.Builder

	rowsXML.WriteString(`<row r="1">`)
	for i, h := range spec.Headers {
		widths[i] = utf8.RuneCountInString(h) + 4 // ruang untuk tombol filter
		rowsXML.WriteString(textCell(colName(i)+"1", h, styleHeader))
	}
	rowsXML.WriteString(`</row>`)

	for r, row := range data {
		num := strconv.Itoa(r + 2)
		rowsXML.WriteString(`<row r="` + num + `">`)
		for i, c := range row {
			isDate := contains(spec.DateCols, i+1)
			n := utf8.RuneCountInString(c.Text) + 2
			if isDate && n < 14 {
				n = 14
			}
			if n > widths[i] {
				widths[i] = n
			}
			rowsXML.WriteString(dataCell(colName(i)+num, c.Text, contains(spec.KgCols, i+1), isDate))
		}
		rowsXML.WriteString(`</row>`)
	}

	var sheet strings.Builder
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	sheet.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	sheet.WriteString(`<cols>`)
	for i, w := range widths {
		if w > 60 {
			w = 60
		}
		n := strconv.Itoa(i + 1)
		sheet.WriteString(`<col min="` + n + `" max="` + n + `" width="` + strconv.Itoa(w) + `" customWidth="1"/>`)
	}
	sheet.WriteString(`</cols><sheetData>`)
	sheet.WriteString(rowsXML.String())
	sheet.WriteString(`</sheetData>`)
	sheet.WriteString(`<autoFilter ref="A1:` + colName(len(spec.Headers)-1) + strconv.Itoa(len(data)+1) + `"/>`)
	sheet.WriteString(`</worksheet>`)

	book := `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` +
		escapeXML(spec.Title) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`

	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, part := range []struct{ name, body string }{
		{"[Content_Types].xml", xlsxTypes},
		{"_rels/.rels", xlsxRootRels},
		{"xl/workbook.xml", book},
		{"xl/_rels/workbook.xml.rels", xlsxBookRels},
		{"xl/styles.xml", xlsxStyles},
		{"xl/worksheets/sheet1.xml", sheet.String()},
	} {
		f, err := z.Create(part.name)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write([]byte(xmlHead + part.body)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// exportXLSX mengirim data sesuai filter sebagai file Excel.
func exportXLSX(ctx http.Context, spec listSpec, q string) http.Response {
	// ambil angka dan tanggal mentah, formatnya diatur oleh Excel
	raw := spec
	raw.KgCols, raw.DateCols = nil, nil

	var errs []string
	data, _ := fetch(&errs, raw, q, 1, maxExport)
	if len(errs) > 0 {
		return ctx.Response().String(500, "Ekspor gagal. Coba lagi atau hubungi admin.")
	}
	file, err := buildXLSX(spec, data)
	if err != nil {
		return ctx.Response().String(500, "Ekspor gagal. Coba lagi atau hubungi admin.")
	}

	name := spec.Key + "-" + time.Now().Format("2006-01-02") + ".xlsx"
	return ctx.Response().
		Header("Content-Disposition", `attachment; filename="`+name+`"`).
		Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", file)
}
