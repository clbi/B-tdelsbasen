package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrRegisterChanged means that an import would no longer do what its preview said.
var ErrRegisterChanged = errors.New("the register has changed since the preview")

// noLocation is the code of the location for parts that the file doesn't say where they are.
const noLocation = "Utan låda"

const importReason = "Import från Excel"

// ImportArticle is what a file says about one article. What is empty or nil the file says nothing about.
type ImportArticle struct {
	ArticleNumber    string        `json:"article_number"`
	Name             string        `json:"name"`
	Brand            string        `json:"brand"`
	Fits             string        `json:"fits"`
	Description      string        `json:"description"`
	PriceOre         *int64        `json:"price_ore"`
	PurchasePriceOre *int64        `json:"purchase_price_ore"`
	Stock            []ImportStock `json:"stock"` // each location once
}

type ImportStock struct {
	LocationCode string `json:"location_code"`
	Quantity     int32  `json:"quantity"`
}

// ImportChange is one difference between an article in use and the file.
type ImportChange struct {
	Field        string `json:"field"`                   // as in ImportArticle, or quantity
	LocationCode string `json:"location_code,omitempty"` // for quantity
	From         any    `json:"from"`
	To           any    `json:"to"`
}

type ImportUpdate struct {
	ArticleID     int64          `json:"article_id"`
	ArticleNumber string         `json:"article_number"`
	Name          string         `json:"name"`
	Changes       []ImportChange `json:"changes"`

	input ArticleInput
	kit   bool
	stock []ImportStock
}

// ImportPlan says what an import does to the register.
type ImportPlan struct {
	New          []ImportArticle `json:"new"`
	NewLocations []string        `json:"new_locations"` // that the new articles need
	Changed      []ImportUpdate  `json:"changed"`       // only done if asked for
	Unchanged    int             `json:"unchanged"`
	Fingerprint  string          `json:"fingerprint"`
}

// PlanImport says what Import would do, without doing it. The article numbers
// must differ in more than case.
func (s *Store) PlanImport(ctx context.Context, articles []ImportArticle) (ImportPlan, error) {
	var plan ImportPlan
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		r, err := loadForImport(ctx, tx)
		if err != nil {
			return err
		}
		plan, err = r.plan(articles)
		return err
	})
	return plan, err
}

// Import adds the new articles and, if update is true, changes those in use to
// what the file says. It does everything or nothing. It returns
// ErrRegisterChanged unless fingerprint is that of the plan it would follow.
func (s *Store) Import(ctx context.Context, userID int64, articles []ImportArticle, update bool, fingerprint string) (ImportPlan, error) {
	var plan ImportPlan
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// Others can read meanwhile. Stops also those who lock rows, so that they don't wait for each other.
		if _, err := tx.Exec(ctx, `lock table articles, locations, stock in exclusive mode`); err != nil {
			return err
		}
		r, err := loadForImport(ctx, tx)
		if err != nil {
			return err
		}
		if plan, err = r.plan(articles); err != nil {
			return err
		}
		if plan.Fingerprint != fingerprint {
			return ErrRegisterChanged
		}
		for _, a := range plan.New {
			var id int64
			if err := tx.QueryRow(ctx, `
				insert into articles (article_number, name, brand, fits, description, price_ore, purchase_price_ore)
				values ($1, $2, $3, $4, $5, $6, $7) returning id`,
				a.ArticleNumber, a.Name, a.Brand, a.Fits, a.Description, a.PriceOre, a.PurchasePriceOre).Scan(&id); err != nil {
				return err
			}
			if err := r.count(ctx, tx, userID, id, a.Stock); err != nil {
				return err
			}
		}
		if !update {
			return nil
		}
		for _, u := range plan.Changed {
			if _, err := tx.Exec(ctx, `
				update articles set name = $2, brand = $3, fits = $4, description = $5, price_ore = $6,
				       purchase_price_ore = case when $8 then purchase_price_ore else $7 end, updated_at = now()
				where id = $1`,
				u.ArticleID, u.input.Name, u.input.Brand, u.input.Fits, u.input.Description, u.input.PriceOre, u.input.PurchasePriceOre, u.kit); err != nil {
				return err
			}
			if err := r.count(ctx, tx, userID, u.ArticleID, u.stock); err != nil {
				return err
			}
		}
		return nil
	})
	return plan, translate(err)
}

// importRegister is what the register holds when a file is compared with it.
type importRegister struct {
	articles  map[string]Article // by importKey of the number
	stock     map[int64][]ArticleLocation
	locations map[string]Location // by importKey of the code
}

