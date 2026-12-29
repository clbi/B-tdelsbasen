// Package excel writes the register as an Excel workbook, and reads articles from one.
package excel

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

type column struct {
	title string
	width float64
}

// The first five are those of the firm's own list, which Read also takes. See columnTitles.
var columns = []column{
	{"Artikelnummer", 24}, {"Benämning", 32}, {"Pris", 12}, {"Låda", 12}, {"Antal", 10},
	{"Märke", 16}, {"Passar till", 28}, {"Beskrivning", 40}, {"Inköpspris", 12},
	{"Platsens namn", 28}, {"Syns på webben", 17}, {"Består av", 40},
}

const sheet = "Artiklar"

// Write writes a workbook with one row for each location that an article is at,
// or one row if it isn't in stock. Kits have no quantity, since the parts are
// counted on their own rows. The parts are those of the kits. All must be in
// the order that they are to be shown.
func Write(w io.Writer, articles []store.Article, stock []store.ArticleLocation, parts []store.KitPart) error {
	f := excelize.NewFile()
	defer f.Close()
	price, err := f.NewStyle(&excelize.Style{NumFmt: 4}) // #,##0.00, shown the way the reader's Excel is set
	if err != nil {
		return err
	}

	places := map[int64][]store.ArticleLocation{}
	for _, s := range stock {
		places[s.ArticleID] = append(places[s.ArticleID], s)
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
	var rows [][]any
	for _, a := range articles {
		visible := "Nej"
		if a.VisibleOnWeb {
			visible = "Ja"
		}
		add := func(location, quantity, locationName any) {
			rows = append(rows, []any{
				a.ArticleNumber, a.Name, kronor(a.PriceOre), location, quantity,
				a.Brand, a.Fits, a.Description, kronor(a.PurchasePriceOre),
				locationName, visible, strings.Join(contents[a.ID], ", "),
			})
		}
		switch {
		case a.IsKit:
			add(nil, nil, nil)
		case len(places[a.ID]) == 0:
			add(nil, 0, nil)
		}
		for _, s := range places[a.ID] {
			add(locationCell(s.LocationCode), s.Quantity, s.LocationName)
		}
	}

	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	if err := writeSheet(f, rows); err != nil {
		return err
	}
	return f.Write(w)
}

// locationCell makes a code like 12 a number, so that Excel sorts 2 before 12.
func locationCell(code string) any {
	if n, err := strconv.Atoi(code); err == nil && strconv.Itoa(n) == code {
		return n
	}
	return code
}

// writeSheet writes the rows as a table that can be sorted and filtered, below
// titles that stay in view. Printed, it is as wide as the paper.
func writeSheet(f *excelize.File, rows [][]any) error {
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
	if err := sw.AddTable(&excelize.Table{Range: "A1:" + end, Name: "Artiklar_tabell", StyleName: "TableStyleMedium2"}); err != nil {
		return err
	}
	return sw.Flush()
}
