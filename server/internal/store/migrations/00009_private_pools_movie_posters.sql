-- +goose Up
DROP INDEX games_special_key_idx;
CREATE INDEX games_pool_idx ON games (event_id, special_key) WHERE special_key IS NOT NULL;
ALTER TABLE movies ADD COLUMN poster_url text NOT NULL DEFAULT '';

-- +goose Down
-- Downgrade fails without discarding data if a pool contains multiple entries.
ALTER TABLE movies DROP COLUMN poster_url;
DROP INDEX games_pool_idx;
CREATE UNIQUE INDEX games_special_key_idx ON games (event_id, special_key) WHERE special_key IS NOT NULL;
