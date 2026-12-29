// Package excel writes the register as an Excel workbook, for people to read.
package excel

import (
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

type column struct {
	title string
	width float64
}

var articleColumns = []column{
	{"Artikelnummer", 18}, {"Benämning", 32}, {"Märke", 16}, {"Passar till", 28}, {"Beskrivning", 40},
	{"I lager", 10}, {"Lagerplatser", 28}, {"Pris inkl. moms, kr", 20}, {"Inköpspris, kr", 16}, {"Syns på webben", 17}, {"Består av", 40},
}

var stockColumns = []column{
	{"Artikelnummer", 18}, {"Benämning", 32}, {"Lagerplats", 14}, {"Platsens namn", 28}, {"Antal", 10},
}

// Write writes a workbook with one sheet of articles and one of the stock at
// each location. The parts are those of the kits. All must be in the order that they are to be shown.
func Write(w io.Writer, articles []store.Article, stock []store.ArticleLocation, parts []store.KitPart) error {
	f := excelize.NewFile()
	defer f.Close()
	price, err := f.NewStyle(&excelize.Style{NumFmt: 4}) // #,##0.00, shown the way the reader's Excel is set
	if err != nil {
		return err
	}

	names := map[int64][2]string{}
	places := map[int64][]string{}
	for _, s := range stock {
		places[s.ArticleID] = append(places[s.ArticleID], fmt.Sprintf("%s: %d", s.LocationCode, s.Quantity))
	}
	contents := map[int64][]string{}
	for _, p := range parts {
		contents[p.KitID] = append(contents[p.KitID], fmt.Sprintf("%d st %s", p.Quantity, p.ArticleNumber))
	}
	kronor := func(ore *int64) any {
		if ore == nil {
			return nil
		}
		return excelize.Cell{StyleID: price, Value: float64(*ore) / 100}
	}
	articleRows := make([][]any, len(articles))
	for i, a := range articles {
		names[a.ID] = [2]string{a.ArticleNumber, a.Name}
		visible := "Nej"
		if a.VisibleOnWeb {
			visible = "Ja"
		}
		articleRows[i] = []any{
			a.ArticleNumber, a.Name, a.Brand, a.Fits, a.Description,
			a.TotalQuantity, strings.Join(places[a.ID], ", "), kronor(a.PriceOre), kronor(a.PurchasePriceOre), visible,
			strings.Join(contents[a.ID], ", "),
		}
	}
	stockRows := make([][]any, len(stock))
	for i, s := range stock {
		article := names[s.ArticleID]
		stockRows[i] = []any{article[0], article[1], s.LocationCode, s.LocationName, s.Quantity}
	}

	if err := f.SetSheetName("Sheet1", "Artiklar"); err != nil {
		return err
	}
	if err := writeSheet(f, "Artiklar", "Artiklar_tabell", articleColumns, articleRows); err != nil {
		return err
	}
	if _, err := f.NewSheet("Lagersaldo"); err != nil {
		return err
	}
	if err := writeSheet(f, "Lagersaldo", "Lagersaldo_tabell", stockColumns, stockRows); err != nil {
		return err
	}
	return f.Write(w)
}

// writeSheet writes the rows as a table that can be sorted and filtered, below
// titles that stay in view. Printed, it is as wide as the paper.
func writeSheet(f *excelize.File, sheet, table string, columns []column, rows [][]any) error {
	fit, landscape, width, height := true, "landscape", 1, 0 // as many pages high as it takes
	if err := f.SetSheetProps(sheet, &excelize.SheetPropsOptions{FitToPage: &fit}); err != nil {
		return err
	}
	if err := f.SetPageLayout(sheet, &excelize.PageLayoutOptions{Orientation: &landscape, FitToWidth: &width, FitToHeight: &height}); err != nil {
		return err
	}
	if err := f.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Titles", RefersTo: sheet + "!$1:$1", Scope: sheet}); err != nil {
		return err
	}
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	titles := make([]any, len(columns))
	for i, c := range columns {
		titles[i] = c.title
		if err := sw.SetColWidth(i+1, i+1, c.width); err != nil {
			return err
		}
	}
	if err := sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	for i, row := range append([][]any{titles}, rows...) {
		if err := sw.SetRow(fmt.Sprintf("A%d", i+1), row); err != nil {
			return err
		}
	}
	// A table needs at least one row below the titles, which may be empty.
	end, err := excelize.CoordinatesToCellName(len(columns), max(len(rows), 1)+1)
	if err != nil {
		return err
	}
	if err := sw.AddTable(&excelize.Table{Range: "A1:" + end, Name: table, StyleName: "TableStyleMedium2"}); err != nil {
		return err
	}
	return sw.Flush()
}
