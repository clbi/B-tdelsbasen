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
// moment. Both are in article number order.
func (s *Store) Register(ctx context.Context) (articles []Article, stock []ArticleLocation, err error) {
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
		stock, err = pgx.CollectRows(rows, pgx.RowToStructByName[ArticleLocation])
		return err
	})
	return articles, stock, err
}
