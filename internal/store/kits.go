package store

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// maxParts keeps a kit small enough to show and to sell in one request.
const maxParts = 100

const (
	isKit = `exists (select from article_parts where article_id = a.id)`

	// totalQuantity is what is in stock of the article a, or how many the parts are enough for if it is a kit.
	totalQuantity = `coalesce(
		(select min(case when p.deleted_at is null
		                 then (select coalesce(sum(quantity), 0) from stock where article_id = p.id) / k.quantity
		                 else 0 end)
		 from article_parts k join articles p on p.id = k.part_id where k.article_id = a.id),
		(select sum(quantity) from stock where article_id = a.id), 0)::bigint`

	// purchasePrice is that of the article a. A kit costs what its parts do, and has none if a part has none.
	purchasePrice = `case when ` + isKit + ` then
		(select case when count(*) = count(p.purchase_price_ore) then sum(p.purchase_price_ore * k.quantity)::bigint end
		 from article_parts k join articles p on p.id = k.part_id where k.article_id = a.id)
		else a.purchase_price_ore end`
)

type PartInput struct {
	ArticleID int64 `json:"article_id"`
	Quantity  int32 `json:"quantity"` // in one kit
}

// Part is an article in a kit, and where it can be taken from.
type Part struct {
	ArticleID     int64        `json:"article_id" db:"article_id"`
	ArticleNumber string       `json:"article_number" db:"article_number"`
	Name          string       `json:"name" db:"name"`
	Quantity      int32        `json:"quantity" db:"quantity"`
	PriceOre      *int64       `json:"price_ore" db:"price_ore"`
	DeletedAt     *time.Time   `json:"deleted_at" db:"deleted_at"`
	Stock         []StockLevel `json:"stock" db:"-"` // empty if the part is deleted
}

// Parts lists what the article is made of, or nothing if it isn't a kit.
func (s *Store) Parts(ctx context.Context, articleID int64) ([]Part, error) {
	rows, err := s.pool.Query(ctx, `
		select p.id as article_id, p.article_number, p.name, k.quantity, p.price_ore, p.deleted_at
		from article_parts k join articles p on p.id = k.part_id
		where k.article_id = $1 order by p.article_number, p.id`, articleID)
	if err != nil {
		return nil, err
	}
	parts, err := pgx.CollectRows(rows, pgx.RowToStructByName[Part])
	if err != nil {
		return nil, err
	}
	for i := range parts {
		parts[i].Stock = []StockLevel{}
		if parts[i].DeletedAt != nil {
			continue
		}
		if parts[i].Stock, err = s.Stock(ctx, parts[i].ArticleID); err != nil {
			return nil, err
		}
	}
	return parts, nil
}

// KitRef is a kit that an article is part of.
type KitRef struct {
	ArticleID     int64      `json:"article_id" db:"article_id"`
	ArticleNumber string     `json:"article_number" db:"article_number"`
	Name          string     `json:"name" db:"name"`
	DeletedAt     *time.Time `json:"deleted_at" db:"deleted_at"`
}

// PartOf lists the kits that the article is part of, deleted ones too.
func (s *Store) PartOf(ctx context.Context, articleID int64) ([]KitRef, error) {
	rows, err := s.pool.Query(ctx, `
		select a.id as article_id, a.article_number, a.name, a.deleted_at
		from article_parts k join articles a on a.id = k.article_id
		where k.part_id = $1 order by a.article_number, a.id`, articleID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[KitRef])
}

