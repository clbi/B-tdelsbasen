-- A deleted location is kept, since the stock history refers to it. Null for those in use.
alter table locations add column deleted_at timestamptz;
-- The code of a deleted location can be used again.
alter table locations drop constraint locations_code_key;
create unique index locations_code_in_use_idx on locations (code) where deleted_at is null;
