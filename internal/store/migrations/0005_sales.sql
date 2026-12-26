-- What happened to parts that were taken out. Null for other changes, and from clients that don't ask.
-- The prices are for one part, as they were then, so that a later price change leaves the statistics alone.
alter table stock_movements
    add column outcome text check (outcome in ('sold', 'scrapped')),
    add column price_ore bigint check (price_ore >= 0),
    add column purchase_price_ore bigint check (purchase_price_ore >= 0),
    add constraint only_removals_have_outcome check (outcome is null or (kind = 'adjust' and delta < 0)),
    add constraint only_sales_have_price check (price_ore is null or outcome is not distinct from 'sold'),
    add constraint only_removals_have_purchase_price check (purchase_price_ore is null or outcome is not null);
create index stock_movements_outcome_idx on stock_movements (id desc) where outcome is not null;
