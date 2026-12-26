-- The article is kept as text, so that an inquiry outlives both the article and a restored backup.
create table inquiries (
    id bigint generated always as identity primary key,
    article_number text not null,
    article_name text not null,
    name text not null check (name <> '' and length(name) <= 100),
    contact text not null check (contact <> '' and length(contact) <= 200),
    message text not null check (length(message) <= 2000),
    status text not null default 'new' check (status in ('new', 'answered', 'closed')),
    created_at timestamptz not null default now(),
    closed_at timestamptz check ((closed_at is not null) = (status = 'closed')),
    mailed_at timestamptz
);
