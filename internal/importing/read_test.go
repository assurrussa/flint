package importing_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	excel "github.com/assurrussa/laravel-go-excel"

	"github.com/assurrussa/flint/internal/importing"
)

func columns() []importing.Field {
	return []importing.Field{
		{Key: "name", Label: "Product", Labels: map[string]string{"ru": "Название"}},
		{Key: "sku", Label: "SKU"},
	}
}

func csvRequest(data string, mapping map[string]int) importing.Request {
	return importing.Request{Format: excel.CSV, Reader: strings.NewReader(data), Size: int64(len(data)), Mapping: mapping}
}

func TestMapColumns(t *testing.T) {
	for _, tc := range []struct {
		headers string
		mapping map[string]int
		want    map[string]int
	}{
		{"sku,extra,name", nil, map[string]int{"sku": 1, "name": 3}},
		{"SKU,extra, наЗВание ", nil, map[string]int{"sku": 1, "name": 3}},
		{"SKU,extra,Product", nil, map[string]int{"sku": 1, "name": 3}},
		{"sku,SKU,Product", nil, map[string]int{"name": 3}},
		{"barcode,name,Product", nil, map[string]int{}},
		{"sku,name,Product", map[string]int{"name": 3, "sku": 1}, map[string]int{"name": 3, "sku": 1}},
		{"name,sku,Product", map[string]int{"sku": 1}, map[string]int{"sku": 1}},
		{"sku,extra,name", map[string]int{}, map[string]int{}},
	} {
		req := csvRequest("\ufeff"+tc.headers+"\r\n001,unused,\"multi\nline\"\r\n002,x,last", tc.mapping)
		fields := columns()
		var got []importing.Row
		p, err := importing.Read(t.Context(), req, fields, 2, req.Size, func(row importing.Row) error {
			got = append(got, row)
			return nil
		})
		if err != nil || !maps.Equal(p.Mapping, tc.want) || p.Ready != (len(tc.want) == 2) || p.Total != 2 {
			t.Fatalf("%q: %+v, %v", tc.headers, p, err)
		}
		if !slices.Equal(p.Headers, strings.Split(tc.headers, ",")) ||
			!slices.Equal(p.Sample, []string{"001", "unused", "multi\nline"}) {
			t.Fatalf("headers and sample: %+v", p)
		}
		fields[0].Labels["ru"] = "changed"
		clear(req.Mapping)
		if p.Fields[0].Labels["ru"] != "Название" || !maps.Equal(p.Mapping, tc.want) || p.Rows == nil || p.Errors == nil {
			t.Fatalf("preview must own its data: %+v", p)
		}
		if !p.Ready {
			if len(got) != 0 {
				t.Fatalf("unexpected validation for incomplete mapping: %+v", got)
			}
			continue
		}
		if len(got) != 2 || got[0].Number != 2 || got[1].Number != 3 ||
			!maps.Equal(got[0].Values, map[string]string{"name": "multi\nline", "sku": "001"}) {
			t.Fatalf("mapped data: %+v", got)
		}
	}
}

func TestAmbiguousLabelAndBadMappings(t *testing.T) {
	fields := columns()
	fields[1].Label = fields[0].Label
	req := csvRequest("Product,Code\nLamp,1", nil)
	unexpected := func(importing.Row) error { return errors.New("should not be validated") }
	p, err := importing.Read(t.Context(), req, fields, 1, req.Size, unexpected)
	if err != nil || p.Ready || len(p.Mapping) != 0 {
		t.Fatalf("ambiguous label: %+v, %v", p, err)
	}
	for _, m := range []map[string]int{
		{"sku": 0}, {"sku": -1}, {"sku": 3}, {"name": 1, "sku": 1}, {"id": 1},
	} {
		req.Mapping = m
		if _, err := importing.Read(t.Context(), req, fields, 1, req.Size, unexpected); !errors.Is(err, importing.ErrInvalid) {
			t.Fatalf("mapping %v: %v", m, err)
		}
	}
}

func TestDiscardPartialPreview(t *testing.T) {
	const csv = "name,sku\nLamp,AB\nMat,CD"
	for _, tc := range []struct {
		data   string
		rows   int
		bytes  int64
		want   error
		source error
	}{
		{"", 2, 100, importing.ErrInvalid, excel.ErrInvalid},
		{"name,sku", 2, 100, importing.ErrInvalid, nil},
		{"sku,sku\na,b", 2, 100, importing.ErrInvalid, excel.ErrInvalid},
		{csv + "\nwrong width", 3, 100, importing.ErrInvalid, excel.ErrInvalid},
		{"other\nx\n\"missing quote", 2, 100, importing.ErrInvalid, excel.ErrInvalid},
		{csv, 1, 100, importing.ErrLimit, nil},
		{csv, 2, int64(len(csv) - 1), importing.ErrLimit, excel.ErrLimit},
		{strings.Repeat("x,", 64) + "sku\na", 1, 512, importing.ErrLimit, excel.ErrLimit},
		{strings.Repeat("x", 257) + "\na", 1, 512, importing.ErrLimit, nil},
	} {
		req := csvRequest(tc.data, nil)
		p, err := importing.Read(t.Context(), req, columns(), tc.rows, tc.bytes, func(importing.Row) error { return nil })
		if !errors.Is(err, tc.want) || tc.source != nil && !errors.Is(err, tc.source) || !reflect.DeepEqual(p, importing.Preview{}) {
			t.Fatalf("%q: %+v, %v", tc.data, p, err)
		}
	}
}

