CREATE TABLE secrets (
    name  TEXT PRIMARY KEY,
    value BLOB NOT NULL
);

CREATE TABLE accounts (
    id       TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE COLLATE NOCASE,
    salt     BLOB NOT NULL,
    password BLOB NOT NULL,
    created  INTEGER NOT NULL
);

CREATE TABLE sessions (
    id         TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    secret     BLOB NOT NULL,
    previous   BLOB NOT NULL,
    expires    INTEGER NOT NULL
);

CREATE INDEX sessions_account ON sessions (account_id);

CREATE TABLE vaults (
    issuer  TEXT NOT NULL,
    subject TEXT NOT NULL,
    version TEXT NOT NULL,
    sealed  BLOB NOT NULL,
    updated INTEGER NOT NULL,
    PRIMARY KEY (issuer, subject)
);
