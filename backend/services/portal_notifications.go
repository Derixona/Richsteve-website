package services

import "database/sql"

// QueueResultPortalNotifications is called inside the result transition's own
// transaction. No external delivery, student account, email or paid SMS is used.
// Office events are role-addressed; read receipts are always per authenticated
// role AND user. Teacher/parent events are addressed to specific accounts.
func QueueResultPortalNotifications(tx *sql.Tx, classID, sessionID, termID, version int, action string) error {
	_, err := tx.Exec(`WITH recipients AS (
 SELECT role AS recipient_role,''::text AS recipient_id,NULL::integer AS student_id,''::text AS pupil_name
 FROM (VALUES('admin'),('staff')) office(role) WHERE $5::text='submit'
 UNION ALL
 SELECT 'teacher',cta.teacher_id::text,NULL::integer,''::text FROM class_teacher_assignments cta
 WHERE cta.class_id=$1 AND $5::text IN ('return','publish','unpublish')
 UNION ALL
 SELECT 'parent',p.id::text,s.student_id,s.full_name
 FROM result_workflow_pupils s JOIN parent_children pc ON pc.student_id=s.student_id AND pc.verification_status='verified'
 JOIN parents p ON p.id=pc.parent_id AND p.is_active AND p.status='active'
 WHERE s.class_id=$1 AND s.session_id=$2 AND s.term_id=$3 AND $5::text='publish'
 ) INSERT INTO portal_notifications(dedupe_key,recipient_role,recipient_id,event_type,class_id,session_id,term_id,review_version,student_id,title,message)
 SELECT 'result:'||$1::integer::text||':'||$2::integer::text||':'||$3::integer::text||':'||$4::integer::text||':'||$5::text||':'||r.recipient_role||':'||r.recipient_id||':'||COALESCE(r.student_id,0)::text,
 r.recipient_role,r.recipient_id,$5,$1,$2,$3,$4,r.student_id,
 CASE $5::text WHEN 'submit' THEN 'Results submitted for review' WHEN 'return' THEN 'Results returned for correction' WHEN 'publish' THEN 'Results published' WHEN 'unpublish' THEN 'Results withdrawn from parents' END,
 c.name||' · '||t.name||' · '||a.name||'. '||
 CASE WHEN r.recipient_role='parent' THEN 'Results for '||r.pupil_name||' are available. Open results to select the term; existing fee-clearance rules apply.'
 WHEN $5::text='submit' THEN 'The class teacher has submitted results. Open office review to add Principal remarks and approve publication.'
 WHEN $5::text='return' THEN 'The office has returned this class for correction. Open results to read the office note and update the teacher draft.'
 WHEN $5::text='publish' THEN 'The office has published this class. The Principal’s review is visible read-only; teacher editing remains locked.'
 ELSE 'The office has unpublished this class. Teacher editing stays locked until the office explicitly returns it for correction.' END
 FROM recipients r JOIN classes c ON c.id=$1 JOIN academic_sessions a ON a.id=$2
 JOIN terms t ON t.id=$3 AND t.session_id=a.id
 ON CONFLICT(dedupe_key) DO NOTHING`, classID, sessionID, termID, version, action)
	return err
}

// PortalNotificationVisibility is reused for list, counts and every read action.
// Aliases/parameters are fixed internally, never supplied by a browser. Parent
// notifications disappear on withdrawal/version change, revoked/unverified links
// or inactive parents; a notification never grants result/fee-gate access.
const PortalNotificationVisibility = `n.recipient_role=$1::text AND (n.recipient_id='' OR n.recipient_id=$2::text)
 AND ($1::text IN ('admin','staff') OR
 ($1::text='teacher' AND EXISTS(SELECT 1 FROM class_teacher_assignments cta WHERE cta.class_id=n.class_id AND cta.teacher_id::text=$2::text)) OR
 ($1::text='parent' AND n.event_type='publish' AND EXISTS(
 SELECT 1 FROM parents p JOIN parent_children pc ON pc.parent_id=p.id
 JOIN class_result_reviews v ON v.class_id=n.class_id AND v.session_id=n.session_id AND v.term_id=n.term_id
 WHERE p.id::text=$2::text AND p.status='active' AND p.is_active AND pc.student_id=n.student_id AND pc.verification_status='verified'
 AND v.status='published' AND v.version=n.review_version)))`

// ResultNotificationCopy presents both new and historical events for the
// authenticated recipient. Never reuse a stored teacher-facing message in a
// parent's inbox. This changes wording only, not recipients or visibility.
func ResultNotificationCopy(role, event, className, sessionName, termName, pupilName string) (string, string) {
	context := className + " · " + termName + " · " + sessionName + ". "
	if role == "parent" {
		if pupilName == "" {
			pupilName = "Your child"
		}
		return "Results available", pupilName + " · " + context + "Your child's results are ready. Open results to choose the term. Fee-clearance rules apply."
	}
	if role == "admin" || role == "staff" {
		switch event {
		case "submit":
			return "Results ready for review", context + "The class teacher has submitted results. Review the class, add Principal remarks and publish when ready."
		case "publish":
			return "Results published", context + "The published results are available to verified linked parents, subject to fee clearance."
		case "return":
			return "Results returned for correction", context + "The class teacher can make the requested corrections and resubmit for office review."
		case "unpublish":
			return "Results taken offline", context + "Parents can no longer view these results. Teacher editing stays locked until the office returns them for correction."
		}
	}
	if role == "teacher" {
		switch event {
		case "return":
			return "Corrections requested", context + "The office has returned your class results. Read the correction note, update the results and submit again."
		case "publish":
			return "Your class results are published", context + "View the Principal's review and published results. Editing remains locked."
		case "unpublish":
			return "Your class results are offline", context + "The office has taken these results offline. Editing stays locked until the office returns them for correction."
		}
	}
	return "Result update", context + "Open your results workspace for the current status."
}
