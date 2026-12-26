-- One picture per article. In a table of its own, so that reading articles never reads pictures.
create table article_images (
    article_id bigint primary key references articles (id) on delete cascade,
    jpeg bytea not null check (octet_length(jpeg) between 1 and 500000),
    updated_at timestamptz not null default now()
);
-- A JPEG can't be compressed further.
alter table article_images alter column jpeg set storage external;
