-- In-app result events only. Do not replay historical actions into new inboxes.
-- Email/SMS delivery and parent fee gates are independent and unchanged.
CREATE TABLE portal_notifications (
 id BIGSERIAL PRIMARY KEY,
 dedupe_key TEXT NOT NULL UNIQUE,
 recipient_role VARCHAR(16) NOT NULL CHECK(recipient_role IN ('admin','staff','teacher','parent')),
 recipient_id TEXT NOT NULL DEFAULT '',
 event_type VARCHAR(16) NOT NULL CHECK(event_type IN ('submit','return','publish','unpublish')),
 class_id INTEGER NOT NULL REFERENCES classes(id),
 session_id INTEGER NOT NULL REFERENCES academic_sessions(id),
 term_id INTEGER NOT NULL REFERENCES terms(id),
 review_version INTEGER NOT NULL,
 student_id INTEGER REFERENCES students(id),
 title TEXT NOT NULL,
 message TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 CHECK(recipient_id<>'' OR recipient_role IN ('admin','staff'))
);
CREATE INDEX portal_notifications_recipient ON portal_notifications(recipient_role,recipient_id,id DESC);
CREATE TABLE portal_notification_reads (
 notification_id BIGINT NOT NULL REFERENCES portal_notifications(id) ON DELETE CASCADE,
 reader_role VARCHAR(16) NOT NULL CHECK(reader_role IN ('admin','staff','teacher','parent')),
 reader_id TEXT NOT NULL,
 read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(notification_id,reader_role,reader_id)
);
