-- Phase 3 schema: restaurant-scoped menu categories, menu items, customization groups, and options.
-- All monetary amounts are stored as BIGINT minor units (e.g., paise for INR). Never use FLOAT/DOUBLE.

CREATE TABLE menu_categories (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    name          VARCHAR(100) NOT NULL,
    display_order INTEGER NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT menu_categories_restaurant_name_unique UNIQUE (restaurant_id, name)
);

CREATE INDEX idx_menu_categories_restaurant_order ON menu_categories (restaurant_id, display_order);

CREATE TABLE menu_items (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id    UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    category_id      UUID NOT NULL REFERENCES menu_categories(id) ON DELETE RESTRICT,
    name             VARCHAR(150) NOT NULL,
    description      TEXT,
    base_price_minor BIGINT NOT NULL,
    currency         CHAR(3) NOT NULL DEFAULT 'INR',
    image_url        TEXT,
    is_available     BOOLEAN NOT NULL DEFAULT TRUE,
    display_order    INTEGER NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    archived_at      TIMESTAMPTZ,
    CONSTRAINT menu_items_price_non_negative CHECK (base_price_minor >= 0)
);

CREATE INDEX idx_menu_items_restaurant_cat_avail_order
    ON menu_items (restaurant_id, category_id, is_available, display_order);

CREATE TABLE customization_groups (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id  UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    menu_item_id   UUID NOT NULL REFERENCES menu_items(id) ON DELETE CASCADE,
    name           VARCHAR(100) NOT NULL,
    selection_type VARCHAR(10) NOT NULL,
    min_select     SMALLINT NOT NULL DEFAULT 0,
    max_select     SMALLINT NOT NULL,
    is_required    BOOLEAN NOT NULL DEFAULT FALSE,
    display_order  INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT customization_groups_type_check CHECK (selection_type IN ('SINGLE', 'MULTIPLE')),
    CONSTRAINT customization_groups_bounds_check CHECK (min_select >= 0 AND max_select >= min_select AND max_select >= 1),
    CONSTRAINT customization_groups_single_check CHECK (selection_type <> 'SINGLE' OR max_select = 1),
    CONSTRAINT customization_groups_required_check CHECK (is_required = (min_select > 0))
);

CREATE INDEX idx_customization_groups_item_order ON customization_groups (menu_item_id, display_order);

CREATE TABLE customization_options (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    group_id          UUID NOT NULL REFERENCES customization_groups(id) ON DELETE CASCADE,
    name              VARCHAR(100) NOT NULL,
    price_delta_minor BIGINT NOT NULL DEFAULT 0,
    is_available      BOOLEAN NOT NULL DEFAULT TRUE,
    display_order     INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT customization_options_price_non_negative CHECK (price_delta_minor >= 0)
);

CREATE INDEX idx_customization_options_group_order ON customization_options (group_id, display_order);