func TestStopReading(t *testing.T) {
	req := csvRequest("name,sku\nLamp,1\nMat,2", nil)
	stop := errors.New("resolver failed")
	if _, err := importing.Read(t.Context(), req, columns(), 2, req.Size, func(importing.Row) error {
		return stop
	}); !errors.Is(err, stop) {
		t.Fatalf("visitor failure: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	n := 0
	_, err := importing.Read(ctx, req, columns(), 2, req.Size, func(importing.Row) error {
		n++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || n != 1 {
		t.Fatalf("cancelled after %d records: %v", n, err)
	}
}

func TestPreviewLimits(t *testing.T) {
	original := strings.Repeat("Я", 300)
	req := csvRequest("name,sku\n"+strings.Repeat(original+",1\n", 160), nil)
	var rows []importing.Row
	p, err := importing.Read(t.Context(), req, columns(), 160, req.Size, func(row importing.Row) error {
		rows = append(rows, row)
		return nil
	})
	if err != nil || len(rows) != 160 || utf8.RuneCountInString(p.Sample[0]) != 80 {
		t.Fatalf("sample: %+v, %v", p, err)
	}
	for i, row := range rows {
		row.Status = []string{"create", "update", "invalid", "conflict"}[i%4]
		var problems []importing.Problem
		if i >= 50 {
			problems = []importing.Problem{{Number: row.Number, Field: "name", Message: original}}
		}
		p.Add(row, problems)
	}
	if p.Total != 160 || p.Create != 40 || p.Update != 40 || p.Conflicts != 40 || p.Invalid != 40 ||
		len(p.Rows) != 50 || len(p.Errors) != 100 || p.Errors[0].Number != 52 || p.ErrorCount != 110 {
		t.Fatalf("totals: %d rows, %d problems, %d retained", p.Total, p.ErrorCount, len(p.Errors))
	}
	if rows[0].Values["name"] != original || utf8.RuneCountInString(p.Rows[0].Values["name"]) != 256 ||
		utf8.RuneCountInString(p.Errors[0].Message) != 256 {
		t.Fatal("preview must bound displayed text and preserve full input")
	}
}

func workbook(t *testing.T, text, rows string) importing.Request {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, xml := range map[string]string{
		"[Content_Types].xml": "<Types/>",
		"_rels/.rels": `<Relationships>
		  <Relationship Id="book" Type="x/officeDocument" Target="xl/workbook.xml"/>
		</Relationships>`,
		"xl/workbook.xml": `<workbook xmlns:r="relationships"><sheets><sheet name="Data" r:id="rows"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships>
		  <Relationship Id="rows" Type="x/worksheet" Target="sheet.xml"/>
		  <Relationship Id="strings" Type="x/sharedStrings" Target="strings.xml"/>
		</Relationships>`,
		"xl/strings.xml": "<sst><si><t>" + text + "</t></si></sst>",
		"xl/sheet.xml": `<worksheet><sheetData><row><c t="inlineStr"><is><t>sku</t></is></c></row>` +
			rows + "</sheetData></worksheet>",
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(w, xml); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return importing.Request{Format: excel.XLSX, Reader: bytes.NewReader(data.Bytes()), Size: int64(data.Len())}
}

func TestWorksheetNumbersAndSharedStringBudget(t *testing.T) {
	const cell = `<c t="s"><v>0</v></c></row>`
	req := workbook(t, "001_x005F_x0041_", `<row r="197">`+cell)
	var got importing.Row
	p, err := importing.Read(t.Context(), req, columns()[1:], 1, req.Size, func(row importing.Row) error {
		got = row
		return nil
	})
	if err != nil || p.Total != 1 || got.Number != 197 || got.Values["sku"] != "001_x0041_" {
		t.Fatalf("sparse worksheet: %+v, %v", got, err)
	}
	req = workbook(t, strings.Repeat("x", 32000), strings.Repeat("<row>"+cell, 525))
	if _, err = importing.Read(t.Context(), req, columns(), 525, req.Size, func(importing.Row) error {
		return errors.New("should not validate with missing name")
	}); !errors.Is(err, importing.ErrLimit) {
		t.Fatalf("expanded shared string values: %v", err)
	}
}
