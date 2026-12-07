package helpers

// Runtime schema creation was removed in Checkpoint 4 C1.
//
// ZERO RUNTIME DDL POLICY: the academic management tables
// (class_teacher_assignments, student_attendance, notices) are declared and
// managed exclusively through versioned migration:
// backend/migrations/027_academic_management.sql. Normal server startup never
// creates or alters schema, and there is no environment flag that re-enables a
// startup fallback.
