alter table one_time_tokens drop constraint one_time_tokens_kind_check;
alter table one_time_tokens add constraint one_time_tokens_kind_check check (kind in ('invite', 'registration', 'login', 'code', 'app_code'));

-- AI assistants that a member of staff has let into the register. Only hashes of the tokens are kept.
create table app_connections (
    id bigint generated always as identity primary key,
    user_id bigint not null references users (id) on delete cascade,
    app text not null,
    access_hash bytea not null unique,
    access_expires_at timestamptz not null,
    refresh_hash bytea not null unique,
    -- The one before, which only someone who has copied it would use again.
    old_refresh_hash bytea unique,
    created_at timestamptz not null default now(),
    renewed_at timestamptz not null default now(),
    expires_at timestamptz not null
);
create index app_connections_user_id_idx on app_connections (user_id);

-- An answer that an assistant has suggested. Staff send it themselves.
alter table inquiries add column reply_draft text not null default '' check (length(reply_draft) <= 5000);
