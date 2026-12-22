CREATE INDEX idx_messages_parent_message_id ON messages(parent_message_id) WHERE parent_message_id IS NOT NULL;
CREATE INDEX idx_messages_quoted_message_id ON messages(quoted_message_id) WHERE quoted_message_id IS NOT NULL;
CREATE INDEX idx_pinned_messages_message_id ON pinned_messages(message_id);
CREATE INDEX idx_personal_followups_message_id ON personal_followups(message_id);
CREATE INDEX idx_event_delivery_attempts_event_id ON event_delivery_attempts(event_id);
CREATE INDEX idx_events_channel_id ON events(channel_id) WHERE channel_id IS NOT NULL;

CREATE FUNCTION clickclack_upload_ids(content text) RETURNS text[]
LANGUAGE plpgsql IMMUTABLE STRICT AS $$
DECLARE
  letter text;
  prefix text := '(?:^|[^[:alnum:]_./-])(?://[^/?#[:space:]<>]+)?/api/uploads';
BEGIN
  IF content !~ 'upl|&#|&percnt;|%[0-9a-fA-F]{2}' THEN
    RETURN ARRAY[]::text[];
  END IF;
  content := regexp_replace(content, '\\([[:punct:]])', '\1', 'g');
  content := replace(replace(content, '&period;', '.'), '&bsol;', '/');
  content := replace(replace(content, '&lowbar;', '_'), '&UnderBar;', '_');
  content := regexp_replace(replace(content, chr(92), '/'), '&sol;|&#0*47;|&#x0*2f;', '/', 'gi');
  content := regexp_replace(content, '&percnt;|&#0*37;|&#x0*25;', '%', 'gi');
  IF strpos(content, '&#') > 0 OR content ~ '%[0-9a-fA-F]{2}' THEN
    FOR letter IN SELECT regexp_split_to_table('abcdefghijklmnopqrstuvwxyz0123456789_.', '')
    LOOP
      content := regexp_replace(content, '&#0*' || ascii(letter) || ';|&#x0*' ||
        to_hex(ascii(letter)) || ';|%' || to_hex(ascii(letter)), letter, 'gi');
    END LOOP;
  END IF;
  IF strpos(content, './') > 0 THEN
    prefix := '';
  END IF;
  RETURN ARRAY(
    SELECT parts[1] FROM regexp_matches(content, prefix || '/(upl_[a-z0-9]{26})\.*(?=$|[^a-zA-Z0-9_./-])', 'g') AS link(parts)
  );
END;
$$;

CREATE FUNCTION lock_channel_upload_references() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  content text;
  linked_id text;
BEGIN
  IF TG_TABLE_NAME = 'users' THEN
    content := NEW.avatar_url;
  ELSIF TG_TABLE_NAME = 'channels' THEN
    content := NEW.external_url;
  ELSE
    content := NEW.body || ' ' || NEW.quoted_body_snapshot;
  END IF;

  FOR linked_id IN
    SELECT u.id FROM uploads u WHERE u.id = ANY(clickclack_upload_ids(content))
    ORDER BY u.id
  LOOP
    PERFORM id FROM uploads WHERE id = linked_id FOR KEY SHARE;
    IF NOT FOUND THEN
      RAISE EXCEPTION 'Referenced upload was concurrently removed' USING ERRCODE = '40001';
    END IF;
  END LOOP;
  RETURN NEW;
END;
$$;

CREATE TRIGGER lock_message_upload_references
BEFORE INSERT OR UPDATE OF body, quoted_body_snapshot ON messages
FOR EACH ROW WHEN (NEW.body ~ 'upl|&#|&percnt;|%[0-9a-fA-F]{2}' OR NEW.quoted_body_snapshot ~ 'upl|&#|&percnt;|%[0-9a-fA-F]{2}')
EXECUTE FUNCTION lock_channel_upload_references();

CREATE TRIGGER lock_avatar_upload_references
BEFORE INSERT OR UPDATE OF avatar_url ON users
FOR EACH ROW WHEN (NEW.avatar_url ~ 'upl|&#|&percnt;|%[0-9a-fA-F]{2}')
EXECUTE FUNCTION lock_channel_upload_references();

CREATE TRIGGER lock_external_upload_references
BEFORE INSERT OR UPDATE OF external_url ON channels
FOR EACH ROW WHEN (NEW.external_url ~ 'upl|&#|&percnt;|%[0-9a-fA-F]{2}')
EXECUTE FUNCTION lock_channel_upload_references();
