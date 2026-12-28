package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// CatalogueArticle is what anyone may know about an article that is visible on
// the web. The purchase price, the locations and the quantity are left out on
// purpose.
type CatalogueArticle struct {
	ID             int64      `json:"id"`
	ArticleNumber  string     `json:"article_number"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	Brand          string     `json:"brand"`
	Fits           string     `json:"fits"`
	PriceOre       int64      `json:"price_ore"`
	InStock        bool       `json:"in_stock"`
	ImageUpdatedAt *time.Time `json:"image_updated_at"` // nil without a picture
}

const selectCatalogueArticle = `
	select a.id, a.article_number, a.name, a.description, a.brand, a.fits, a.price_ore,
	       exists (select from stock where article_id = a.id and quantity > 0),
	       (select updated_at from article_images where article_id = a.id)
	from articles a where a.visible_on_web and a.deleted_at is null `

func scanCatalogueArticle(row pgx.CollectableRow) (CatalogueArticle, error) {
	var a CatalogueArticle
	err := row.Scan(&a.ID, &a.ArticleNumber, &a.Name, &a.Description, &a.Brand, &a.Fits, &a.PriceOre, &a.InStock, &a.ImageUpdatedAt)
	return a, err
}

// SearchCatalogue finds visible articles the way SearchArticles does, in name order.
func (s *Store) SearchCatalogue(ctx context.Context, query string, limit, offset int) ([]CatalogueArticle, error) {
	rows, err := s.pool.Query(ctx, selectCatalogueArticle+`and `+matchesWords+`
		order by a.name, a.id limit $2 offset $3`, wordPatterns(query), limit, offset)
	if err != nil {
		return nil, translate(err)
	}
	articles, err := pgx.CollectRows(rows, scanCatalogueArticle)
	return articles, translate(err)
}

// CatalogueArticle does not find an article that is hidden or deleted.
func (s *Store) CatalogueArticle(ctx context.Context, id int64) (CatalogueArticle, error) {
	rows, err := s.pool.Query(ctx, selectCatalogueArticle+`and a.id = $1`, id)
	if err != nil {
		return CatalogueArticle{}, err
	}
	a, err := pgx.CollectExactlyOneRow(rows, scanCatalogueArticle)
	return a, translate(err)
}
