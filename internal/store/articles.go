package store

import (
	"context"
	"errors"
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
	// How many can be put together, if it is a kit.
	TotalQuantity  int64      `json:"total_quantity"`
	IsKit          bool       `json:"is_kit"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ImageUpdatedAt *time.Time `json:"image_updated_at"` // nil without a picture
	DeletedAt      *time.Time `json:"deleted_at"`       // nil while it is in use
}

const selectArticle = `
	select a.id, a.article_number, a.name, a.description, a.brand, a.fits,
	       a.price_ore, ` + purchasePrice + `, a.visible_on_web, a.updated_at,
	       ` + totalQuantity + ` as total_quantity, ` + isKit + `,
	       (select updated_at from article_images where article_id = a.id), a.deleted_at
	from articles a `

func scanArticle(row pgx.CollectableRow) (Article, error) {
	var a Article
	err := row.Scan(&a.ID, &a.ArticleNumber, &a.Name, &a.Description, &a.Brand, &a.Fits,
		&a.PriceOre, &a.PurchasePriceOre, &a.VisibleOnWeb, &a.UpdatedAt, &a.TotalQuantity, &a.IsKit, &a.ImageUpdatedAt, &a.DeletedAt)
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
		where id = $1 and deleted_at is null`,
		id, in.ArticleNumber, in.Name, in.Description, in.Brand, in.Fits, in.PriceOre, in.PurchasePriceOre, in.VisibleOnWeb)
	if err != nil {
		return Article{}, translate(err)
	}
	if tag.RowsAffected() == 0 {
		return Article{}, ErrNotFound
	}
	return s.Article(ctx, id)
}

// DeleteArticle takes the article out of the register and the catalogue. What was
// sold stays in the statistics, and RestoreArticle brings everything back. It
// returns ErrInKit if a kit that is in use needs the article.
func (s *Store) DeleteArticle(ctx context.Context, id int64) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		// The row stays locked, so that the article can't become part of a kit meanwhile.
		tag, err := tx.Exec(ctx, `update articles set deleted_at = coalesce(deleted_at, now()) where id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		var needed bool
		if err := tx.QueryRow(ctx, `
			select exists (select from article_parts k join articles a on a.id = k.article_id where k.part_id = $1 and a.deleted_at is null)`,
			id).Scan(&needed); err != nil {
			return err
		}
		if needed {
			return ErrInKit
		}
		return nil
	}))
}

// RestoreArticle also brings back the locations where the article was left. It
// returns ErrDuplicate if another article has got the number since, and
// ErrLocationTaken if another location has got the code.
func (s *Store) RestoreArticle(ctx context.Context, id int64) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update articles set deleted_at = null where id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		// Also those in use, so that their rows are locked and they can't be deleted meanwhile.
		_, err = tx.Exec(ctx, `
			update locations set deleted_at = null
			where id in (select location_id from stock where article_id = $1 and quantity > 0)`, id)
		if errors.Is(translate(err), ErrDuplicate) {
			return ErrLocationTaken
		}
		return err
	}))
}

// Article also finds one that is deleted, so that its history can be read.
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

// swedish puts å, ä and ö last, and doesn't separate upper and lower case.
const swedish = ` collate "sv-SE-x-icu"`

// sortColumns are the columns that staff can sort the list by. Ascending puts
// articles that are visible on the web first.
var sortColumns = map[string]string{
	"number":   `a.article_number`,
	"name":     `a.name` + swedish,
	"brand":    `nullif(a.brand, '')` + swedish,
	"quantity": `total_quantity`,
	"price":    `a.price_ore`,
	"web":      `(not a.visible_on_web)`,
}

// sortOrder reads a column name, with a minus in front for descending order.
// Articles without a value come last either way. An empty sort gives the fallback.
func sortOrder(sort, fallback string) (string, error) {
	if sort == "" {
		return fallback, nil
	}
	name, descending := strings.CutPrefix(sort, "-")
	column, ok := sortColumns[name]
	if !ok {
		return "", ErrInvalid
	}
	if descending {
		column += ` desc`
	}
	return column + ` nulls last, a.article_number, a.id`, nil
}

// SearchArticles returns articles that contain every word of query in any text
// field, in article number order unless sort says otherwise, see sortOrder.
// Deleted articles are left out.
func (s *Store) SearchArticles(ctx context.Context, query, sort string, limit, offset int) ([]Article, error) {
	return s.searchArticles(ctx, `a.deleted_at is null`, `a.article_number`, query, sort, limit, offset)
}

// SearchDeletedArticles does the same among the deleted ones, latest first.
func (s *Store) SearchDeletedArticles(ctx context.Context, query, sort string, limit, offset int) ([]Article, error) {
	return s.searchArticles(ctx, `a.deleted_at is not null`, `a.deleted_at desc, a.id`, query, sort, limit, offset)
}

func (s *Store) searchArticles(ctx context.Context, condition, fallback, query, sort string, limit, offset int) ([]Article, error) {
	order, err := sortOrder(sort, fallback)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, selectArticle+`
		where `+condition+` and `+matchesWords+`
		order by `+order+` limit $2 offset $3`, wordPatterns(query), limit, offset)
	if err != nil {
		return nil, translate(err)
	}
	articles, err := pgx.CollectRows(rows, scanArticle)
	return articles, translate(err)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