// SetParts makes the article a kit of the parts, or an ordinary article if there are none.
func (s *Store) SetParts(ctx context.Context, articleID int64, parts []PartInput) error {
	if len(parts) > maxParts {
		return ErrInvalid
	}
	// changeStock locks the article and lockArticles the parts, so that none of
	// them can get stock, get parts or be deleted before this is done.
	return s.changeStock(ctx, articleID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from article_parts where article_id = $1`, articleID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update articles set updated_at = now() where id = $1`, articleID); err != nil {
			return err
		}
		if len(parts) == 0 {
			return nil
		}
		ids := make([]int64, len(parts))
		for i, p := range parts {
			ids[i] = p.ArticleID
		}
		if err := lockArticles(ctx, tx, ids); err != nil {
			return err
		}
		var hasStock, nested bool
		if err := tx.QueryRow(ctx, `
			select exists (select from stock where article_id = $1 and quantity > 0),
			       exists (select from article_parts where part_id = $1 or article_id = any($2))`,
			articleID, ids).Scan(&hasStock, &nested); err != nil {
			return err
		}
		if hasStock {
			return ErrHasStock
		}
		if nested {
			return ErrNestedKit
		}
		for _, p := range parts {
			if _, err := tx.Exec(ctx, `insert into article_parts (article_id, part_id, quantity) values ($1, $2, $3)`,
				articleID, p.ArticleID, p.Quantity); err != nil {
				return err
			}
		}
		return nil
	})
}

// lockArticles locks the articles' rows, always in the same order. It returns
// ErrNotFound if one of them is missing or deleted.
func lockArticles(ctx context.Context, tx pgx.Tx, ids []int64) error {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	rows, err := tx.Query(ctx, `select id from articles where id = any($1) and deleted_at is null order by id for update`, ids)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if len(found) != len(ids) {
		return ErrNotFound
	}
	return nil
}

// Pick says where parts for a kit are taken from.
type Pick struct {
	ArticleID  int64 `json:"article_id"`
	LocationID int64 `json:"location_id"`
	Quantity   int32 `json:"quantity"`
}

// SellKit takes out the parts of quantity kits. The picks must add up to exactly
// those parts. The sale is recorded at price for one kit, or at the kit's price
// if price is nil.
func (s *Store) SellKit(ctx context.Context, userID, articleID int64, quantity int32, price *int64, reason string, picks []Pick) error {
	if quantity <= 0 {
		return ErrInvalid
	}
	return s.changeStock(ctx, articleID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select part_id as article_id, quantity from article_parts where article_id = $1`, articleID)
		if err != nil {
			return err
		}
		parts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PartInput])
		if err != nil {
			return err
		}
		if len(parts) == 0 {
			return ErrWrongPicks // it was a kit when the picks were made
		}
		missing := map[int64]int64{}
		ids := make([]int64, len(parts))
		for i, p := range parts {
			missing[p.ArticleID] = int64(p.Quantity) * int64(quantity)
			ids[i] = p.ArticleID
		}
		for _, p := range picks {
			if p.Quantity <= 0 {
				return ErrInvalid
			}
			missing[p.ArticleID] -= int64(p.Quantity)
		}
		for _, n := range missing {
			if n != 0 {
				return ErrWrongPicks
			}
		}
		if err := lockArticles(ctx, tx, ids); err != nil {
			return err
		}

		var kitID int64
		if err := tx.QueryRow(ctx, `
			insert into stock_movements (kind, user_id, article_id, delta, quantity_after, reason, outcome, price_ore, purchase_price_ore)
			select 'adjust', $2, a.id, -$3::integer, 0, $4, 'sold', coalesce($5, a.price_ore), `+purchasePrice+`
			from articles a where a.id = $1 returning id`,
			articleID, userID, quantity, trimReason(reason), price).Scan(&kitID); err != nil {
			return err
		}
		sold := Sold
		for _, p := range picks {
			if err := applyDelta(ctx, tx, userID, p.ArticleID, p.LocationID, -p.Quantity,
				change{kind: "adjust", reason: reason, outcome: &sold, kitMovement: &kitID}); err != nil {
				return err
			}
		}
		// How many more the parts are enough for.
		_, err = tx.Exec(ctx, `
			update stock_movements m set quantity_after = least(`+totalQuantity+`, $2)
			from articles a where m.id = $1 and a.id = m.article_id`, kitID, math.MaxInt32)
		return err
	})
}

// KitPart is one line of what a kit is made of, for the export.
type KitPart struct {
	KitID         int64  `db:"kit_id"`
	ArticleNumber string `db:"article_number"`
	Quantity      int32  `db:"quantity"`
}
