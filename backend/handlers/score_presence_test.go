package handlers

import (
	"encoding/json"
	"testing"
)

func TestScoreJSONRequiresBothMarks(t *testing.T) {
	for _, body := range []string{`{"student_id":1}`, `{"ca_score":0}`, `{"exam_score":0}`, `{"ca_score":null,"exam_score":0}`, `{"ca_score":0,"exam_score":null}`, `{"ca_score":"x","exam_score":0}`} {
		var entry scoreEntry
		if err := json.Unmarshal([]byte(body), &entry); err == nil {
			t.Errorf("accepted incomplete or malformed marks: %s", body)
		}
	}
	var entry scoreEntry
	if err := json.Unmarshal([]byte(`{"student_id":1,"ca_score":0,"exam_score":0}`), &entry); err != nil {
		t.Fatal(err)
	}
}

func TestScorePrecisionMatchesDatabaseStorage(t *testing.T) {
	for _, body := range []string{`{"ca_score":4.999,"exam_score":70}`, `{"ca_score":5,"exam_score":69.999}`} {
		var entry scoreEntry
		if err := json.Unmarshal([]byte(body), &entry); err == nil {
			t.Error("accepted a score that PostgreSQL rounds across a grade boundary")
		}
	}
	for _, body := range []string{`{"ca_score":4.99,"exam_score":70}`, `{"ca_score":5.00,"exam_score":69.99}`, `{"ca_score":0.1,"exam_score":0.2}`} {
		var entry scoreEntry
		if err := json.Unmarshal([]byte(body), &entry); err != nil {
			t.Fatal(err)
		}
	}
}
