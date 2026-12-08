package services

import (
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSubjectStandingRules(t *testing.T) {
	// Pin every grouping key. In particular, ranking by current student class
	// or by overall results.position would corrupt historical subject standings.
	for _, rule := range []string{"peer.class = r.class", "peer.session = r.session", "peer.term = r.term", "peer.subject = r.subject", "peer.ca_score + peer.exam_score > r.ca_score + r.exam_score", "1 + COUNT(*) FILTER", "COUNT(*) AS subject_entries"} {
		if !strings.Contains(subjectStandingJoin, rule) {
			t.Errorf("missing ranking rule %q", rule)
		}
	}
}

func TestReviewSubjectPositionsRemainSeparateFromOverallPosition(t *testing.T) {
	service, mock := newMockedResultService(t)
	expectStudentLookup(mock)
	expectContextNames(mock)
	mock.ExpectQuery("FROM result_workflow_subjects sub").WillReturnRows(sqlmock.NewRows([]string{
		"name", "ca_score", "exam_score", "total_score", "grade", "remark", "position", "is_published", "entered", "subject_position", "subject_entries",
	}).AddRow("English", 25, 60, 85, "A", "Excellent", 5, true, true, 2, 30).
		AddRow("Maths", 30, 62, 92, "A", "Excellent", 5, true, true, 1, 28).
		AddRow("Science", 0, 0, 0, "", "", 0, false, false, 0, 0))
	mock.ExpectQuery(`COUNT\(\*\) FROM result_workflow_pupils WHERE class_id`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(30))
	mock.ExpectQuery("FROM result_remarks WHERE student_id").WillReturnRows(sqlmock.NewRows([]string{"admin_remark", "updated_by", "updated_at"}))
	result, err := service.StudentTermResult(remarkTestStudentID, remarkTestClassID, remarkTestSessionID, remarkTestTermID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Position != 5 || result.Subjects[0].SubjectPosition != 2 || result.Subjects[1].SubjectPosition != 1 || result.Subjects[1].SubjectEntries != 28 {
		t.Fatalf("wrong standings: %+v", result)
	}
	if result.Subjects[2].Entered || result.Subjects[2].SubjectPosition != 0 {
		t.Fatalf("missing score must not be ranked: %+v", result.Subjects[2])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
