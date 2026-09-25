-- Richsteve Academy - Parent/Child Relationships (PostgreSQL / Neon)

CREATE TABLE IF NOT EXISTS parent_children (
    id         SERIAL PRIMARY KEY,
    parent_id  INTEGER NOT NULL REFERENCES parents(id) ON DELETE CASCADE,
    student_id INTEGER NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_parent_child UNIQUE (parent_id, student_id)
);

CREATE INDEX IF NOT EXISTS idx_parent_children_parent_id ON parent_children (parent_id);
CREATE INDEX IF NOT EXISTS idx_parent_children_student_id ON parent_children (student_id);
