-- ==============================================================================
-- Realistic Synthetic Dataset for Local Migration Simulation
-- Matches exact Richsteve Academy database schema constraints.
-- ==============================================================================

-- 1. Administrators
INSERT INTO admin_credentials (account_id, password_hashed, updated_at, avatar_path)
VALUES 
    ('admin@richsteve.edu.ng', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', NOW(), '/uploads/admin_avatar.png'),
    ('staff@richsteve.edu.ng', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', NOW(), '')
ON CONFLICT (account_id) DO NOTHING;

-- 2. Teachers
INSERT INTO teachers (id, full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, is_present, role)
VALUES
    (1, 'Mr. Adeyemi Okon', '08011112222', 'adeyemi.okon@richsteve.edu.ng', 'EMP-2026-001', 'Mathematics', 'Senior Subject Teacher', 'adeyemi_okon', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, true, 'teacher'),
    (2, 'Mrs. Chinyere Nwosu', '08022223333', 'chinyere.nwosu@richsteve.edu.ng', 'EMP-2026-002', 'English Language', 'Subject Teacher', 'chinyere_nwosu', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, true, 'teacher'),
    (3, 'Mr. Bamidele Adeleke', '08033334444', 'bamidele.adeleke@richsteve.edu.ng', 'EMP-2026-003', 'Physics', 'Head of Science', 'bamidele_adeleke', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, false, 'teacher')
ON CONFLICT (id) DO NOTHING;

-- 3. Parents
INSERT INTO parents (id, full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, is_active, status)
VALUES
    (1, 'Dr. Emeka Eze', '08044445555', 'emeka.eze@example.com', 'parent_eze', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, 'parent', 'RCCU/2026/001', true, 'active'),
    (2, 'Chief Fatima Bello', '08055556666', 'fatima.bello@example.com', 'parent_bello', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, 'parent', 'RCCU/2026/002', true, 'active')
ON CONFLICT (id) DO NOTHING;

-- 4. Students
INSERT INTO students (
    id, full_name, phone_number, email, class, session, payment, reg_number,
    user_name, password_hashed, is_first_login, role, is_active, status, gender,
    guardian_name, guardian_email, guardian_phone, admission_type
) VALUES
    (1, 'Kelechi Eze', '08044445555', 'kelechi.eze@example.com', 'SS 1', '2026/2027', 150000, 'RCCU/2026/001', 'kelechi_eze', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, 'student', true, 'active', 'male', 'Dr. Emeka Eze', 'emeka.eze@example.com', '08044445555', 'standard'),
    (2, 'Amina Bello', '08055556666', 'amina.bello@example.com', 'SS 1', '2026/2027', 150000, 'RCCU/2026/002', 'amina_bello', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, 'student', true, 'active', 'female', 'Chief Fatima Bello', 'fatima.bello@example.com', '08055556666', 'standard'),
    (3, 'Tunde Williams', '08066667777', 'tunde.williams@example.com', 'JSS 3', '2026/2027', 120000, 'RCCU/2026/003', 'tunde_williams', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, 'student', true, 'active', 'male', 'Mr. Segun Williams', 'segun.williams@example.com', '08066667777', 'standard'),
    (4, 'Ngozi Okoli', '08077778888', 'ngozi.okoli@example.com', 'Primary 5', '2026/2027', 95000, 'RCCU/2026/004', 'ngozi_okoli', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, 'student', true, 'active', 'female', 'Mrs. Blessing Okoli', 'blessing.okoli@example.com', '08077778888', 'standard'),
    (5, 'Zubair Danjuma', '08088889999', 'zubair.danjuma@example.com', 'SS 3', '2025/2026', 150000, 'RCCU/2025/088', 'zubair_danjuma', '$2a$12$e80y6yP3zW6g.4aU3jNqI.cW2J6p3qO3A5H6W5B1X9V3M2K1Y8Z7.', false, 'student', false, 'graduated', 'male', 'Alhaji Danjuma', 'alhadji.danjuma@example.com', '08088889999', 'standard')
ON CONFLICT (id) DO NOTHING;

-- 5. Parent-Child Relationship Links
INSERT INTO parent_children (id, parent_id, student_id, relationship_type, is_primary, verification_status, created_at)
VALUES
    (1, 1, 1, 'Father', true, 'verified', NOW()),
    (2, 2, 2, 'Mother', true, 'verified', NOW())
ON CONFLICT (parent_id, student_id) DO NOTHING;

-- 6. Fee Structures (Class 1, Session 1, Term 1)
INSERT INTO fee_structures (id, class_id, session_id, term_id, fee_type, amount)
VALUES
    (1, 1, 1, 1, 'School Fees', 150000.00),
    (2, 2, 1, 1, 'School Fees', 120000.00),
    (3, 3, 1, 1, 'School Fees', 95000.00)
ON CONFLICT (id) DO NOTHING;

-- 7. Payments & Financial Transactions
INSERT INTO payments (
    id, student_id, student_reg_number, student_class, student_name, paid_by,
    amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at,
    payment_reference, fee_type, academic_session_id, term_id, gateway, payment_status, approval_status
) VALUES
    (1, 1, 'RCCU/2026/001', 'SS 1', 'Kelechi Eze', 'Dr. Emeka Eze', 150000.00, NOW() - INTERVAL '5 days', true, 'online_paystack', 'admin@richsteve.edu.ng', NOW() - INTERVAL '5 days', 'PAY_TEST_REF_001', 'School Fees', 1, 1, 'paystack', 'success', 'approved'),
    (2, 2, 'RCCU/2026/002', 'SS 1', 'Amina Bello', 'Chief Fatima Bello', 150000.00, NOW() - INTERVAL '3 days', true, 'online_paystack', 'admin@richsteve.edu.ng', NOW() - INTERVAL '3 days', 'PAY_TEST_REF_002', 'School Fees', 1, 1, 'paystack', 'success', 'approved'),
    (3, 3, 'RCCU/2026/003', 'JSS 3', 'Tunde Williams', 'Mr. Segun Williams', 60000.00, NOW() - INTERVAL '1 day', true, 'bank_transfer', '', NULL, 'PAY_TEST_REF_003', 'School Fees (Part)', 1, 1, 'offline', 'pending', 'pending')
ON CONFLICT (id) DO NOTHING;

-- 8. Payment Approval Events Audit Log
INSERT INTO payment_approval_events (id, payment_id, previous_status, new_status, decided_by, reason, decided_at)
VALUES
    (1, 1, 'pending', 'approved', 'paystack_webhook', 'Automated Paystack charge success', NOW() - INTERVAL '5 days'),
    (2, 2, 'pending', 'approved', 'paystack_webhook', 'Automated Paystack charge success', NOW() - INTERVAL '3 days')
ON CONFLICT (id) DO NOTHING;

-- 9. Examination Results
INSERT INTO results (
    id, student_id, student_reg_number, subject, ca_score, exam_score, total_score,
    grade, remark, term, session, class, is_published, entered_by
) VALUES
    (1, 1, 'RCCU/2026/001', 'Mathematics', 28.5, 62.0, 90.5, 'A', 'Distinction', 'First Term', '2026/2027', 'SS 1', true, 'adeyemi_okon'),
    (2, 1, 'RCCU/2026/001', 'English Language', 24.0, 56.0, 80.0, 'A', 'Excellent', 'First Term', '2026/2027', 'SS 1', true, 'chinyere_nwosu'),
    (3, 2, 'RCCU/2026/002', 'Mathematics', 25.0, 55.0, 80.0, 'A', 'Excellent', 'First Term', '2026/2027', 'SS 1', true, 'adeyemi_okon')
ON CONFLICT (id) DO NOTHING;

-- 10. Student & Teacher Attendance
INSERT INTO student_attendance (id, student_id, class_id, attendance_date, period, status, session_id, term_id, marked_by, marked_at)
VALUES
    (1, 1, 1, CURRENT_DATE, 'morning', 'present', 1, 1, 'adeyemi_okon', NOW()),
    (2, 2, 1, CURRENT_DATE, 'morning', 'present', 1, 1, 'adeyemi_okon', NOW()),
    (3, 3, 2, CURRENT_DATE, 'morning', 'absent', 1, 1, 'adeyemi_okon', NOW())
ON CONFLICT (id) DO NOTHING;

INSERT INTO teacher_attendance (teacher_id, attendance_date, marked_by, marked_at)
VALUES
    (1, CURRENT_DATE, 'adeyemi_okon', NOW()),
    (2, CURRENT_DATE, 'adeyemi_okon', NOW())
ON CONFLICT (teacher_id, attendance_date) DO NOTHING;

-- 11. School Notices, Gallery, Feedback, SMS
INSERT INTO notices (id, subject, content, category, audience, status, author_name, author_role, pinned, expires_at, created_at, updated_at)
VALUES
    (1, 'Resumption Notice', 'All students resume next Monday at 8:00 AM.', 'General', 'all', 'published', 'Admin Office', 'Administrator', true, NOW() + INTERVAL '30 days', NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

INSERT INTO gallery_items (id, title, category, description, photo_path, created_by, created_at, consent_confirmed_by, consent_confirmed_at)
VALUES
    (1, 'Science Lab', 'Academic', 'Modern science laboratory', '/uploads/gallery_lab.jpg', 'admin', NOW(), 'admin', NOW())
ON CONFLICT (id) DO NOTHING;

INSERT INTO feedback (id, name, email, category, rating, message, status, admin_notes, created_at, updated_at)
VALUES
    (1, 'Prospective Parent', 'parent_inquiry@example.com', 'general', 5, 'Inquiring about admissions for 2026/2027', 'new', '', NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

INSERT INTO sms_outbox (id, dedupe_key, event_type, recipient, body, status, attempts, last_error, created_at)
VALUES
    (1, 'DEDUPE_PAY_001', 'payment_confirmation', '08044445555', 'Dear Parent, tuition payment for Kelechi Eze has been confirmed.', 'sent', 1, '', NOW() - INTERVAL '5 days')
ON CONFLICT (id) DO NOTHING;

-- 12. Active JWT Session Token
INSERT INTO sessions (token, user_id, role, expires_at, created_at)
VALUES
    ('test_session_hash_abc123456789', 'admin@richsteve.edu.ng', 'admin', NOW() + INTERVAL '24 hours', NOW())
ON CONFLICT (token) DO NOTHING;
