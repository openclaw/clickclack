CREATE TABLE personal_followups (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  scope TEXT NOT NULL CHECK (scope IN ('message', 'thread')),
  created_at TEXT NOT NULL,
  PRIMARY KEY (user_id, message_id, scope)
);
