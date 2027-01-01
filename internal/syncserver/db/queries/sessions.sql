-- name: CreateSession :exec
INSERT INTO sessions (id, account_id, secret, previous, expires) VALUES (?, ?, ?, ?, ?);

-- name: Session :one
SELECT * FROM sessions WHERE id = ?;

-- name: RotateSession :execrows
UPDATE sessions SET secret = sqlc.arg(next), previous = sqlc.arg(used), expires = sqlc.arg(expires)
WHERE id = sqlc.arg(id) AND secret = sqlc.arg(current);

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = ?;

-- name: DeleteAccountSessions :exec
DELETE FROM sessions WHERE account_id = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires < ?;
