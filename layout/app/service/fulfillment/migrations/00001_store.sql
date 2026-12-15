-- +goose Up
-- 门店主数据（ADR-0048）：fulfillment 是门店与营业状态的唯一权威。
-- 营业状态用 PG enum 收口，值只增不改（铁律 8）。
CREATE TYPE store_business_status AS ENUM ('open', 'resting', 'paused', 'closed');

CREATE TABLE stores (
    store_id           text PRIMARY KEY,
    city_id            text NOT NULL,
    name               text NOT NULL,
    status             store_business_status NOT NULL DEFAULT 'closed',
    status_reason      text NOT NULL DEFAULT '',
    expected_resume_at timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX stores_city_idx ON stores (city_id);

-- +goose Down
DROP TABLE stores;
DROP TYPE store_business_status;
