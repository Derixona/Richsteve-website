package services

import "database/sql"

// QueueResultParentNotifications is part of the publication transaction. No
// provider is contacted here and a student email/login is never required.
func QueueResultParentNotifications(tx *sql.Tx, classID, sessionID, termID, version int) error {
	_, err := tx.Exec(`INSERT INTO parent_email_outbox
 (dedupe_key,parent_id,student_id,event_type,recipient_email,subject,body,result_class_id,result_session_id,result_term_id,result_review_version,result_parent_id)
 SELECT 'result:'||$1::integer::text||':'||$2::integer::text||':'||$3::integer::text||':'||$4::integer::text||':'||p.id::text||':'||s.student_id::text,
 p.id,s.student_id,'result_published',TRIM(p.email),
 'Academic results available - '||t.name||' '||a.name,
 'Dear Parent/Guardian,'||chr(10)||chr(10)||'The results for '||s.full_name||' ('||c.name||', '||t.name||', '||a.name||') have been published. Sign in to the parent portal to view them. Existing fee-clearance rules apply. Contact the school office if you need help.'||chr(10)||chr(10)||'Richsteve Academy',
 $1,$2,$3,$4,p.id
 FROM result_workflow_pupils s JOIN parent_children pc ON pc.student_id=s.student_id AND pc.verification_status='verified'
 JOIN parents p ON p.id=pc.parent_id AND p.is_active AND p.status='active'
 JOIN classes c ON c.id=s.class_id JOIN academic_sessions a ON a.id=s.session_id JOIN terms t ON t.id=s.term_id
 WHERE s.class_id=$1 AND s.session_id=$2 AND s.term_id=$3 AND LENGTH(TRIM(p.email))>0
 ON CONFLICT(dedupe_key) DO NOTHING`, classID, sessionID, termID, version)
	return err
}

// This guard is rechecked by the delivery worker. A suppressed announcement is
// retained for audit but must not be released after a withdrawal/revoked link.
const ValidResultEmail = `EXISTS(
 SELECT 1 FROM class_result_reviews v JOIN parent_children pc ON pc.student_id=parent_email_outbox.student_id
 JOIN parents p ON p.id=pc.parent_id
 WHERE v.class_id=parent_email_outbox.result_class_id AND v.session_id=parent_email_outbox.result_session_id
 AND v.term_id=parent_email_outbox.result_term_id AND v.status='published' AND v.version=parent_email_outbox.result_review_version
 AND p.id=parent_email_outbox.result_parent_id AND p.status='active' AND p.is_active
 AND pc.verification_status='verified' AND LOWER(TRIM(p.email))=LOWER(TRIM(parent_email_outbox.recipient_email)))`
