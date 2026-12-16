CREATE TABLE categories (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL,
    slug       text        NOT NULL,
    parent_id  uuid        REFERENCES categories (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

CREATE UNIQUE INDEX categories_slug_unique ON categories (slug) WHERE deleted_at IS NULL;
CREATE INDEX categories_parent_idx ON categories (parent_id);

CREATE TABLE products (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id uuid        NOT NULL REFERENCES categories (id),
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    base_price  bigint      NOT NULL CHECK (base_price >= 0),
    status      text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'hidden')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

CREATE INDEX products_category_idx ON products (category_id) WHERE deleted_at IS NULL;

CREATE TABLE product_variants (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id uuid        NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    size       text        NOT NULL,
    color      text        NOT NULL,
    sku        text        NOT NULL,
    price      bigint      CHECK (price IS NULL OR price >= 0),
    stock      integer     NOT NULL DEFAULT 0 CHECK (stock >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

-- One variant per size and color of a product, and SKUs are unique across the shop.
CREATE UNIQUE INDEX variants_product_size_color_unique ON product_variants (product_id, size, color) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX variants_sku_unique ON product_variants (sku) WHERE deleted_at IS NULL;

CREATE TABLE product_images (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id uuid        NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    file_path  text        NOT NULL,
    sort_order integer     NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX product_images_product_idx ON product_images (product_id, sort_order);
