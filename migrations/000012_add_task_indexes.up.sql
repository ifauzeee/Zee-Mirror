CREATE INDEX IF NOT EXISTS idx_tasks_created_at ON tasks(created_at);
CREATE INDEX IF NOT EXISTS idx_tasks_url_status ON tasks(url, status);

-- Foreign keys were not enforced before, so checkpoints of deleted tasks stayed behind.
DELETE FROM task_checkpoints WHERE task_id NOT IN (SELECT id FROM tasks);
