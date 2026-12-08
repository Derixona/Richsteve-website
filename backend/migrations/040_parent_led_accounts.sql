-- Parent-led access: preserve every existing student, payment and relationship.
-- Student records no longer require a real email address or login credentials.
-- Empty emails are permitted; nonempty emails remain unique case-insensitively.
ALTER TABLE parents DROP CONSTRAINT IF EXISTS parents_email_key;
ALTER TABLE students DROP CONSTRAINT IF EXISTS students_email_key;
CREATE UNIQUE INDEX IF NOT EXISTS parents_nonempty_email_unique ON parents (LOWER(email)) WHERE email <> '';
CREATE UNIQUE INDEX IF NOT EXISTS students_nonempty_email_unique ON students (LOWER(email)) WHERE email <> '';
ALTER TABLE parents ADD COLUMN IF NOT EXISTS phone_login VARCHAR(20) NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS parents_phone_login_unique ON parents(phone_login) WHERE phone_login <> '';
-- Do not guess when historical parents share a phone. Those keep email login
-- until the office resolves the duplicate. No existing login name is overwritten.
WITH normalized AS (
 SELECT id, CASE
 WHEN regexp_replace(phone_number, '[^0-9+]', '', 'g') ~ '^0[789][0-9]{9}$'
 THEN '+234' || SUBSTRING(regexp_replace(phone_number, '[^0-9+]', '', 'g') FROM 2)
 WHEN regexp_replace(phone_number, '[^0-9+]', '', 'g') ~ '^234[789][0-9]{9}$'
 THEN '+' || regexp_replace(phone_number, '[^0-9+]', '', 'g')
 WHEN regexp_replace(phone_number, '[^0-9+]', '', 'g') ~ '^\+[1-9][0-9]{7,14}$'
 THEN regexp_replace(phone_number, '[^0-9+]', '', 'g') ELSE '' END AS phone FROM parents
), unique_phones AS (SELECT phone FROM normalized WHERE phone <> '' GROUP BY phone HAVING COUNT(*) = 1)
UPDATE parents p SET phone_login = n.phone FROM normalized n JOIN unique_phones u ON u.phone = n.phone
WHERE p.id = n.id AND p.phone_login = '' AND NOT EXISTS (SELECT 1 FROM parents other WHERE other.phone_login = n.phone);
CREATE TABLE IF NOT EXISTS parent_email_verifications (
 id BIGSERIAL PRIMARY KEY,
 parent_id INTEGER NOT NULL REFERENCES parents(id),
 token_hash VARCHAR(64) NOT NULL UNIQUE,
 expires_at TIMESTAMPTZ NOT NULL,
 used_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS family_account_audit (
 id BIGSERIAL PRIMARY KEY,
 actor_id VARCHAR(128) NOT NULL,
 action VARCHAR(60) NOT NULL,
 parent_id INTEGER REFERENCES parents(id),
 student_id INTEGER REFERENCES students(id),
 note TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
