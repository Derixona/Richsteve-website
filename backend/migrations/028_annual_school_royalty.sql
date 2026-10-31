-- =====================================================================
-- Migration 028: Annual School Royalty (Mr. and Miss Richsteve)
-- Status: PREPARED FOR REVIEW (DO NOT EXECUTE WITHOUT AUTHORIZATION)
--
-- Purpose:
-- Establishes schema for publishing and archiving annual contest
-- winners of the Mr. Richsteve and Miss Richsteve student competitions.
-- =====================================================================

CREATE TABLE IF NOT EXISTS school_royalty (
    id SERIAL PRIMARY KEY,
    academic_session VARCHAR(50) NOT NULL,
    mr_name VARCHAR(150) NOT NULL,
    mr_photo VARCHAR(255) NOT NULL,
    miss_name VARCHAR(150) NOT NULL,
    miss_photo VARCHAR(255) NOT NULL,
    joint_photo VARCHAR(255) NOT NULL,
    is_published BOOLEAN NOT NULL DEFAULT FALSE,
    coronation_date DATE,
    description TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Index for fast lookup by academic session and published status
CREATE INDEX IF NOT EXISTS idx_school_royalty_session ON school_royalty(academic_session);
CREATE INDEX IF NOT EXISTS idx_school_royalty_published ON school_royalty(is_published);

