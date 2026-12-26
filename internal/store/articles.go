package store

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type ArticleInput struct {
	ArticleNumber    string `json:"article_number"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Brand            string `json:"brand"`
	Fits             string `json:"fits"`
	PriceOre         *int64 `json:"price_ore"`
	PurchasePriceOre *int64 `json:"purchase_price_ore"`
	VisibleOnWeb     bool   `json:"visible_on_web"`
}

type Article struct {
	ID int64 `json:"id"`
	ArticleInput
	TotalQuantity  int64      `json:"total_quantity"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ImageUpdatedAt *time.Time `json:"image_updated_at"` // nil without a picture
}

const selectArticle = `
	select a.id, a.article_number, a.name, a.description, a.brand, a.fits,
	       a.price_ore, a.purchase_price_ore, a.visible_on_web, a.updated_at,
	       coalesce((select sum(quantity) from stock where article_id = a.id), 0)::bigint,
	       (select updated_at from article_images where article_id = a.id)
	from articles a `

func scanArticle(row pgx.CollectableRow) (Article, error) {
	var a Article
	err := row.Scan(&a.ID, &a.ArticleNumber, &a.Name, &a.Description, &a.Brand, &a.Fits,
		&a.PriceOre, &a.PurchasePriceOre, &a.VisibleOnWeb, &a.UpdatedAt, &a.TotalQuantity, &a.ImageUpdatedAt)
	return a, err
}

func (in *ArticleInput) trim() {
	in.ArticleNumber = strings.TrimSpace(in.ArticleNumber)
	in.Name = strings.TrimSpace(in.Name)
}

func (s *Store) CreateArticle(ctx context.Context, in ArticleInput) (Article, error) {
	in.trim()
	var id int64
	err := s.pool.QueryRow(ctx, `
		insert into articles (article_number, name, description, brand, fits, price_ore, purchase_price_ore, visible_on_web)
		values ($1, $2, $3, $4, $5, $6, $7, $8) returning id`,
		in.ArticleNumber, in.Name, in.Description, in.Brand, in.Fits, in.PriceOre, in.PurchasePriceOre, in.VisibleOnWeb).Scan(&id)
	if err != nil {
		return Article{}, translate(err)
	}
	return s.Article(ctx, id)
}

func (s *Store) UpdateArticle(ctx context.Context, id int64, in ArticleInput) (Article, error) {
	in.trim()
	tag, err := s.pool.Exec(ctx, `
		update articles set article_number = $2, name = $3, description = $4, brand = $5, fits = $6,
		       price_ore = $7, purchase_price_ore = $8, visible_on_web = $9, updated_at = now()
		where id = $1`,
		id, in.ArticleNumber, in.Name, in.Description, in.Brand, in.Fits, in.PriceOre, in.PurchasePriceOre, in.VisibleOnWeb)
	if err != nil {
		return Article{}, translate(err)
	}
	if tag.RowsAffected() == 0 {
		return Article{}, ErrNotFound
	}
	return s.Article(ctx, id)
}

func (s *Store) Article(ctx context.Context, id int64) (Article, error) {
	rows, err := s.pool.Query(ctx, selectArticle+`where a.id = $1`, id)
	if err != nil {
		return Article{}, err
	}
	a, err := pgx.CollectExactlyOneRow(rows, scanArticle)
	return a, translate(err)
}

// matchesWords is true for articles that contain every pattern in $1 in some text field.
const matchesWords = `concat_ws(' ', a.article_number, a.name, a.description, a.brand, a.fits) ilike all ($1::text[])`

func wordPatterns(query string) []string {
	patterns := []string{}
	for _, word := range strings.Fields(query) {
		patterns = append(patterns, "%"+likeEscaper.Replace(word)+"%")
	}
	return patterns
}

// SearchArticles returns articles that contain every word of query in any text
// field, in article number order.
func (s *Store) SearchArticles(ctx context.Context, query string, limit, offset int) ([]Article, error) {
	rows, err := s.pool.Query(ctx, selectArticle+`
		where `+matchesWords+`
		order by a.article_number limit $2 offset $3`, wordPatterns(query), limit, offset)
	if err != nil {
		return nil, translate(err)
	}
	articles, err := pgx.CollectRows(rows, scanArticle)
	return articles, translate(err)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
