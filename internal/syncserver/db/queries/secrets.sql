-- name: Secret :one
SELECT value FROM secrets WHERE name = ?;

-- name: CreateSecret :exec
INSERT INTO secrets (name, value) VALUES (?, ?) ON CONFLICT (name) DO NOTHING;
