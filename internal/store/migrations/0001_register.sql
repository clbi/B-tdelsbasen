create table users (
    id bigint generated always as identity primary key,
    username text not null check (username = lower(username) and username <> ''),
    name text not null check (name <> ''),
    password_hash text not null,
    created_at timestamptz not null default now(),
    unique (username)
);

create table sessions (
    token_hash bytea primary key,
    user_id bigint not null references users (id) on delete cascade,
    expires_at timestamptz not null
);
create index sessions_user_id_idx on sessions (user_id);

create table articles (
    id bigint generated always as identity primary key,
    article_number text not null check (article_number <> ''),
    name text not null check (name <> ''),
    description text not null default '',
    brand text not null default '',
    fits text not null default '',
    price_ore bigint check (price_ore >= 0),
    purchase_price_ore bigint check (purchase_price_ore >= 0),
    visible_on_web boolean not null default false,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    unique (article_number),
    constraint visible_requires_price check (not visible_on_web or price_ore is not null)
);

create table locations (
    id bigint generated always as identity primary key,
    code text not null check (code <> ''),
    name text not null default '',
    unique (code)
);

create table stock (
    article_id bigint not null references articles (id),
    location_id bigint not null references locations (id),
    quantity integer not null check (quantity >= 0),
    primary key (article_id, location_id)
);
create index stock_location_id_idx on stock (location_id);

create table stock_movements (
    id bigint generated always as identity primary key,
    article_id bigint not null references articles (id),
    location_id bigint not null references locations (id),
    user_id bigint not null references users (id),
    kind text not null check (kind in ('adjust', 'count', 'move')),
    delta integer not null,
    quantity_after integer not null check (quantity_after >= 0),
    reason text not null default '',
    created_at timestamptz not null default now()
);
create index stock_movements_article_id_idx on stock_movements (article_id, id desc);
create index stock_movements_location_id_idx on stock_movements (location_id);
create index stock_movements_user_id_idx on stock_movements (user_id);
