-- name: Vault :one
SELECT version, sealed FROM vaults WHERE issuer = ? AND subject = ?;

-- name: CreateVault :execrows
INSERT INTO vaults (issuer, subject, version, sealed, updated) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (issuer, subject) DO NOTHING;

-- name: ReplaceVault :execrows
UPDATE vaults SET version = sqlc.arg(version), sealed = sqlc.arg(sealed), updated = sqlc.arg(updated)
WHERE issuer = sqlc.arg(issuer) AND subject = sqlc.arg(subject) AND version = sqlc.arg(expected);

-- name: DeleteVault :exec
DELETE FROM vaults WHERE issuer = ? AND subject = ?;
