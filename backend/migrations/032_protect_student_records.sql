-- Migration 032: a deleted student row must not take the ledger with it (audit RSA-031).
--
-- The application soft-deletes students, so it never relied on these cascades. A
-- manual DELETE FROM students, however, would silently destroy that student's
-- payments and academic record. Those foreign keys become ON DELETE RESTRICT.
-- The parent-to-child link table keeps its CASCADE on purpose: it is a link, not a record.
--
-- Existing rows are not rewritten. NOT VALID then VALIDATE keeps the strong lock
-- short. Idempotent: only constraints still set to CASCADE are touched.
DO $$
DECLARE
    protected_table TEXT;
    fk RECORD;
BEGIN
    FOREACH protected_table IN ARRAY ARRAY['payments', 'results', 'result_remarks', 'promotion_history', 'student_attendance']
    LOOP
        FOR fk IN
            SELECT c.conname
            FROM pg_constraint c
            WHERE c.contype = 'f'
              AND c.conrelid = to_regclass(protected_table)
              AND c.confrelid = to_regclass('students')
              AND c.confdeltype = 'c'
        LOOP
            EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I', protected_table, fk.conname);
            EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE RESTRICT NOT VALID', protected_table, fk.conname);
            EXECUTE format('ALTER TABLE %I VALIDATE CONSTRAINT %I', protected_table, fk.conname);
        END LOOP;
    END LOOP;
END $$;