// importKey makes numbers and codes that only differ in case and spaces equal.
func importKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func loadForImport(ctx context.Context, tx pgx.Tx) (*importRegister, error) {
	r := &importRegister{map[string]Article{}, map[int64][]ArticleLocation{}, map[string]Location{}}
	rows, err := tx.Query(ctx, selectArticle+`where a.deleted_at is null order by a.id`)
	if err != nil {
		return nil, err
	}
	articles, err := pgx.CollectRows(rows, scanArticle)
	if err != nil {
		return nil, err
	}
	for _, a := range articles {
		if _, taken := r.articles[importKey(a.ArticleNumber)]; !taken {
			r.articles[importKey(a.ArticleNumber)] = a
		}
	}
	rows, err = tx.Query(ctx, `
		select s.article_id, l.code as location_code, l.name as location_name, s.quantity
		from stock s join locations l on l.id = s.location_id where s.quantity > 0 order by l.code`)
	if err != nil {
		return nil, err
	}
	stock, err := pgx.CollectRows(rows, pgx.RowToStructByName[ArticleLocation])
	if err != nil {
		return nil, err
	}
	for _, s := range stock {
		r.stock[s.ArticleID] = append(r.stock[s.ArticleID], s)
	}
	rows, err = tx.Query(ctx, `select id, code, name from locations order by id`)
	if err != nil {
		return nil, err
	}
	locations, err := pgx.CollectRows(rows, pgx.RowToStructByName[Location])
	if err != nil {
		return nil, err
	}
	for _, l := range locations {
		if _, taken := r.locations[importKey(l.Code)]; !taken {
			r.locations[importKey(l.Code)] = l
		}
	}
	return r, nil
}

func (r *importRegister) plan(articles []ImportArticle) (ImportPlan, error) {
	plan := ImportPlan{New: []ImportArticle{}, NewLocations: []string{}, Changed: []ImportUpdate{}}
	planned := map[string]bool{}
	for _, a := range articles {
		if current, found := r.articles[importKey(a.ArticleNumber)]; found {
			if u := r.compare(current, a); len(u.Changes) > 0 {
				plan.Changed = append(plan.Changed, u)
			} else {
				plan.Unchanged++
			}
			continue
		}
		if a.Name == "" {
			a.Name = a.ArticleNumber
		}
		stock := []ImportStock{}
		for _, s := range a.Stock {
			if s.Quantity == 0 {
				continue
			}
			s.LocationCode = r.code(s.LocationCode)
			stock = append(stock, s)
			key := importKey(s.LocationCode)
			if _, found := r.locations[key]; !found && !planned[key] {
				planned[key] = true
				plan.NewLocations = append(plan.NewLocations, s.LocationCode)
			}
		}
		a.Stock = stock
		plan.New = append(plan.New, a)
	}
	b, err := json.Marshal(plan)
	if err != nil {
		return ImportPlan{}, err
	}
	sum := sha256.Sum256(b)
	plan.Fingerprint = hex.EncodeToString(sum[:])
	return plan, nil
}

// code returns the code as it is written in the register, if it is there.
func (r *importRegister) code(code string) string {
	if code == "" {
		code = noLocation
	}
	if l, found := r.locations[importKey(code)]; found {
		return l.Code
	}
	return code
}

func (r *importRegister) compare(current Article, a ImportArticle) ImportUpdate {
	u := ImportUpdate{ArticleID: current.ID, ArticleNumber: current.ArticleNumber, Name: current.Name, input: current.ArticleInput, kit: current.IsKit}
	text := func(field string, to string, at *string) {
		if to != "" && to != *at {
			u.Changes = append(u.Changes, ImportChange{Field: field, From: *at, To: to})
			*at = to
		}
	}
	price := func(field string, to *int64, at **int64) {
		if to != nil && (*at == nil || **at != *to) {
			u.Changes = append(u.Changes, ImportChange{Field: field, From: *at, To: *to})
			*at = to
		}
	}
	text("name", a.Name, &u.input.Name)
	text("brand", a.Brand, &u.input.Brand)
	text("fits", a.Fits, &u.input.Fits)
	text("description", a.Description, &u.input.Description)
	price("price_ore", a.PriceOre, &u.input.PriceOre)
	if current.IsKit {
		return u // the rest is that of its parts
	}
	price("purchase_price_ore", a.PurchasePriceOre, &u.input.PurchasePriceOre)

	places := r.stock[current.ID]
	for _, s := range a.Stock {
		if s.LocationCode == "" && len(places) > 1 {
			continue // no telling which one is meant
		}
		if s.LocationCode == "" && len(places) == 1 {
			// Not if the file also has a quantity for that place.
			taken := false
			for _, other := range a.Stock {
				taken = taken || importKey(other.LocationCode) == importKey(places[0].LocationCode)
			}
			if !taken {
				s.LocationCode = places[0].LocationCode
			}
		}
		s.LocationCode = r.code(s.LocationCode)
		var from int32
		for _, p := range places {
			if p.LocationCode == s.LocationCode {
				from = p.Quantity
			}
		}
		if from != s.Quantity {
			u.Changes = append(u.Changes, ImportChange{Field: "quantity", LocationCode: s.LocationCode, From: from, To: s.Quantity})
			u.stock = append(u.stock, s)
		}
	}
	return u
}

// count sets the article's stock, and adds the locations that are missing.
func (r *importRegister) count(ctx context.Context, tx pgx.Tx, userID, articleID int64, stock []ImportStock) error {
	for _, s := range stock {
		key := importKey(s.LocationCode)
		l, found := r.locations[key]
		if !found {
			l.Code = s.LocationCode
			if err := tx.QueryRow(ctx, `insert into locations (code) values ($1) returning id`, l.Code).Scan(&l.ID); err != nil {
				return err
			}
			r.locations[key] = l
		}
		current, err := quantityAt(ctx, tx, articleID, l.ID)
		if err != nil {
			return err
		}
		if err := applyDelta(ctx, tx, userID, articleID, l.ID, s.Quantity-current, change{kind: "count", reason: importReason}); err != nil {
			return err
		}
	}
	return nil
}
