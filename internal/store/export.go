package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ArticleLocation is the stock of one article at one location.
type ArticleLocation struct {
	ArticleID    int64  `db:"article_id"`
	LocationCode string `db:"location_code"`
	LocationName string `db:"location_name"`
	Quantity     int32  `db:"quantity"`
}

// Register returns every article and where each is in stock, as they are at one
// moment, and what the kits are made of. All are in article number order.
func (s *Store) Register(ctx context.Context) (articles []Article, stock []ArticleLocation, parts []KitPart, err error) {
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectArticle+`where a.deleted_at is null order by a.article_number`)
		if err != nil {
			return err
		}
		if articles, err = pgx.CollectRows(rows, scanArticle); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			select s.article_id, l.code as location_code, l.name as location_name, s.quantity
			from stock s join articles a on a.id = s.article_id join locations l on l.id = s.location_id
			where s.quantity > 0 and a.deleted_at is null order by a.article_number, l.code`)
		if err != nil {
			return err
		}
		if stock, err = pgx.CollectRows(rows, pgx.RowToStructByName[ArticleLocation]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			select k.article_id as kit_id, p.article_number, k.quantity
			from article_parts k join articles a on a.id = k.article_id join articles p on p.id = k.part_id
			where a.deleted_at is null order by a.article_number, p.article_number`)
		if err != nil {
			return err
		}
		parts, err = pgx.CollectRows(rows, pgx.RowToStructByName[KitPart])
		return err
	})
	return articles, stock, parts, err
}
