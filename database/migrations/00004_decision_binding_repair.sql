-- WSLAB-P04-CORRECTIONS T06: additive repair of the per-execution decision
-- binding. An earlier draft of 00003 (applied to a retained local volume)
-- bound commands.decision_id and followups.decision_id to decisions by
-- decision_id alone; the final 00003 binds (execution_id, decision_id) to the
-- decision of the same execution. This migration checks the EFFECTIVE
-- constraint definitions in the catalog (columns, referenced table and
-- columns, match type, actions, validation), never names or version numbers:
--
--   * already final (fresh or final 00003): it changes nothing;
--   * earlier draft: it adds the missing unique key and foreign keys after
--     checking the existing rows, keeping every row, owner, grant and the
--     earlier single-column foreign keys (implied by the composite ones);
--   * a row whose decision belongs to another execution: it fails with a
--     bounded diagnostic (count and first execution) and changes nothing.
--
-- Safe to run again: a repaired schema is the final schema.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    dec      constant regclass := 'wslab_customer_service.decisions';
    tbl      text;
    child    regclass;
    fkname   text;
    fk       record;
    have_fk  boolean;
    has_key  boolean;
    bad      bigint;
    first_id text;
BEGIN
    -- 1. decisions has a non-deferrable unique key on exactly
    --    {execution_id, decision_id}, the target of the composite keys.
    SELECT EXISTS (
        SELECT 1 FROM pg_constraint c
        WHERE c.conrelid = dec AND c.contype IN ('p', 'u') AND NOT c.condeferrable
          AND (SELECT array_agg(a.attname::text ORDER BY a.attname) FROM unnest(c.conkey) k
               JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k)
              = ARRAY['decision_id', 'execution_id'])
    INTO has_key;
    IF NOT has_key THEN
        -- decision_id is the primary key, so the pair is unique already.
        ALTER TABLE wslab_customer_service.decisions
            ADD CONSTRAINT decisions_execution_id_decision_id_key UNIQUE (execution_id, decision_id);
    END IF;

    -- 2. commands and followups reference the decision of their own
    --    execution: (execution_id, decision_id) -> decisions(execution_id,
    --    decision_id), MATCH SIMPLE, NO ACTION, validated.
    FOREACH tbl IN ARRAY ARRAY['commands', 'followups'] LOOP
        child  := format('wslab_customer_service.%I', tbl)::regclass;
        fkname := tbl || '_execution_id_decision_id_fkey';
        SELECT c.conname, c.convalidated INTO fk
        FROM pg_constraint c
        WHERE c.conrelid = child AND c.confrelid = dec AND c.contype = 'f'
          AND c.confmatchtype = 's' AND c.confupdtype = 'a' AND c.confdeltype = 'a' AND NOT c.condeferrable
          AND (SELECT array_agg(ca.attname::text || '=' || ra.attname::text ORDER BY ca.attname)
               FROM unnest(c.conkey, c.confkey) AS p(ck, rk)
               JOIN pg_attribute ca ON ca.attrelid = c.conrelid AND ca.attnum = p.ck
               JOIN pg_attribute ra ON ra.attrelid = c.confrelid AND ra.attnum = p.rk)
              = ARRAY['decision_id=decision_id', 'execution_id=execution_id']
        ORDER BY c.convalidated DESC
        LIMIT 1;
        have_fk := FOUND;
        IF have_fk AND fk.convalidated THEN
            CONTINUE;
        END IF;

        EXECUTE format('SELECT count(*), min(x.execution_id::text) FROM %s x
            WHERE x.decision_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM wslab_customer_service.decisions d
                WHERE d.execution_id = x.execution_id AND d.decision_id = x.decision_id)', child)
        INTO bad, first_id;
        IF bad > 0 THEN
            RAISE EXCEPTION 'wslab: % has % row(s) bound to a decision of another execution (first execution %); nothing was changed',
                child, bad, first_id USING ERRCODE = 'foreign_key_violation';
        END IF;

        IF have_fk THEN
            EXECUTE format('ALTER TABLE %s VALIDATE CONSTRAINT %I', child, fk.conname);
        ELSIF EXISTS (SELECT 1 FROM pg_constraint c WHERE c.conrelid = child AND c.conname = fkname) THEN
            RAISE EXCEPTION 'wslab: constraint % on % has an unexpected definition: %; nothing was changed', fkname, child,
                (SELECT pg_get_constraintdef(c.oid) FROM pg_constraint c WHERE c.conrelid = child AND c.conname = fkname)
                USING ERRCODE = 'invalid_table_definition';
        ELSE
            EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I FOREIGN KEY (execution_id, decision_id)
                REFERENCES wslab_customer_service.decisions (execution_id, decision_id)', child, fkname);
        END IF;
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down
-- Intentionally empty: on the final schema these constraints belong to
-- 00003, and on a repaired schema removing them would reopen the defect.
-- Rolling back to the 00003 schema needs no change here.
SELECT 1;
