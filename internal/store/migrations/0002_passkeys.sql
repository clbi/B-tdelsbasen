alter table users drop column password_hash;
-- What passkeys call the user handle: identifies the user to their devices without revealing who it is.
alter table users add column passkey_handle uuid not null default gen_random_uuid() unique;

create table passkeys (
    credential_id bytea primary key,
    user_id bigint not null references users (id) on delete cascade,
    -- The domain the passkey was made for. It works nowhere else.
    domain text not null,
    credential jsonb not null,
    created_at timestamptz not null default now()
);
create index passkeys_user_id_idx on passkeys (user_id);

-- Short-lived secrets that work once. Only their hashes are kept.
create table one_time_tokens (
    token_hash bytea primary key,
    kind text not null check (kind in ('invite', 'registration', 'login', 'code')),
    user_id bigint references users (id) on delete cascade,
    data jsonb,
    expires_at timestamptz not null
);
create index one_time_tokens_user_id_idx on one_time_tokens (user_id);
create index one_time_tokens_expires_at_idx on one_time_tokens (expires_at);
