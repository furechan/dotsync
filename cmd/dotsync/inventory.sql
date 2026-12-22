-- Ownership inventory, schema version 1.
PRAGMA user_version = 1;
CREATE TABLE objects (
    path TEXT PRIMARY KEY NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('file', 'directory')),
    source TEXT,
    digest TEXT,
    mode INTEGER,
    CHECK (
        (kind = 'directory' AND source IS NULL AND digest IS NULL AND mode IS NULL)
        OR
        (kind = 'file' AND source IS NOT NULL AND digest IS NOT NULL
         AND mode IS NOT NULL AND mode BETWEEN 0 AND 511)
    )
);
