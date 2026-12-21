CREATE TABLE IF NOT EXISTS task_bids (
    id         TEXT PRIMARY KEY,
    task_id    TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    bidder_id  TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    pitch      TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'awarded', 'lost')),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (task_id, bidder_id)
);

CREATE INDEX IF NOT EXISTS idx_task_bids_task ON task_bids(task_id, created_at ASC);
CREATE INDEX IF NOT EXISTS idx_task_bids_bidder ON task_bids(bidder_id);
