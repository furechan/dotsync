-- Apply after ledger_v1.sql on new homes or directly to version 1.
-- NULL marks a legacy file that has not been verified since migration.
ALTER TABLE objects ADD COLUMN content BLOB;
CREATE TABLE installation (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    source_root TEXT NOT NULL,
    tags TEXT NOT NULL,
    installed_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
PRAGMA user_version = 2;
