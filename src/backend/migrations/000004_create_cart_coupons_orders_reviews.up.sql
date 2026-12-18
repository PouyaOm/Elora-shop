CREATE TABLE carts (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE cart_items (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    cart_id    uuid        NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    variant_id uuid        NOT NULL REFERENCES product_variants (id),
    quantity   integer     NOT NULL CHECK (quantity > 0 AND quantity <= 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (cart_id, variant_id)
);

CREATE INDEX cart_items_variant_idx ON cart_items (variant_id);

CREATE TABLE coupons (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code           text        NOT NULL,
    discount_type  text        NOT NULL CHECK (discount_type IN ('percent', 'fixed')),
    discount_value bigint      NOT NULL CHECK (discount_value > 0),
    min_purchase   bigint      NOT NULL DEFAULT 0 CHECK (min_purchase >= 0),
    expires_at     timestamptz,
    usage_limit    integer     CHECK (usage_limit IS NULL OR usage_limit > 0),
    used_count     integer     NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    is_active      boolean     NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz,
    CHECK (discount_type <> 'percent' OR discount_value <= 100),
    CHECK (usage_limit IS NULL OR used_count <= usage_limit)
);

CREATE UNIQUE INDEX coupons_code_unique ON coupons (lower(code)) WHERE deleted_at IS NULL;

CREATE TABLE orders (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              uuid        NOT NULL REFERENCES users (id),
    coupon_id            uuid        REFERENCES coupons (id),
    coupon_code          text,
    status               text        NOT NULL DEFAULT 'pending'
                         CHECK (status IN ('pending', 'confirmed', 'shipped', 'delivered', 'cancelled')),
    subtotal             bigint      NOT NULL CHECK (subtotal >= 0),
    discount_amount      bigint      NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    total                bigint      NOT NULL CHECK (total >= 0),
    shipping_name        text        NOT NULL,
    shipping_phone       text        NOT NULL,
    shipping_city        text        NOT NULL,
    shipping_address     text        NOT NULL,
    shipping_postal_code text        NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    CHECK (total = subtotal - discount_amount)
);

CREATE INDEX orders_user_created_idx ON orders (user_id, created_at DESC);
CREATE INDEX orders_status_idx ON orders (status);
CREATE INDEX orders_created_idx ON orders (created_at);

-- Name, size, color, SKU and price are copied from the product at purchase time,
-- so later edits to the product never change an old order.
CREATE TABLE order_items (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id     uuid    NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id   uuid    NOT NULL REFERENCES products (id),
    variant_id   uuid    NOT NULL REFERENCES product_variants (id),
    product_name text    NOT NULL,
    size         text    NOT NULL,
    color        text    NOT NULL,
    sku          text    NOT NULL,
    unit_price   bigint  NOT NULL CHECK (unit_price >= 0),
    quantity     integer NOT NULL CHECK (quantity > 0),
    line_total   bigint  NOT NULL,
    CHECK (line_total = unit_price * quantity)
);

CREATE INDEX order_items_order_idx ON order_items (order_id);
CREATE INDEX order_items_product_idx ON order_items (product_id);
CREATE INDEX order_items_variant_idx ON order_items (variant_id);

CREATE TABLE reviews (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id),
    product_id uuid        NOT NULL REFERENCES products (id),
    rating     smallint    NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment    text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, product_id)
);

CREATE INDEX reviews_product_idx ON reviews (product_id, created_at DESC);

-- Faster product search by name (ILIKE '%text%') and storefront listing.
CREATE INDEX products_name_trgm_idx ON products USING gin (name gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX products_status_created_idx ON products (status, created_at DESC) WHERE deleted_at IS NULL;
