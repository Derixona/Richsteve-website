package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
)

// Zero is a valid mark; an omitted or null mark is not an entered score.
func (entry *scoreEntry) UnmarshalJSON(data []byte) error {
	type plain scoreEntry
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, name := range []string{"ca_score", "exam_score"} {
		value, ok := fields[name]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("%s is required", name)
		}
	}
	// PostgreSQL stores marks as NUMERIC(5,2). Reject finer precision so
	// storage cannot round a total across the grade calculated by the server.
	for _, score := range []float64{decoded.CAScore, decoded.ExamScore} {
		if math.Abs(score*100-math.Round(score*100)) > 1e-8 {
			return fmt.Errorf("scores must have at most two decimal places")
		}
	}
	*entry = scoreEntry(decoded)
	return nil
}
