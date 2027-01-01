-- name: CreateAccount :exec
INSERT INTO accounts (id, username, salt, password, created) VALUES (?, ?, ?, ?, ?);

-- name: AccountByName :one
SELECT * FROM accounts WHERE username = ?;

-- name: AccountByID :one
SELECT * FROM accounts WHERE id = ?;

-- name: ListAccounts :many
SELECT * FROM accounts ORDER BY username;

-- name: SetPassword :exec
UPDATE accounts SET salt = ?, password = ? WHERE id = ?;

-- name: DeleteAccount :exec
DELETE FROM accounts WHERE id = ?;
