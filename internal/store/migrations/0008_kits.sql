-- What a kit is made of. An article with rows here is a kit. A kit has no stock of its own and is not part of another kit.
create table article_parts (
    article_id bigint not null references articles (id),
    part_id bigint not null references articles (id),
    quantity integer not null check (quantity > 0),
    primary key (article_id, part_id),
    check (article_id <> part_id)
);
create index article_parts_part_id_idx on article_parts (part_id);

-- A sold kit is one movement for the kit, without a location, and one for each place that parts were taken from.
-- The latter refer to the former, which has the price. The statistics count only the kit.
alter table stock_movements
    add column kit_movement_id bigint references stock_movements (id),
    alter column location_id drop not null,
    add constraint only_kits_lack_location check (location_id is not null or (outcome is not distinct from 'sold' and kit_movement_id is null));
create index stock_movements_kit_movement_id_idx on stock_movements (kit_movement_id) where kit_movement_id is not null;
