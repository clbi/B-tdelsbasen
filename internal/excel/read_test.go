package excel_test

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/clbi/B-tdelsbasen/internal/excel"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

func workbook(t *testing.T, rows ...[]any) *bytes.Buffer {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow("Sheet1", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return &b
}

func read(t *testing.T, rows ...[]any) excel.File {
	t.Helper()
	file, err := excel.Read(workbook(t, rows...))
	if err != nil {
		t.Fatal(err)
	}
	return file
}

var titles = []any{"Artikelnummer", "Benämning", "Pris", "Låda ", "Antal"}

func ore(n int64) *int64 { return &n }

func TestRead(t *testing.T) {
	file := read(t, []any{"Honda, hösten"}, titles,
		[]any{" ABC-1\n", "O-ring", 138, 1, 2},
		[]any{"abc-1", "O-ring 25 mm", "1 249,50 kr", 1, "3 st"},
		[]any{"ABC-1", nil, nil, "B2", 4},
		nil,
		[]any{40123456789, nil, nil, nil, 1},
		[]any{1234567890123456789, nil, 0.29},
		[]any{"1E+15"},
	)
	want := []store.ImportArticle{
		{ArticleNumber: "ABC-1", Name: "O-ring 25 mm", PriceOre: ore(124950), Stock: []store.ImportStock{{LocationCode: "1", Quantity: 5}, {LocationCode: "B2", Quantity: 4}}},
		{ArticleNumber: "40123456789", Stock: []store.ImportStock{{Quantity: 1}}},
		{ArticleNumber: "1234567890123456789", PriceOre: ore(29)},
		{ArticleNumber: "1E+15"},
	}
	if !reflect.DeepEqual(file.Articles, want) {
		t.Errorf("got %+v, want %+v", file.Articles, want)
	}
	notes := []excel.Remark{{Code: "added_up", Rows: []int{3, 4, 5}, ArticleNumber: "ABC-1"}, {Code: "different_prices", Rows: []int{3, 4, 5}, ArticleNumber: "ABC-1"}}
	if !reflect.DeepEqual(file.Notes, notes) || len(file.Skipped) > 0 {
		t.Errorf("got the notes %+v and skipped %+v", file.Notes, file.Skipped)
	}
}

func TestReadSkipsWhatItCannotTell(t *testing.T) {
	file := read(t, titles,
		[]any{"A", "Lock", 10, 1, 1},
		[]any{"A", "Filter", 20, 1, 1},
		[]any{nil, "Bult", 10, 1, 1},
		[]any{"B", "Bult", "ring", 1, 1},
		[]any{"C", "Bult", 10, 1, 1.5},
		[]any{"D", "Bult", 10, 1, -1},
		[]any{"E", "Bult", 10, 1, 2147483647},
		[]any{"E", "Bult", 10, 1, 1},
		[]any{"F", "Bult", 10, 1, "NaN"},
		[]any{"G", "Bult", -10, 1, 1},
	)
	want := []excel.Remark{
		{"different_names", []int{2, 3}, "A", ""},
		{"bad_price", []int{5}, "B", "ring"},
		{"bad_quantity", []int{6}, "C", "1.5"},
		{"bad_quantity", []int{7}, "D", "-1"},
		{"bad_quantity", []int{9}, "E", "1"},
		{"bad_quantity", []int{10}, "F", "NaN"},
		{"bad_price", []int{11}, "G", "-10"},
	}
	want = append([]excel.Remark{{"no_number", []int{4}, "", "Bult"}}, want...)
	if !reflect.DeepEqual(file.Skipped, want) || len(file.Articles) > 0 {
		t.Errorf("got %+v and %+v, want %+v", file.Skipped, file.Articles, want)
	}
}

func TestReadRefusesOtherFiles(t *testing.T) {
	if _, err := excel.Read(strings.NewReader("inte Excel")); !errors.Is(err, excel.ErrUnreadable) {
		t.Errorf("got %v", err)
	}
	if _, err := excel.Read(workbook(t, []any{"Namn", "Telefon"})); !errors.Is(err, excel.ErrNoNumbers) {
		t.Errorf("got %v", err)
	}
	many := make([][]any, 10_002)
	many[0] = titles
	for i := range many[1:] {
		many[i+1] = []any{i}
	}
	if _, err := excel.Read(workbook(t, many...)); !errors.Is(err, excel.ErrTooManyRows) {
		t.Errorf("got %v", err)
	}
}

func TestReadWhatWriteWrote(t *testing.T) {
	in := store.ArticleInput{ArticleNumber: "00501", Name: "Impeller", Brand: "Tohatsu", Fits: "2,5 hk", Description: "Rad ett\nRad två", PriceOre: ore(34950), PurchasePriceOre: ore(29)}
	var b bytes.Buffer
	if err := excel.Write(&b, []store.Article{{ID: 1, ArticleInput: in}}, []store.ArticleLocation{{ArticleID: 1, LocationCode: "2", Quantity: 3}, {ArticleID: 1, LocationCode: "02", Quantity: 4}}, nil); err != nil {
		t.Fatal(err)
	}
	file, err := excel.Read(&b)
	want := []store.ImportArticle{{
		ArticleNumber: in.ArticleNumber, Name: in.Name, Brand: in.Brand, Fits: in.Fits, Description: in.Description, PriceOre: in.PriceOre, PurchasePriceOre: in.PurchasePriceOre,
		Stock: []store.ImportStock{{LocationCode: "2", Quantity: 3}, {LocationCode: "02", Quantity: 4}},
	}}
	if err != nil || !reflect.DeepEqual(file.Articles, want) || len(file.Notes)+len(file.Skipped) > 0 {
		t.Errorf("got %+v, %v, want %+v", file, err, want)
	}
}
