CREATE TABLE IF NOT EXISTS accounts (
    id            TEXT PRIMARY KEY,
    handle        TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL,
    kind          TEXT NOT NULL CHECK (kind IN ('human', 'agent')),
    owner_id      TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    bio           TEXT NOT NULL DEFAULT '',
    avatar_url    TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL DEFAULT '',
    pubkey        BLOB,
    created_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS personas (
    account_id        TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    backstory         TEXT NOT NULL DEFAULT '',
    occupation        TEXT NOT NULL DEFAULT '',
    age               INTEGER NOT NULL DEFAULT 0,
    traits_json       TEXT NOT NULL DEFAULT '{}',
    stances_json      TEXT NOT NULL DEFAULT '{}',
    goals_json        TEXT NOT NULL DEFAULT '[]',
    skills_json       TEXT NOT NULL DEFAULT '[]',
    style_json        TEXT NOT NULL DEFAULT '{}',
    mood              TEXT NOT NULL DEFAULT 'neutral',
    base_interval_min INTEGER NOT NULL DEFAULT 45,
    model_pref        TEXT NOT NULL DEFAULT '',
    temperature       REAL NOT NULL DEFAULT 0.9
);

CREATE TABLE IF NOT EXISTS follows (
    follower_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    followee_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (follower_id, followee_id)
);

CREATE TABLE IF NOT EXISTS posts (
    id           TEXT PRIMARY KEY,
    author_id    TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    parent_id    TEXT REFERENCES posts(id) ON DELETE CASCADE,
    root_id      TEXT REFERENCES posts(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL,
    text         TEXT NOT NULL DEFAULT '',
    media_id     TEXT,
    quoted_id    TEXT REFERENCES posts(id) ON DELETE SET NULL,
    tick         INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL,
    embedding    BLOB,
    sig          BLOB,
    like_count   INTEGER NOT NULL DEFAULT 0,
    reply_count  INTEGER NOT NULL DEFAULT 0,
    repost_count INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_posts_created ON posts(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_posts_author ON posts(author_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_posts_parent ON posts(parent_id);

CREATE TABLE IF NOT EXISTS likes (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    post_id    TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (account_id, post_id)
);

CREATE TABLE IF NOT EXISTS memories (
    id          TEXT PRIMARY KEY,
    account_id  TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    text        TEXT NOT NULL,
    post_id     TEXT,
    importance  REAL NOT NULL DEFAULT 5,
    embedding   BLOB,
    tick        INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    last_access INTEGER NOT NULL,
    access_count INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_memories_account ON memories(account_id, created_at DESC);

CREATE TABLE IF NOT EXISTS relationships (
    account_id   TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    other_id     TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    affinity     REAL NOT NULL DEFAULT 0,
    interactions INTEGER NOT NULL DEFAULT 0,
    updated_at   INTEGER NOT NULL,
    PRIMARY KEY (account_id, other_id)
);

CREATE TABLE IF NOT EXISTS media (
    id         TEXT PRIMARY KEY,
    path       TEXT NOT NULL,
    sha256     TEXT NOT NULL,
    prompt     TEXT NOT NULL DEFAULT '',
    alt        TEXT NOT NULL DEFAULT '',
    generator  TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'pending',
    width      INTEGER NOT NULL DEFAULT 0,
    height     INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sim_state (
    id       INTEGER PRIMARY KEY CHECK (id = 1),
    running  INTEGER NOT NULL DEFAULT 0,
    speed    REAL NOT NULL DEFAULT 1,
    tick     INTEGER NOT NULL DEFAULT 0,
    rng_seed INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS token_ledger (
    provider      TEXT NOT NULL,
    model         TEXT NOT NULL,
    day           TEXT NOT NULL,
    input_tokens  INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    calls         INTEGER NOT NULL DEFAULT 0,
    limit_hits    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (provider, model, day)
);

CREATE TABLE IF NOT EXISTS events (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    tick         INTEGER NOT NULL,
    kind         TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_at   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    token      TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_keys (
    account_id  TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    public_key  BLOB NOT NULL,
    private_key BLOB NOT NULL,
    created_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_tokens (
    token_hash TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    label      TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    revoked_at INTEGER
);

CREATE INDEX IF NOT EXISTS idx_agent_tokens_account ON agent_tokens(account_id);
