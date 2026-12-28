package store

import "context"

// MaxImageBytes is also a limit in the database. Pictures are in every backup, so they must stay small.
const MaxImageBytes = 500_000

func (s *Store) SetArticleImage(ctx context.Context, articleID int64, jpeg []byte) error {
	tag, err := s.pool.Exec(ctx, `
		insert into article_images (article_id, jpeg) select id, $2 from articles where id = $1 and deleted_at is null
		on conflict (article_id) do update set jpeg = excluded.jpeg, updated_at = now()`, articleID, jpeg)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return translate(err)
}

// DeleteArticleImage does nothing if there is no picture.
func (s *Store) DeleteArticleImage(ctx context.Context, articleID int64) error {
	_, err := s.pool.Exec(ctx, `delete from article_images where article_id = $1`, articleID)
	return err
}

func (s *Store) ArticleImage(ctx context.Context, articleID int64) (jpeg []byte, err error) {
	err = s.pool.QueryRow(ctx, `select jpeg from article_images where article_id = $1`, articleID).Scan(&jpeg)
	return jpeg, translate(err)
}
