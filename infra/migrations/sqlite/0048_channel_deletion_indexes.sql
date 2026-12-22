CREATE INDEX idx_messages_parent_message_id ON messages(parent_message_id) WHERE parent_message_id IS NOT NULL;
CREATE INDEX idx_pinned_messages_message_id ON pinned_messages(message_id);
CREATE INDEX idx_personal_followups_message_id ON personal_followups(message_id);
CREATE INDEX idx_event_delivery_attempts_event_id ON event_delivery_attempts(event_id);
CREATE INDEX idx_events_channel_id ON events(channel_id) WHERE channel_id IS NOT NULL;
