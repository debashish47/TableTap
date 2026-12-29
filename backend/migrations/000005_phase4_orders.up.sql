-- Phase 4 schema: orders, order items/option snapshots, status history, and per-restaurant order counters.
-- Money is stored exclusively as BIGINT minor units (paise for INR).
-- Idempotency is durably enforced by UNIQUE (customer_id, idempotency_key).

CREATE TABLE restaurant_order_counters (
    restaurant_id     UUID PRIMARY KEY REFERENCES restaurants(id) ON DELETE CASCADE,
    last_order_number BIGINT NOT NULL DEFAULT 1000
);

CREATE TABLE orders (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id        UUID NOT NULL REFERENCES restaurants(id) ON DELETE RESTRICT,
    table_session_id     UUID NOT NULL REFERENCES table_sessions(id) ON DELETE RESTRICT,
    customer_id          UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    order_number         BIGINT NOT NULL,
    status               VARCHAR(20) NOT NULL,
    currency             CHAR(3) NOT NULL DEFAULT 'INR',
    subtotal_minor       BIGINT NOT NULL,
    tax_minor            BIGINT NOT NULL,
    service_charge_minor BIGINT NOT NULL DEFAULT 0,
    discount_minor       BIGINT NOT NULL DEFAULT 0,
    total_minor          BIGINT NOT NULL,
    idempotency_key      VARCHAR(100) NOT NULL,
    special_instructions TEXT,
    rejection_reason     TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT orders_status_check CHECK (status IN ('PLACED', 'ACCEPTED', 'PREPARING', 'READY', 'SERVED', 'REJECTED', 'CANCELLED')),
    CONSTRAINT orders_amounts_non_negative CHECK (
        subtotal_minor >= 0 AND tax_minor >= 0 AND service_charge_minor >= 0 AND discount_minor >= 0 AND total_minor >= 0
    ),
    CONSTRAINT orders_restaurant_number_unique UNIQUE (restaurant_id, order_number),
    CONSTRAINT orders_customer_idempotency_unique UNIQUE (customer_id, idempotency_key)
);

CREATE INDEX idx_orders_restaurant_created_at ON orders (restaurant_id, created_at DESC);
CREATE INDEX idx_orders_session_created_at ON orders (table_session_id, created_at DESC);
CREATE INDEX idx_orders_customer_created_at ON orders (customer_id, created_at DESC);
CREATE INDEX idx_orders_status_created_at ON orders (status, created_at ASC);

CREATE TABLE order_items (
    id                        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id                  UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    menu_item_id              UUID REFERENCES menu_items(id) ON DELETE SET NULL,
    item_name_snapshot        VARCHAR(150) NOT NULL,
    quantity                  INTEGER NOT NULL,
    base_unit_price_minor     BIGINT NOT NULL,
    customization_total_minor BIGINT NOT NULL,
    final_unit_price_minor    BIGINT NOT NULL,
    line_total_minor          BIGINT NOT NULL,
    special_instructions      TEXT,
    CONSTRAINT order_items_quantity_positive CHECK (quantity > 0)
);

CREATE INDEX idx_order_items_order_id ON order_items (order_id);

CREATE TABLE order_item_options (
    id                         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_item_id              UUID NOT NULL REFERENCES order_items(id) ON DELETE CASCADE,
    option_id                  UUID REFERENCES customization_options(id) ON DELETE SET NULL,
    group_name_snapshot        VARCHAR(100) NOT NULL,
    option_name_snapshot       VARCHAR(100) NOT NULL,
    price_delta_minor_snapshot BIGINT NOT NULL
);

CREATE INDEX idx_order_item_options_item_id ON order_item_options (order_item_id);

CREATE TABLE order_status_history (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id               UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    from_status            VARCHAR(20),
    to_status              VARCHAR(20) NOT NULL,
    changed_by_staff_id    UUID REFERENCES staff_users(id) ON DELETE SET NULL,
    changed_by_customer_id UUID REFERENCES customers(id) ON DELETE SET NULL,
    reason                 TEXT,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_order_status_history_order_id ON order_status_history (order_id, created_at ASC);
