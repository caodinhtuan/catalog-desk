-- Versions commit/rollback with policy changes; Redis eviction is never the revoke boundary.
ALTER TABLE users
    ADD COLUMN authorization_epoch UUID NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE users
    ADD COLUMN authorization_version BIGINT NOT NULL DEFAULT 1 CHECK (authorization_version > 0);
ALTER TABLE authorization_policy
    ADD COLUMN version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0);
-- A fresh schema/reset cannot reuse another deployment's cached grants.
ALTER TABLE authorization_policy
    ADD COLUMN cache_epoch UUID NOT NULL DEFAULT gen_random_uuid();

CREATE FUNCTION bump_user_authorization_version() RETURNS TRIGGER
    LANGUAGE plpgsql AS $$
BEGIN
 IF
TG_OP='UPDATE' AND (NEW.role,NEW.is_active,NEW.password_hash) IS DISTINCT FROM (OLD.role,OLD.is_active,OLD.password_hash) THEN
  NEW.authorization_version := OLD.authorization_version+1;
END IF;
RETURN NEW;
END $$;
CREATE TRIGGER users_authorization_version
    BEFORE UPDATE
    ON users
    FOR EACH ROW EXECUTE FUNCTION bump_user_authorization_version();

CREATE FUNCTION bump_user_roles_version() RETURNS TRIGGER
    LANGUAGE plpgsql AS $$
BEGIN
 IF
TG_OP IN ('DELETE','UPDATE') THEN
UPDATE users
SET authorization_version=authorization_version + 1
WHERE id = OLD.user_id;
END IF;
 IF
TG_OP IN ('INSERT','UPDATE') THEN
UPDATE users
SET authorization_version=authorization_version + 1
WHERE id = NEW.user_id;
END IF;
RETURN NULL;
END $$;
CREATE TRIGGER user_roles_authorization_version
    AFTER INSERT OR UPDATE OR DELETE ON user_roles FOR EACH ROW
EXECUTE FUNCTION bump_user_roles_version();
-- TRUNCATE is used by operational scripts too, so it must invalidate affected snapshots.
CREATE FUNCTION bump_all_user_authorization_versions() RETURNS TRIGGER
    LANGUAGE plpgsql AS $$
BEGIN
UPDATE users
SET authorization_version=authorization_version + 1
WHERE id IS NOT NULL;
RETURN NULL;
END $$;
CREATE TRIGGER user_roles_truncate_version
    AFTER TRUNCATE ON user_roles FOR EACH STATEMENT EXECUTE FUNCTION bump_all_user_authorization_versions();

CREATE FUNCTION bump_rbac_authorization_version() RETURNS TRIGGER
    LANGUAGE plpgsql AS $$
BEGIN
UPDATE authorization_policy
SET version=version + 1
WHERE singleton;
RETURN NULL;
END $$;
CREATE TRIGGER role_permissions_cache_version
    AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON role_permissions FOR EACH STATEMENT
EXECUTE FUNCTION bump_rbac_authorization_version();
CREATE TRIGGER roles_cache_version
    AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON roles FOR EACH STATEMENT
EXECUTE FUNCTION bump_rbac_authorization_version();
CREATE TRIGGER permissions_cache_version
    AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON permissions FOR EACH STATEMENT
EXECUTE FUNCTION bump_rbac_authorization_version();
CREATE TRIGGER resource_permissions_cache_version
    AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON resource_permissions FOR EACH STATEMENT
EXECUTE FUNCTION bump_rbac_authorization_version();
CREATE FUNCTION bump_policy_authorization_version() RETURNS TRIGGER
    LANGUAGE plpgsql AS $$
BEGIN
 IF
NEW.mode IS DISTINCT FROM OLD.mode THEN NEW.version := OLD.version+1;
END IF;
RETURN NEW;
END $$;
CREATE TRIGGER authorization_policy_mode_version
    BEFORE UPDATE
    ON authorization_policy
    FOR EACH ROW EXECUTE FUNCTION bump_policy_authorization_version();
