package models

import "time"

type Result struct {
	ID               int       `json:"id" db:"id"`
	StudentID        int       `json:"student_id" db:"student_id"`
	StudentRegNumber string    `json:"student_reg_number" db:"student_reg_number"`
	Subject          string    `json:"subject" db:"subject"`
	CAScore          float64   `json:"ca_score" db:"ca_score"`
	ExamScore        float64   `json:"exam_score" db:"exam_score"`
	TotalScore       float64   `json:"total_score" db:"total_score"`
	Grade            string    `json:"grade" db:"grade"`
	Remark           string    `json:"remark" db:"remark"`
	Term             string    `json:"term" db:"term"`
	Session          string    `json:"session" db:"session"`
	Class            string    `json:"class" db:"class"`
	Position         int       `json:"position" db:"position"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
}
