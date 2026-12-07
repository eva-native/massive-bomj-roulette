-- +goose Up
ALTER TABLE games ADD COLUMN description text CHECK (char_length(description) <= 1000);
ALTER TABLE movies
    ADD COLUMN year integer CHECK (year BETWEEN 1888 AND 2100),
    ADD COLUMN rating_tenths integer CHECK (rating_tenths BETWEEN 10 AND 100);
ALTER TABLE users ADD COLUMN preferences jsonb NOT NULL DEFAULT '{}';
ALTER TABLE event_members ADD COLUMN display_name text CHECK (char_length(display_name) BETWEEN 1 AND 76);

ALTER TABLE activity
    ADD COLUMN target_user_id bigint REFERENCES users (id),
    ADD COLUMN outcome text CHECK (outcome IN ('completed', 'dropped', 'tech')),
    ADD COLUMN points_delta bigint;
CREATE INDEX activity_event_created_at_idx ON activity (event_id, created_at);

CREATE TABLE event_grants (
    event_id bigint NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    request_id text NOT NULL,
    actor_id bigint NOT NULL REFERENCES users (id),
    request jsonb NOT NULL,
    response jsonb NOT NULL,
    PRIMARY KEY (event_id, request_id)
);

-- +goose Down
DROP TABLE event_grants;
DROP INDEX activity_event_created_at_idx;
ALTER TABLE activity DROP COLUMN points_delta, DROP COLUMN outcome, DROP COLUMN target_user_id;
ALTER TABLE event_members DROP COLUMN display_name;
ALTER TABLE users DROP COLUMN preferences;
ALTER TABLE movies DROP COLUMN rating_tenths, DROP COLUMN year;
ALTER TABLE games DROP COLUMN description;
