-- Product decision: access is granted per resource/action, not per record.
-- Business records, role assignments, permission codes and authorization audit are retained.
DO $$
DECLARE table_name TEXT;
BEGIN
 FOREACH table_name IN ARRAY ARRAY['categories','brands','tags','products','customers','customer_addresses','warehouses','orders'] LOOP
  EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I',table_name||'_record_access',table_name);
 END LOOP;
END $$;
DROP FUNCTION sync_record_access();
DROP TABLE record_assignments;
DROP TABLE record_access;
ALTER TABLE role_permissions DROP COLUMN data_scope;
-- Invalidate snapshots from every old policy history without rewriting grants.
UPDATE authorization_policy SET version=version+1,cache_epoch=gen_random_uuid() WHERE singleton;
