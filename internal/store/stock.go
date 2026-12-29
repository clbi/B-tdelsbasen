package store

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type LocationInput struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type Location struct {
	ID       int64  `json:"id" db:"id"`
	Code     string `json:"code" db:"code"`
	Name     string `json:"name" db:"name"`
	Quantity int64  `json:"quantity" db:"quantity"` // how many parts are there
}

// locationQuantity leaves out what deleted articles had left.
const locationQuantity = `(select coalesce(sum(s.quantity), 0) from stock s join articles a on a.id = s.article_id
	where s.location_id = locations.id and a.deleted_at is null)::bigint`

const locationColumns = `id, code, name, ` + locationQuantity + ` as quantity`

// CreateLocation brings back a deleted location with the same code, if there is one.
func (s *Store) CreateLocation(ctx context.Context, in LocationInput) (Location, error) {
	var l Location
	err := s.tx(ctx, func(tx pgx.Tx) (err error) {
		l, err = createLocation(ctx, tx, in)
		return err
	})
	return l, translate(err)
}

func createLocation(ctx context.Context, tx pgx.Tx, in LocationInput) (Location, error) {
	code, name := strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	rows, err := tx.Query(ctx, `
		update locations set deleted_at = null, name = $2
		where id = (select id from locations where code = $1 and deleted_at is not null order by deleted_at desc, id desc limit 1)
		returning `+locationColumns, code, name)
	if err != nil {
		return Location{}, err
	}
	l, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Location])
	if !errors.Is(err, pgx.ErrNoRows) {
		return l, err
	}
	rows, err = tx.Query(ctx, `insert into locations (code, name) values ($1, $2) returning `+locationColumns, code, name)
	if err != nil {
		return Location{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Location])
}

func (s *Store) UpdateLocation(ctx context.Context, id int64, in LocationInput) (Location, error) {
	rows, err := s.pool.Query(ctx, `update locations set code = $2, name = $3 where id = $1 and deleted_at is null returning `+locationColumns,
		id, strings.TrimSpace(in.Code), strings.TrimSpace(in.Name))
	if err != nil {
		return Location{}, translate(err)
	}
	l, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Location])
	return l, translate(err)
}

// DeleteLocation returns ErrLocationNotEmpty if an article in use is there. What
// deleted articles had left doesn't count: RestoreArticle brings the location back.
func (s *Store) DeleteLocation(ctx context.Context, id int64) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		// The row stays locked, so that nothing can be put there meanwhile.
		tag, err := tx.Exec(ctx, `update locations set deleted_at = coalesce(deleted_at, now()) where id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		var quantity int64
		if err := tx.QueryRow(ctx, `select `+locationQuantity+` from locations where id = $1`, id).Scan(&quantity); err != nil {
			return err
		}
		if quantity > 0 {
			return ErrLocationNotEmpty
		}
		return nil
	}))
}

func (s *Store) Locations(ctx context.Context) ([]Location, error) {
	rows, err := s.pool.Query(ctx, `select `+locationColumns+` from locations where deleted_at is null order by code`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Location])
}

type StockLevel struct {
	LocationID   int64  `json:"location_id" db:"location_id"`
	LocationCode string `json:"location_code" db:"location_code"`
	LocationName string `json:"location_name" db:"location_name"`
	Quantity     int32  `json:"quantity" db:"quantity"`
}

// Stock lists the locations where the article is in stock.
func (s *Store) Stock(ctx context.Context, articleID int64) ([]StockLevel, error) {
	rows, err := s.pool.Query(ctx, `
		select l.id as location_id, l.code as location_code, l.name as location_name, s.quantity
		from stock s join locations l on l.id = s.location_id
		where s.article_id = $1 and s.quantity > 0 order by l.code`, articleID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[StockLevel])
}

type Movement struct {
	ID            int64     `json:"id" db:"id"`
	Kind          string    `json:"kind" db:"kind"`
	LocationCode  string    `json:"location_code" db:"location_code"` // empty for a sold kit
	Delta         int32     `json:"delta" db:"delta"`
	QuantityAfter int32     `json:"quantity_after" db:"quantity_after"`
	Outcome       *string   `json:"outcome" db:"outcome"`       // Sold or Scrapped, or nil for other changes
	PriceOre      *int64    `json:"price_ore" db:"price_ore"`   // what one part was sold for
	KitNumber     *string   `json:"kit_number" db:"kit_number"` // the kit that the parts were sold in, or nil
	Reason        string    `json:"reason" db:"reason"`
	UserName      string    `json:"user_name" db:"user_name"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
}

