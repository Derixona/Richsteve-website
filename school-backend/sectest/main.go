// Temporary security-test fixture: seeds a clearly-marked test student+result,
// or cleans them up. Not part of the application; deleted after use.
package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"

	"school-backend/helpers"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
)

const testEmail = "zz-sectest-student@example.invalid"
const testReg = "ZZ-SECTEST-0001"

func main() {
	_ = godotenv.Load()
	db, err := sql.Open("pgx", strings.TrimSpace(os.Getenv("DATABASE_URL")))
	if err != nil {
		panic(err)
	}
	defer db.Close()

	switch os.Args[1] {
	case "seed":
		hash, _ := helpers.HashPassword("SecTest-Pass-4471!")
		var sid int
		err := db.QueryRow(`INSERT INTO students
			(full_name, email, class, session, reg_number, user_name, password_hashed, role, status)
			VALUES ('ZZ SecTest Student', $1, 'JSS 1', '2026/2027', $2, 'zz.sectest', $3, 'student', 'active')
			ON CONFLICT (email) DO UPDATE SET password_hashed = EXCLUDED.password_hashed
			RETURNING id`, testEmail, testReg, hash).Scan(&sid)
		if err != nil {
			panic(err)
		}
		var rid int
		err = db.QueryRow(`INSERT INTO results
			(student_id, student_reg_number, subject, ca_score, exam_score, total_score, grade, remark, term, session, class)
			VALUES ($1, $2, 'Mathematics', 25, 60, 85, 'A', 'Excellent', 'First Term', '2026/2027', 'JSS 1')
			ON CONFLICT (student_id, subject, session, term) DO UPDATE SET ca_score = EXCLUDED.ca_score
			RETURNING id`, sid, testReg).Scan(&rid)
		if err != nil {
			panic(err)
		}
		fmt.Printf("STUDENT_ID=%d\nRESULT_ID=%d\n", sid, rid)

	case "check":
		var n int
		db.QueryRow(`SELECT COUNT(*) FROM results WHERE id = $1`, os.Args[2]).Scan(&n)
		fmt.Printf("results row with id=%s still present: %d\n", os.Args[2], n)
		rows, _ := db.Query(`SELECT result_id, subject, deleted_by, deleted_by_role, was_published FROM result_deletions ORDER BY id DESC LIMIT 3`)
		defer rows.Close()
		fmt.Println("result_deletions audit rows:")
		for rows.Next() {
			var rid int
			var subj, by, role string
			var pub bool
			rows.Scan(&rid, &subj, &by, &role, &pub)
			fmt.Printf("  result_id=%d subject=%s deleted_by=%s role=%s was_published=%v\n", rid, subj, by, role, pub)
		}

	case "cleanup":
		res, err := db.Exec(`DELETE FROM students WHERE email = $1`, testEmail)
		if err != nil {
			panic(err)
		}
		n, _ := res.RowsAffected()
		fmt.Printf("cleanup: removed %d test student(s) (results cascade)\n", n)
	}
}
