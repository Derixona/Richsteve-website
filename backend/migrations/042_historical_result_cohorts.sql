-- Freeze reviewed cohorts, not the mutable current school roll. Additive only.
ALTER TABLE class_result_reviews ADD COLUMN cohort_frozen BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE result_cohort_students (
 class_id INTEGER NOT NULL, session_id INTEGER NOT NULL, term_id INTEGER NOT NULL,
 student_id INTEGER NOT NULL REFERENCES students(id),
 full_name VARCHAR(150) NOT NULL, reg_number VARCHAR(50) NOT NULL,
 PRIMARY KEY(class_id,session_id,term_id,student_id),
 FOREIGN KEY(class_id,session_id,term_id) REFERENCES class_result_reviews(class_id,session_id,term_id)
);
CREATE TABLE result_cohort_subjects (
 class_id INTEGER NOT NULL, session_id INTEGER NOT NULL, term_id INTEGER NOT NULL,
 subject TEXT NOT NULL,
 PRIMARY KEY(class_id,session_id,term_id,subject),
 FOREIGN KEY(class_id,session_id,term_id) REFERENCES class_result_reviews(class_id,session_id,term_id)
);
-- Existing reviewed results are evidence of the historical cohort. Never replace
-- them with today's pupils or today's curriculum, and never fabricate marks.
INSERT INTO result_cohort_students
 SELECT DISTINCT v.class_id,v.session_id,v.term_id,s.id,s.full_name,s.reg_number
 FROM class_result_reviews v JOIN classes c ON c.id=v.class_id
 JOIN academic_sessions a ON a.id=v.session_id JOIN terms t ON t.id=v.term_id
 JOIN results r ON r.class=c.name AND r.session=a.name AND r.term=t.name
 JOIN students s ON s.id=r.student_id WHERE v.status<>'draft';
INSERT INTO result_cohort_subjects
 SELECT DISTINCT v.class_id,v.session_id,v.term_id,r.subject
 FROM class_result_reviews v JOIN classes c ON c.id=v.class_id
 JOIN academic_sessions a ON a.id=v.session_id JOIN terms t ON t.id=v.term_id
 JOIN results r ON r.class=c.name AND r.session=a.name AND r.term=t.name
 WHERE v.status<>'draft';
UPDATE class_result_reviews SET cohort_frozen=TRUE WHERE status<>'draft';
-- Reviewed scopes with no surviving results intentionally remain empty and fail
-- closed. Recover them from an authorised backup, not from the current roll.
CREATE VIEW result_workflow_pupils AS
 SELECT x.class_id,x.session_id,x.term_id,x.student_id,x.full_name,x.reg_number,s.avatar_path
 FROM result_cohort_students x JOIN students s ON s.id=x.student_id
 UNION ALL
 SELECT c.id,t.session_id,t.id,s.id,s.full_name,s.reg_number,s.avatar_path
 FROM students s JOIN classes c ON c.name=s.class CROSS JOIN terms t
 LEFT JOIN class_result_reviews v ON v.class_id=c.id AND v.session_id=t.session_id AND v.term_id=t.id
 WHERE s.status='active' AND NOT COALESCE(v.cohort_frozen,FALSE);
CREATE VIEW result_workflow_subjects AS
 SELECT class_id,session_id,term_id,subject FROM result_cohort_subjects
 UNION ALL
 SELECT cs.class_id,t.session_id,t.id,sub.name
 FROM class_subjects cs JOIN subjects sub ON sub.id=cs.subject_id CROSS JOIN terms t
 LEFT JOIN class_result_reviews v ON v.class_id=cs.class_id AND v.session_id=t.session_id AND v.term_id=t.id
 WHERE NOT COALESCE(v.cohort_frozen,FALSE);
-- A separate replay ledger preserves old history, including legacy duplicates.
CREATE TABLE promotion_operations (
 student_id INTEGER NOT NULL REFERENCES students(id),
 destination_session_id INTEGER NOT NULL REFERENCES academic_sessions(id),
 previous_class TEXT NOT NULL, new_class TEXT NOT NULL,
 actor_id TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(student_id,destination_session_id)
);
INSERT INTO promotion_operations(student_id,destination_session_id,previous_class,new_class,actor_id,created_at)
 SELECT DISTINCT ON(student_id,academic_session_id) student_id,academic_session_id,previous_class,new_class,COALESCE(promoted_by,''),promoted_at
 FROM promotion_history WHERE status='promoted' AND academic_session_id IS NOT NULL
 ORDER BY student_id,academic_session_id,promoted_at,id;
-- Result email delivery uses the existing durable, retryable office outbox.
ALTER TABLE parent_email_outbox ADD COLUMN result_class_id INTEGER;
ALTER TABLE parent_email_outbox ADD COLUMN result_session_id INTEGER;
ALTER TABLE parent_email_outbox ADD COLUMN result_term_id INTEGER;
ALTER TABLE parent_email_outbox ADD COLUMN result_review_version INTEGER;
ALTER TABLE parent_email_outbox ADD COLUMN result_parent_id INTEGER;
CREATE INDEX result_email_scope ON parent_email_outbox(result_class_id,result_session_id,result_term_id) WHERE result_parent_id IS NOT NULL;
