-- Scope stays attached to a role's grant so action/scope cannot mix across roles.
ALTER TABLE role_permissions ADD COLUMN data_scope TEXT NOT NULL DEFAULT 'own'
    CHECK (data_scope IN ('own','shared','assigned','all'));
-- Preserve existing coarse-role behavior explicitly during compatibility rollout.
UPDATE role_permissions SET data_scope='all' WHERE permission_code IN ('read','profile','manage','admin');

CREATE TABLE record_access (
    resource_key TEXT NOT NULL CHECK (resource_key IN ('catalog.categories','catalog.brands','catalog.tags','catalog.products','catalog.customers','catalog.customer_addresses','catalog.warehouses','sales.orders')),
    record_id BIGINT NOT NULL CHECK (record_id>0),
    owner_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    shared BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY(resource_key,record_id)
);
CREATE INDEX record_access_owner_idx ON record_access(owner_user_id,resource_key,record_id);
CREATE INDEX record_access_shared_idx ON record_access(resource_key,record_id) WHERE shared;
CREATE TABLE record_assignments (
    resource_key TEXT NOT NULL,
    record_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY(resource_key,record_id,user_id),
    FOREIGN KEY(resource_key,record_id) REFERENCES record_access(resource_key,record_id) ON DELETE CASCADE
);
CREATE INDEX record_assignments_user_idx ON record_assignments(user_id,resource_key,record_id);

-- No invented ownership for old records. All-scope roles can review/backfill them;
-- narrow scopes see them only after deliberate ownership/sharing/assignment.
CREATE FUNCTION sync_record_access() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE resource TEXT := TG_ARGV[0];
BEGIN
    IF TG_OP='DELETE' THEN
        DELETE FROM record_access WHERE resource_key=resource AND record_id=OLD.id;
        RETURN OLD;
    END IF;
    INSERT INTO record_access(resource_key,record_id) VALUES(resource,NEW.id) ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;
DO $$
DECLARE table_name TEXT; resource TEXT;
BEGIN
    FOREACH table_name IN ARRAY ARRAY['categories','brands','tags','products','customers','customer_addresses','warehouses','orders'] LOOP
        resource := CASE WHEN table_name='orders' THEN 'sales.orders' ELSE 'catalog.'||table_name END;
        EXECUTE format('LOCK TABLE %I IN SHARE ROW EXCLUSIVE MODE',table_name);
        EXECUTE format('INSERT INTO record_access(resource_key,record_id) SELECT %L,id FROM %I ON CONFLICT DO NOTHING',resource,table_name);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION sync_record_access(%L)',table_name||'_record_access',table_name,resource);
    END LOOP;
END;
$$;

CREATE TABLE authorization_audit (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    resource_key TEXT NOT NULL,
    target_key TEXT NOT NULL,
    before_state JSONB NOT NULL,
    after_state JSONB NOT NULL,
    request_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX authorization_audit_target_idx ON authorization_audit(resource_key,target_key,id);
