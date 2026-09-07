ALTER TABLE teachers
  ADD COLUMN last_present_at DATETIME NULL,
  ADD COLUMN avatar_path VARCHAR(255) NOT NULL DEFAULT '';

CREATE TABLE teacher_attendance (
  teacher_id INT NOT NULL,
  attendance_date DATE NOT NULL,
  PRIMARY KEY (teacher_id, attendance_date),
  CONSTRAINT fk_teacher_attendance_teacher
    FOREIGN KEY (teacher_id) REFERENCES teachers(id) ON DELETE CASCADE
);
