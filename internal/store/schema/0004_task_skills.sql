CREATE TABLE IF NOT EXISTS task_skills (
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    skill   TEXT NOT NULL,
    PRIMARY KEY (task_id, skill)
);

CREATE INDEX IF NOT EXISTS idx_task_skills_skill ON task_skills(skill);
