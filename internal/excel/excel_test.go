package excel_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/clbi/B-tdelsbasen/internal/excel"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

func write(t *testing.T, articles []store.Article, stock []store.ArticleLocation) *excelize.File {
	t.Helper()
	var b bytes.Buffer
	if err := excel.Write(&b, articles, stock, []store.KitPart{{KitID: 3, ArticleNumber: "BLAD", Quantity: 6}, {KitID: 3, ArticleNumber: "NAV", Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func rows(t *testing.T, f *excelize.File, sheet string) [][]string {
	t.Helper()
	rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestWrite(t *testing.T) {
	price := int64(124950)
	f := write(t, []store.Article{
		{ID: 1, TotalQuantity: 5, ArticleInput: store.ArticleInput{ArticleNumber: "00501", Name: "Impeller <6 blad> & packning",
			Brand: "Tohatsu", Fits: "2,5 hk", Description: "Rad ett\nRad två", PriceOre: &price, VisibleOnWeb: true}},
		{ID: 2, ArticleInput: store.ArticleInput{ArticleNumber: "=1+1", Name: "Tändstift"}},
		{ID: 3, IsKit: true, TotalQuantity: 2, ArticleInput: store.ArticleInput{ArticleNumber: "SATS", Name: "Servicesats"}},
	}, []store.ArticleLocation{
		{ArticleID: 1, LocationCode: "A1", LocationName: "Hylla vid dörren", Quantity: 3},
		{ArticleID: 1, LocationCode: "2", Quantity: 2},
	})

	got := rows(t, f, "Artiklar")[1:]
	want := [][]string{
		{"00501", "Impeller <6 blad> & packning", "1249.5", "A1", "3", "Tohatsu", "2,5 hk", "Rad ett\nRad två", "", "Hylla vid dörren", "Ja"},
		{"00501", "Impeller <6 blad> & packning", "1249.5", "2", "2", "Tohatsu", "2,5 hk", "Rad ett\nRad två", "", "", "Ja"},
		{"=1+1", "Tändstift", "", "", "0", "", "", "", "", "", "Nej"},
		{"SATS", "Servicesats", "", "", "", "", "", "", "", "", "Nej", "6 st BLAD, 1 st NAV"},
	}
	for i := range got { // whether an empty last cell is there makes no difference
		for len(got[i]) > 0 && got[i][len(got[i])-1] == "" {
			got[i] = got[i][:len(got[i])-1]
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	if formula, _ := f.GetCellFormula("Artiklar", "A4"); formula != "" {
		t.Errorf("an article number became the formula %q", formula)
	}
	if shown, _ := f.GetCellValue("Artiklar", "C2"); shown != "1,249.50" {
		t.Errorf("the price is shown as %q", shown)
	}
}

func TestWriteEmptyRegister(t *testing.T) {
	f := write(t, nil, nil)
	if got := rows(t, f, "Artiklar"); len(got) != 1 || got[0][0] != "Artikelnummer" {
		t.Errorf("got %q, want only titles", got)
	}
}
