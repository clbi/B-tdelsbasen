package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// What can have happened to parts that are taken out.
const (
	Sold     = "sold"
	Scrapped = "scrapped"
)

// RemoveStock takes out parts that were sold or scrapped. A sale is recorded at
// price, for one part, or at the article's price if price is nil.
func (s *Store) RemoveStock(ctx context.Context, userID, articleID, locationID int64, quantity int32, outcome string, price *int64, reason string) error {
	if quantity <= 0 || (outcome != Sold && outcome != Scrapped) || (outcome == Scrapped && price != nil) {
		return ErrInvalid
	}
	return s.changeOwnStock(ctx, articleID, func(tx pgx.Tx) error {
		c := change{kind: "adjust", reason: reason, outcome: &outcome, price: price}
		var articlePrice *int64
		if err := tx.QueryRow(ctx, `select price_ore, purchase_price_ore from articles where id = $1`, articleID).Scan(&articlePrice, &c.purchasePrice); err != nil {
			return err
		}
		if outcome == Sold && price == nil {
			c.price = articlePrice
		}
		return applyDelta(ctx, tx, userID, articleID, locationID, -quantity, c)
	})
}

// StockValue is what everything in stock is worth. Articles without a price
// can't be part of the sum, so they are counted instead.
type StockValue struct {
	Quantity             int64 `json:"quantity" db:"quantity"`
	PriceOre             int64 `json:"price_ore" db:"price_ore"`
	PurchasePriceOre     int64 `json:"purchase_price_ore" db:"purchase_price_ore"`
	WithoutPrice         int64 `json:"without_price" db:"without_price"`
	WithoutPurchasePrice int64 `json:"without_purchase_price" db:"without_purchase_price"`
}

func (s *Store) StockValue(ctx context.Context) (StockValue, error) {
	rows, err := s.pool.Query(ctx, `
		select coalesce(sum(quantity), 0)::bigint as quantity,
		       coalesce(sum(quantity * price_ore), 0)::bigint as price_ore,
		       coalesce(sum(quantity * purchase_price_ore), 0)::bigint as purchase_price_ore,
		       count(*) filter (where price_ore is null) as without_price,
		       count(*) filter (where purchase_price_ore is null) as without_purchase_price
		from (
			select a.price_ore, a.purchase_price_ore, sum(s.quantity) as quantity
			from articles a join stock s on s.article_id = a.id
			where a.deleted_at is null
			group by a.id having sum(s.quantity) > 0
		) in_stock`)
	if err != nil {
		return StockValue{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[StockValue])
}

// MonthlySales sums up one month, such as 2026-12. The parts without a price
// are part of the quantities but not of the sums.
type MonthlySales struct {
	Month                        string `json:"month" db:"month"`
	Sold                         int64  `json:"sold" db:"sold"`
	SoldOre                      int64  `json:"sold_ore" db:"sold_ore"`
	SoldWithoutPrice             int64  `json:"sold_without_price" db:"sold_without_price"`
	Scrapped                     int64  `json:"scrapped" db:"scrapped"`
	ScrappedOre                  int64  `json:"scrapped_ore" db:"scrapped_ore"` // purchase price
	ScrappedWithoutPurchasePrice int64  `json:"scrapped_without_purchase_price" db:"scrapped_without_purchase_price"`
}

// SalesByMonth returns the months when something was sold or scrapped, latest first. A sold kit counts as one part.
func (s *Store) SalesByMonth(ctx context.Context) ([]MonthlySales, error) {
	rows, err := s.pool.Query(ctx, `
		select to_char(created_at at time zone 'Europe/Stockholm', 'YYYY-MM') as month,
		       coalesce(sum(-delta) filter (where outcome = 'sold'), 0)::bigint as sold,
		       coalesce(sum(-delta * price_ore) filter (where outcome = 'sold'), 0)::bigint as sold_ore,
		       coalesce(sum(-delta) filter (where outcome = 'sold' and price_ore is null), 0)::bigint as sold_without_price,
		       coalesce(sum(-delta) filter (where outcome = 'scrapped'), 0)::bigint as scrapped,
		       coalesce(sum(-delta * purchase_price_ore) filter (where outcome = 'scrapped'), 0)::bigint as scrapped_ore,
		       coalesce(sum(-delta) filter (where outcome = 'scrapped' and purchase_price_ore is null), 0)::bigint as scrapped_without_purchase_price
		from stock_movements where outcome is not null and kit_movement_id is null group by 1 order by 1 desc`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[MonthlySales])
}

// Removal is one time that parts were sold or scrapped. The prices are for one part.
type Removal struct {
	ID               int64     `json:"id" db:"id"`
	ArticleID        int64     `json:"article_id" db:"article_id"`
	ArticleNumber    string    `json:"article_number" db:"article_number"`
	ArticleName      string    `json:"article_name" db:"article_name"`
	Outcome          string    `json:"outcome" db:"outcome"`
	Quantity         int32     `json:"quantity" db:"quantity"`
	PriceOre         *int64    `json:"price_ore" db:"price_ore"`
	PurchasePriceOre *int64    `json:"purchase_price_ore" db:"purchase_price_ore"`
	UserName         string    `json:"user_name" db:"user_name"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
}

// Removals returns everything that was sold or scrapped, latest first. A sold kit is one, not its parts.
func (s *Store) Removals(ctx context.Context, limit, offset int) ([]Removal, error) {
	rows, err := s.pool.Query(ctx, `
		select m.id, m.article_id, a.article_number, a.name as article_name, m.outcome, -m.delta as quantity,
		       m.price_ore, m.purchase_price_ore, u.name as user_name, m.created_at
		from stock_movements m join articles a on a.id = m.article_id join users u on u.id = m.user_id
		where m.outcome is not null and m.kit_movement_id is null order by m.id desc limit $1 offset $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Removal])
}
