-- Expand: preserve users.role as the primary role while multi-role runtime is planned.
CREATE TABLE user_roles (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_code TEXT NOT NULL REFERENCES roles(code) ON DELETE RESTRICT,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_code)
);
CREATE INDEX user_roles_role_code_idx ON user_roles(role_code);

-- Block legacy account writes during backfill/trigger installation to avoid gaps.
LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE;
INSERT INTO user_roles(user_id, role_code)
SELECT id, role FROM users
ON CONFLICT (user_id, role_code) DO NOTHING;

-- Capture all existing write paths, including admin CRUD, registration and seeder.
-- This is one-way compatibility: users.role remains authoritative at runtime.
CREATE FUNCTION sync_legacy_user_role() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF OLD.role IS NOT DISTINCT FROM NEW.role THEN
            RETURN NEW;
        END IF;
        DELETE FROM user_roles WHERE user_id = NEW.id AND role_code = OLD.role;
    END IF;
    INSERT INTO user_roles(user_id, role_code) VALUES (NEW.id, NEW.role)
    ON CONFLICT (user_id, role_code) DO NOTHING;
    RETURN NEW;
END;
$$;

CREATE TRIGGER users_sync_legacy_role
AFTER INSERT OR UPDATE OF role ON users
FOR EACH ROW EXECUTE FUNCTION sync_legacy_user_role();
