-- A deleted article is kept, since the statistics and the stock history refer to it. Null for those in use.
alter table articles add column deleted_at timestamptz;
-- The number of a deleted article can be used again.
alter table articles drop constraint articles_article_number_key;
create unique index articles_number_in_use_idx on articles (article_number) where deleted_at is null;