// Movements returns the article's stock history, newest first.
func (s *Store) Movements(ctx context.Context, articleID int64, limit, offset int) ([]Movement, error) {
	rows, err := s.pool.Query(ctx, `
		select m.id, m.kind, coalesce(l.code, '') as location_code, m.delta, m.quantity_after, m.outcome, m.price_ore, m.reason, u.name as user_name, m.created_at,
		       (select a.article_number from stock_movements k join articles a on a.id = k.article_id where k.id = m.kit_movement_id) as kit_number
		from stock_movements m
		left join locations l on l.id = m.location_id
		join users u on u.id = m.user_id
		where m.article_id = $1 order by m.id desc limit $2 offset $3`, articleID, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Movement])
}

// AdjustStock changes the stock by delta, which is negative when parts are taken out.
func (s *Store) AdjustStock(ctx context.Context, userID, articleID, locationID int64, delta int32, reason string) error {
	if delta == 0 {
		return ErrInvalid
	}
	return s.changeOwnStock(ctx, articleID, func(tx pgx.Tx) error {
		return applyDelta(ctx, tx, userID, articleID, locationID, delta, change{kind: "adjust", reason: reason})
	})
}

// CountStock sets the stock to the quantity that was found. A count that
// confirms the stock is recorded too.
func (s *Store) CountStock(ctx context.Context, userID, articleID, locationID int64, quantity int32, reason string) error {
	if quantity < 0 {
		return ErrInvalid
	}
	return s.changeOwnStock(ctx, articleID, func(tx pgx.Tx) error {
		current, err := quantityAt(ctx, tx, articleID, locationID)
		if err != nil {
			return err
		}
		return applyDelta(ctx, tx, userID, articleID, locationID, quantity-current, change{kind: "count", reason: reason})
	})
}

func (s *Store) MoveStock(ctx context.Context, userID, articleID, fromID, toID int64, quantity int32, reason string) error {
	if quantity <= 0 || fromID == toID {
		return ErrInvalid
	}
	return s.changeOwnStock(ctx, articleID, func(tx pgx.Tx) error {
		if err := applyDelta(ctx, tx, userID, articleID, fromID, -quantity, change{kind: "move", reason: reason}); err != nil {
			return err
		}
		return applyDelta(ctx, tx, userID, articleID, toID, quantity, change{kind: "move", reason: reason})
	})
}

// changeStock runs fn while holding the article's row lock, so that changes to
// one article's stock happen one at a time. It does not find a deleted article.
func (s *Store) changeStock(ctx context.Context, articleID int64, fn func(pgx.Tx) error) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `select id from articles where id = $1 and deleted_at is null for update`, articleID).Scan(&id); err != nil {
			return err
		}
		return fn(tx)
	}))
}

// changeOwnStock is changeStock for articles that are not kits.
func (s *Store) changeOwnStock(ctx context.Context, articleID int64, fn func(pgx.Tx) error) error {
	return s.changeStock(ctx, articleID, func(tx pgx.Tx) error {
		var kit bool
		if err := tx.QueryRow(ctx, `select `+isKit+` from articles a where a.id = $1`, articleID).Scan(&kit); err != nil {
			return err
		}
		if kit {
			return ErrIsKit
		}
		return fn(tx)
	})
}

func quantityAt(ctx context.Context, tx pgx.Tx, articleID, locationID int64) (int32, error) {
	var quantity int32
	err := tx.QueryRow(ctx, `select quantity from stock where article_id = $1 and location_id = $2`, articleID, locationID).Scan(&quantity)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return quantity, err
}

// change says why the stock changes. The rest is only for parts that were sold or scrapped.
type change struct {
	kind, reason         string
	outcome              *string
	price, purchasePrice *int64
	kitMovement          *int64 // the sale of the kit that the parts were in
}

func applyDelta(ctx context.Context, tx pgx.Tx, userID, articleID, locationID int64, delta int32, c change) error {
	// Locked, so that the location can't be deleted meanwhile.
	var id int64
	if err := tx.QueryRow(ctx, `select id from locations where id = $1 and deleted_at is null for share`, locationID).Scan(&id); err != nil {
		return err
	}
	current, err := quantityAt(ctx, tx, articleID, locationID)
	if err != nil {
		return err
	}
	after := int64(current) + int64(delta)
	if after < 0 {
		return ErrInsufficientStock
	}
	if after > math.MaxInt32 {
		return ErrInvalid
	}
	if _, err := tx.Exec(ctx, `
		insert into stock (article_id, location_id, quantity) values ($1, $2, $3)
		on conflict (article_id, location_id) do update set quantity = excluded.quantity`,
		articleID, locationID, after); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		insert into stock_movements (kind, user_id, article_id, location_id, delta, quantity_after, reason, outcome, price_ore, purchase_price_ore, kit_movement_id)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		c.kind, userID, articleID, locationID, delta, after, trimReason(c.reason), c.outcome, c.price, c.purchasePrice, c.kitMovement)
	return err
}

func trimReason(reason string) string { return strings.TrimSpace(reason) }
