-- name: LockEvent :exec
-- Serializes writes to one event until the transaction ends.
SELECT pg_advisory_xact_lock($1);

-- name: GetEventState :one
SELECT state, version FROM event_states WHERE event_id = $1;

-- name: SaveEventState :exec
INSERT INTO event_states (event_id, state)
VALUES ($1, $2)
ON CONFLICT (event_id) DO UPDATE
SET state = EXCLUDED.state, version = event_states.version + 1, updated_at = now();

-- name: AddActivity :one
INSERT INTO activity (event_id, actor_id, kind, message, payload, target_user_id, outcome, points_delta)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListActivity :many
SELECT a.*, coalesce(u.name, '') AS actor_name
FROM activity a
LEFT JOIN users u ON u.id = a.actor_id
WHERE a.event_id = $1 AND (sqlc.narg(before_id)::bigint IS NULL OR a.id < sqlc.narg(before_id)::bigint)
ORDER BY a.id DESC
LIMIT $2;

-- name: CountActivity :one
SELECT count(*)
FROM unnest(sqlc.arg(range_starts)::timestamptz[]) WITH ORDINALITY AS day(start_at, idx)
JOIN activity ON event_id = $1
  AND created_at >= day.start_at
  AND created_at < (sqlc.arg(range_ends)::timestamptz[])[day.idx];

-- name: GetGrant :one
SELECT actor_id, request, response FROM event_grants WHERE event_id = $1 AND request_id = $2;

-- name: SaveGrant :exec
INSERT INTO event_grants (event_id, request_id, actor_id, request, response)
VALUES ($1, $2, $3, $4, $5);

-- name: ListGrants :many
SELECT actor_id, request, response FROM event_grants WHERE event_id = $1 ORDER BY request_id;

-- name: GetUsers :many
SELECT * FROM users WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: GetFrozen :one
SELECT frozen FROM event_states WHERE event_id = $1;

-- name: FreezeEvent :exec
UPDATE event_states SET frozen = $2 WHERE event_id = $1;

-- name: SetEventStatus :exec
UPDATE events SET status = $2, updated_at = now() WHERE id = $1;

-- name: ListActiveEvents :many
SELECT id, slug, rules_version FROM events WHERE status = 'active' ORDER BY id;

-- name: SetRulesVersion :exec
UPDATE events SET rules_version = $2 WHERE id = $1;

-- name: GetPlayTime :one
SELECT total_ms FROM play_times WHERE event_id = $1 AND playthrough_id = $2;

-- name: AddPlayTime :one
-- Adds time to the game's total (a saved session).
INSERT INTO play_times (event_id, playthrough_id, user_id, total_ms)
VALUES ($1, $2, $3, $4)
ON CONFLICT (event_id, playthrough_id) DO UPDATE
SET total_ms = play_times.total_ms + EXCLUDED.total_ms, updated_at = now()
RETURNING total_ms;

-- name: SetPlayTime :one
INSERT INTO play_times (event_id, playthrough_id, user_id, total_ms)
VALUES ($1, $2, $3, $4)
ON CONFLICT (event_id, playthrough_id) DO UPDATE
SET total_ms = EXCLUDED.total_ms, updated_at = now()
RETURNING total_ms;

-- name: PlayTimeTotals :many
-- Saved time per playthrough of the event, for the judge's queue.
SELECT playthrough_id, total_ms FROM play_times WHERE event_id = $1;
