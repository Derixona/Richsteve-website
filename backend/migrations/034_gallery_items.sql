-- Migration 034: admin-managed school gallery (audit RSA-013).
-- When this table is empty the site keeps showing its bundled images.
CREATE TABLE IF NOT EXISTS gallery_items (
    id          SERIAL       PRIMARY KEY,
    title       VARCHAR(150) NOT NULL,
    category    VARCHAR(80)  NOT NULL DEFAULT '',
    description TEXT         NOT NULL DEFAULT '',
    photo_path  VARCHAR(255) NOT NULL UNIQUE,
    created_by  VARCHAR(128) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
