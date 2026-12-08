package services

import "database/sql"

// FreezeResultCohort must run while the caller holds the class review row lock.
// The first successful submission freezes the roll and curriculum. An incomplete
// submission rolls the entire transaction back, so drafts keep following the roll.
func FreezeResultCohort(tx *sql.Tx, classID, sessionID, termID int) error {
	var frozen bool
	if err := tx.QueryRow(`SELECT cohort_frozen FROM class_result_reviews WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, classID, sessionID, termID).Scan(&frozen); err != nil {
		return err
	}
	if frozen {
		return nil
	}
	if _, err := tx.Exec(`SELECT s.id FROM students s JOIN classes c ON c.name=s.class WHERE c.id=$1 AND s.status='active' ORDER BY s.id FOR SHARE OF s,c`, classID); err != nil {
		return err
	}
	if _, err := tx.Exec(`SELECT cs.subject_id FROM class_subjects cs WHERE cs.class_id=$1 FOR SHARE`, classID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO result_cohort_students SELECT $1,$2,$3,s.id,s.full_name,s.reg_number FROM students s JOIN classes c ON c.name=s.class WHERE c.id=$1 AND s.status='active'`, classID, sessionID, termID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO result_cohort_subjects SELECT $1,$2,$3,sub.name FROM class_subjects cs JOIN subjects sub ON sub.id=cs.subject_id WHERE cs.class_id=$1`, classID, sessionID, termID); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE class_result_reviews SET cohort_frozen=TRUE WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, classID, sessionID, termID)
	return err
}
