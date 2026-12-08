-- Class-teacher drafts -> office review -> office publication. Preserve history.
CREATE TABLE class_result_reviews (
 class_id INTEGER NOT NULL REFERENCES classes(id),
 session_id INTEGER NOT NULL REFERENCES academic_sessions(id),
 term_id INTEGER NOT NULL REFERENCES terms(id),
 status VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','submitted','returned','published')),
 version INTEGER NOT NULL DEFAULT 0,
 review_note TEXT NOT NULL DEFAULT '',
 submitted_by VARCHAR(100), submitted_at TIMESTAMPTZ,
 reviewed_by VARCHAR(100), reviewed_at TIMESTAMPTZ,
 PRIMARY KEY(class_id,session_id,term_id)
);
INSERT INTO class_result_reviews(class_id,session_id,term_id,status)
 SELECT DISTINCT c.id,a.id,t.id,'published' FROM results r
 JOIN classes c ON c.name=r.class JOIN academic_sessions a ON a.name=r.session
 JOIN terms t ON t.session_id=a.id AND t.name=r.term WHERE r.is_published=TRUE
 ON CONFLICT DO NOTHING;
ALTER TABLE result_remarks ADD COLUMN teacher_remark TEXT NOT NULL DEFAULT '';
CREATE TABLE class_result_review_audit (
 id BIGSERIAL PRIMARY KEY, class_id INTEGER NOT NULL, session_id INTEGER NOT NULL, term_id INTEGER NOT NULL,
 actor_id VARCHAR(100) NOT NULL, action VARCHAR(32) NOT NULL, version INTEGER NOT NULL,
 student_id INTEGER, note TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- Release only self-registered parents who already chose their password.
-- Never reactivate suspended/inactive accounts or legacy activation accounts.
UPDATE parents p SET status='active',is_active=TRUE,activated_at=COALESCE(activated_at,NOW())
 WHERE p.status='pending_activation' AND p.is_first_login=FALSE
 AND EXISTS(SELECT 1 FROM family_account_audit a WHERE a.parent_id=p.id AND a.action='self_registered');
