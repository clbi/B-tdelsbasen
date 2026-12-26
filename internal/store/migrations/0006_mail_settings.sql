-- At most one row. Without checks on the other columns, since Postgres writes a row that fails one to its log.
create table mail_settings (
    only_one boolean primary key default true check (only_one),
    api_key text not null,
    sender text not null,
    recipient text not null
);
