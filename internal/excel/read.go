package excel

import (
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

var (
	ErrUnreadable  = errors.New("not a workbook that can be read")
	ErrNoNumbers   = errors.New("no column with article numbers")
	ErrTooManyRows = errors.New("the sheet has too many rows")
)

const (
	maxRows       = 10_000
	maxTitleRow   = 20
	maxUnzipped   = 64 << 20 // a small file can unpack to more than the server has room for
	maxPriceKrona = 1e9
)

// columnTitles are the titles of the columns that are read, in lower case. The
// first of each is the one that Write uses.
var columnTitles = map[string][]string{
	"number":        {"artikelnummer", "artikelnr", "artikel nr", "artnr", "art.nr", "art nr", "art. nr"},
	"name":          {"benämning", "namn"},
	"price":         {"pris", "pris inkl. moms, kr", "pris inkl. moms", "pris inkl moms"},
	"location":      {"låda", "lagerplats", "plats", "hylla"},
	"quantity":      {"antal"},
	"brand":         {"märke"},
	"fits":          {"passar till"},
	"description":   {"beskrivning"},
	"purchasePrice": {"inköpspris", "inköpspris, kr"},
}

// Remark is about rows that need a look. Code says why.
type Remark struct {
	Code          string `json:"code"`
	Rows          []int  `json:"rows"` // as Excel numbers them
	ArticleNumber string `json:"article_number"`
	Value         string `json:"value"` // what the cell says, if one cell is wrong
}

// File is what a workbook says about the articles.
type File struct {
	Articles []store.ImportArticle
	Skipped  []Remark // articles that are not in Articles
	Notes    []Remark // articles that are, but where the rows didn't agree
}

type row struct {
	line                             int
	number, name, location           string
	brand, fits, description         string
	price, purchasePrice             *int64
	quantity                         *int32
	priceText, purchaseText, qtyText string
}

// Read reads the articles from the first sheet that has a column with article
// numbers. An article can have several rows, for example one for each location.
func Read(r io.Reader) (File, error) {
	f, err := excelize.OpenReader(r, excelize.Options{RawCellValue: true, UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: maxUnzipped / 4})
	if err != nil {
		return File{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	defer f.Close()
	for _, sheet := range f.GetSheetList() {
		rows, found, err := readSheet(f, sheet)
		if err != nil {
			return File{}, err
		}
		if found {
			return merge(rows), nil
		}
	}
	return File{}, ErrNoNumbers
}

func readSheet(f *excelize.File, sheet string) (found []row, hasTitles bool, err error) {
	rows, err := f.Rows(sheet)
	if err != nil {
		return nil, false, nil // a chart, for example
	}
	defer rows.Close()
	var columns map[string]int
	for line := 1; rows.Next(); line++ {
		cells, err := rows.Columns()
		if err != nil {
			return nil, false, fmt.Errorf("%w: %w", ErrUnreadable, err)
		}
		if columns == nil {
			if columns = findColumns(cells); columns == nil && line >= maxTitleRow {
				return nil, false, nil
			}
			continue
		}
		cell := func(column string) string {
			i, ok := columns[column]
			if !ok || i >= len(cells) {
				return ""
			}
			return strings.TrimSpace(cells[i])
		}
		r := row{
			line: line, number: oneLine(cell("number")), name: oneLine(cell("name")), location: oneLine(cell("location")),
			brand: oneLine(cell("brand")), fits: oneLine(cell("fits")), description: cell("description"),
			priceText: cell("price"), purchaseText: cell("purchasePrice"), qtyText: cell("quantity"),
		}
		if r == (row{line: line}) {
			continue
		}
		if len(found) == maxRows {
			return nil, false, ErrTooManyRows
		}
		if exponent.MatchString(r.number) {
			if r.number, err = plainNumber(f, sheet, columns["number"]+1, line, r.number); err != nil {
				return nil, false, fmt.Errorf("%w: %w", ErrUnreadable, err)
			}
		}
		found = append(found, r)
	}
	if err := rows.Error(); err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	return found, columns != nil, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// findColumns returns where the columns are, or nil if this isn't the row with titles.
func findColumns(cells []string) map[string]int {
	columns := map[string]int{}
	for i, cell := range cells {
		title := strings.ToLower(oneLine(cell))
		for column, titles := range columnTitles {
			if _, taken := columns[column]; !taken && slices.Contains(titles, title) {
				columns[column] = i
			}
		}
	}
	if _, ok := columns["number"]; !ok {
		return nil
	}
	return columns
}

var exponent = regexp.MustCompile(`^\d(\.\d+)?E\+?\d+$`)

// plainNumber undoes that Excel stores a long number as 1.2E+15. As text it is left alone.
func plainNumber(f *excelize.File, sheet string, column, line int, value string) (string, error) {
	cell, err := excelize.CoordinatesToCellName(column, line)
	if err != nil {
		return "", err
	}
	kind, err := f.GetCellType(sheet, cell)
	if err != nil {
		return "", err
	}
	if kind != excelize.CellTypeUnset && kind != excelize.CellTypeNumber {
		return value, nil
	}
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return value, nil
	}
	return strconv.FormatFloat(n, 'f', -1, 64), nil
}

// merge makes one article of the rows that have the same number. The last row
// that says something wins, and quantities at the same location are added up.
func merge(rows []row) File {
	file := File{Articles: []store.ImportArticle{}, Skipped: []Remark{}, Notes: []Remark{}}
	groups := map[string][]row{}
	var order []string
	for _, r := range rows {
		if r.number == "" {
			file.Skipped = append(file.Skipped, Remark{Code: "no_number", Rows: []int{r.line}, Value: r.name})
			continue
		}
		key := strings.ToLower(r.number)
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}
	for _, key := range order {
		group := groups[key]
		remark := Remark{ArticleNumber: group[0].number}
		for _, r := range group {
			remark.Rows = append(remark.Rows, r.line)
		}
		if bad := parse(group); bad != nil {
			file.Skipped = append(file.Skipped, *bad)
			continue
		}
		if !sameName(group) {
			remark.Code = "different_names"
			file.Skipped = append(file.Skipped, remark)
			continue
		}
		a := store.ImportArticle{ArticleNumber: group[0].number}
		var pricesDiffer bool
		var sum int64
		added := false
		places := map[string]int{}
		for _, r := range group {
			keep(&a.Name, r.name)
			keep(&a.Brand, r.brand)
			keep(&a.Fits, r.fits)
			keep(&a.Description, r.description)
			if r.price != nil {
				pricesDiffer = pricesDiffer || a.PriceOre != nil && *a.PriceOre != *r.price
				a.PriceOre = r.price
			}
			if r.purchasePrice != nil {
				a.PurchasePriceOre = r.purchasePrice
			}
			if r.quantity == nil {
				continue
			}
			sum += int64(*r.quantity)
			place := strings.ToLower(r.location)
			if i, seen := places[place]; seen {
				a.Stock[i].Quantity += *r.quantity // checked below
				added = true
				continue
			}
			places[place] = len(a.Stock)
			a.Stock = append(a.Stock, store.ImportStock{LocationCode: r.location, Quantity: *r.quantity})
		}
		if sum > math.MaxInt32 {
			last := group[len(group)-1]
			file.Skipped = append(file.Skipped, Remark{"bad_quantity", []int{last.line}, last.number, last.qtyText})
			continue
		}
		file.Articles = append(file.Articles, a)
		if added {
			remark.Code = "added_up"
			file.Notes = append(file.Notes, remark)
		}
		if pricesDiffer {
			remark.Code = "different_prices"
			file.Notes = append(file.Notes, remark)
		}
	}
	return file
}

func keep(at *string, s string) {
	if s != "" {
		*at = s
	}
}

// parse reads the prices and quantities of the rows, or says which cell is wrong.
func parse(group []row) *Remark {
	for i := range group {
		r := &group[i]
		var ok bool
		if r.price, ok = parsePrice(r.priceText); !ok {
			return &Remark{"bad_price", []int{r.line}, r.number, r.priceText}
		}
		if r.purchasePrice, ok = parsePrice(r.purchaseText); !ok {
			return &Remark{"bad_price", []int{r.line}, r.number, r.purchaseText}
		}
		if r.quantity, ok = parseQuantity(r.qtyText); !ok {
			return &Remark{"bad_quantity", []int{r.line}, r.number, r.qtyText}
		}
	}
	return nil
}

// sameName is false if the rows seem to be about different parts. "Packning"
// and "packning 19242" are the same one.
func sameName(group []row) bool {
	var longest []string
	for _, r := range group {
		if words := strings.Fields(strings.ToLower(r.name)); len(words) > len(longest) {
			longest = words
		}
	}
	for _, r := range group {
		words := strings.Fields(strings.ToLower(r.name))
		if !slices.Equal(words, longest[:len(words)]) {
			return false
		}
	}
	return true
}

var amount = regexp.MustCompile(`^\d+(\.\d+)?(E[+-]?\d+)?$`)

// parsePrice reads a number cell, or text like "1 249,50 kr", as öre. Empty is no price.
func parsePrice(s string) (*int64, bool) {
	if s == "" {
		return nil, true
	}
	s = strings.Join(strings.Fields(s), "") // also the hard spaces that Excel puts between thousands
	s = strings.TrimSuffix(strings.TrimSuffix(strings.ToUpper(s), "KR"), ":-")
	if whole, decimals, found := strings.Cut(s, ","); found {
		s = strings.ReplaceAll(whole, ".", "") + "." + decimals
	}
	if !amount.MatchString(s) {
		return nil, false
	}
	kronor, err := strconv.ParseFloat(s, 64)
	if err != nil || kronor > maxPriceKrona {
		return nil, false
	}
	ore := int64(math.Round(kronor * 100))
	return &ore, true
}

// parseQuantity reads a whole number, also as "4 st". Empty is no quantity.
func parseQuantity(s string) (*int32, bool) {
	if s == "" {
		return nil, true
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(s), "st"))
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n != math.Trunc(n) || n < 0 || n > math.MaxInt32 {
		return nil, false
	}
	quantity := int32(n)
	return &quantity, true
}
