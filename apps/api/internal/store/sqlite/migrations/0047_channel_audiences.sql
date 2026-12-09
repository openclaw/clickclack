CREATE TABLE channel_audiences (
 channel_id TEXT PRIMARY KEY REFERENCES channels(id) ON DELETE CASCADE,
 restricted INTEGER NOT NULL DEFAULT 0 CHECK(restricted IN (0,1))
);
CREATE TABLE channel_members (
 channel_id TEXT NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
 workspace_id TEXT NOT NULL,
 user_id TEXT NOT NULL,
 PRIMARY KEY(channel_id,user_id),
 FOREIGN KEY(workspace_id,user_id) REFERENCES workspace_members(workspace_id,user_id) ON DELETE CASCADE
);
