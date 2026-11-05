CREATE TABLE cache_invalidation_outbox (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    resource TEXT NOT NULL CHECK (resource IN (
        'workspace_settings','categories','brands','tags','products',
        'customers','customer_addresses','warehouses'
    )),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE FUNCTION enqueue_business_cache_invalidation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    EXECUTE format('INSERT INTO %I.cache_invalidation_outbox(resource) VALUES ($1)', TG_TABLE_SCHEMA)
        USING TG_TABLE_NAME;
    RETURN NULL;
END;
$$;

DO $$
DECLARE tab TEXT;
BEGIN
    FOREACH tab IN ARRAY ARRAY['workspace_settings','categories','brands','tags','products',
                               'customers','customer_addresses','warehouses'] LOOP
        EXECUTE format('CREATE TRIGGER business_cache_invalidation
            AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON %I
            FOR EACH STATEMENT EXECUTE FUNCTION enqueue_business_cache_invalidation()', tab);
    END LOOP;
END;
$$;
