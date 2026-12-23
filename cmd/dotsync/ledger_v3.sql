-- Overrides can predate ownership, including on the first install.
CREATE TABLE overrides (
    path TEXT PRIMARY KEY NOT NULL,
    source_root TEXT NOT NULL,
    action TEXT NOT NULL CHECK(action IN ('ADOPT','REPLACE','DELETE')),
    fingerprint TEXT NOT NULL
);
-- Consume authorization in the same commit as the ownership change.
CREATE TRIGGER consume_write AFTER INSERT ON objects BEGIN
    DELETE FROM overrides WHERE path=NEW.path;
END;
CREATE TRIGGER consume_delete AFTER DELETE ON objects BEGIN
    DELETE FROM overrides WHERE path=OLD.path;
END;
PRAGMA user_version = 3;
