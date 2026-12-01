-- Existing imported and rerun bindings have no observed caller.
ALTER TABLE perfeng_control.run_services
    ADD COLUMN caller_issuer perfeng_control.service_issuer,
    ADD COLUMN caller_id perfeng_control.service_subject,
    ADD CONSTRAINT run_services_named_caller CHECK (
        (caller_issuer IS NULL AND caller_id IS NULL)
        OR (caller_issuer IS NOT NULL AND caller_id IS NOT NULL
            AND caller_issuer = creator_issuer AND caller_id ~ '^client:.+'
            AND creator_kind = 'CI' AND owner_principal = 'perfeng:named-checkout')
    );
ALTER TABLE perfeng_control.service_access_audit
    ADD COLUMN caller_issuer perfeng_control.service_issuer,
    ADD COLUMN caller_id perfeng_control.service_subject,
    ADD CONSTRAINT service_access_audit_named_caller CHECK (
        (caller_issuer IS NULL AND caller_id IS NULL)
        OR (caller_issuer IS NOT NULL AND caller_id IS NOT NULL
            AND caller_issuer = actor_issuer AND caller_id ~ '^client:.+' AND operation = 'BIND_RUN')
    );

CREATE OR REPLACE FUNCTION perfeng_control.audit_service_binding() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    PERFORM pg_catalog.set_config('synchronous_commit', 'on', true);
    INSERT INTO perfeng_control.service_access_audit
        (operation, service_issuer, service_id, actor_issuer, actor_id, run_id, review_ref, caller_issuer, caller_id)
    VALUES ('BIND_RUN', NEW.service_issuer, NEW.service_id, NEW.creator_issuer, NEW.creator_id, NEW.run_id,
        NEW.review_ref, NEW.caller_issuer, NEW.caller_id);
    RETURN NEW;
END $$;

-- Fence the exact policy rows without giving the runtime UPDATE on policy.
CREATE FUNCTION perfeng_control.lock_named_checkout_authority(
    actor_issuer text, actor_id text, caller_id text, service_issuer text, service_id text
) RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp
SET lock_timeout = '5s' AS $$
BEGIN
    PERFORM 1 FROM perfeng_control.identity_enrollments e
        WHERE e.issuer = $1 AND e.actor_id = $2 AND e.actor_kind = 'CI' AND e.enabled FOR SHARE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    PERFORM 1 FROM perfeng_control.identity_delegations d
        WHERE d.issuer = $1 AND d.actor_id = $2 AND d.caller_id = $3 AND d.enabled FOR SHARE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    PERFORM 1 FROM perfeng_control.service_grants g
        WHERE g.service_issuer = $4 AND g.service_id = $5 AND g.actor_issuer = $1 AND g.actor_id = $2
            AND g.permission = 'run:create' AND g.enabled FOR SHARE;
    RETURN FOUND;
END $$;

-- Runtime may bind only its dedicated Kubernetes checkout Runs, and cannot
-- write either the general binding table or its append-only audit directly.
CREATE FUNCTION perfeng_control.bind_named_checkout(
    run_id text, idempotency_key text, actor_issuer text, actor_id text, caller_id text,
    service_issuer text, service_id text, review_ref text
) RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp
SET lock_timeout = '5s' AS $$
BEGIN
    IF NOT perfeng_control.lock_named_checkout_authority($3,$4,$5,$6,$7) THEN
        RETURN false;
    END IF;
    INSERT INTO perfeng_control.run_services
        (run_id, owner_principal, service_issuer, service_id, creator_issuer, creator_id, creator_kind,
            review_ref, caller_issuer, caller_id)
    SELECT r.run_id, r.principal, $6, $7, $3, $4, 'CI', $8, $3, $5
        FROM perfeng_control.runs r
        WHERE r.run_id = $1 AND r.principal = 'perfeng:named-checkout' AND r.execution_target = 'KUBERNETES'
            AND r.snapshot->'request'->>'testSuite' = 'checkout-api'
            AND EXISTS (SELECT 1 FROM perfeng_control.create_bindings b
                WHERE b.principal = r.principal AND b.idempotency_key = $2 AND b.run_id = r.run_id);
    RETURN FOUND;
END $$;

REVOKE ALL ON FUNCTION perfeng_control.lock_named_checkout_authority(text,text,text,text,text),
    perfeng_control.bind_named_checkout(text,text,text,text,text,text,text,text) FROM PUBLIC;
