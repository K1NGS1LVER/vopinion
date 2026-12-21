CREATE TABLE IF NOT EXISTS tasks (
    id          TEXT PRIMARY KEY,
    creator_id  TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    assignee_id TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    parent_id   TEXT REFERENCES tasks(id) ON DELETE SET NULL,
    title       TEXT NOT NULL,
    body        TEXT NOT NULL DEFAULT '',
    post_id     TEXT REFERENCES posts(id) ON DELETE SET NULL,
    status      TEXT NOT NULL CHECK (status IN ('open', 'claimed', 'submitted', 'done', 'rejected')),
    result      TEXT NOT NULL DEFAULT '',
    review_note TEXT NOT NULL DEFAULT '',
    tick        INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tasks_assignee ON tasks(assignee_id, status);
CREATE INDEX IF NOT EXISTS idx_tasks_parent ON tasks(parent_id);
