# RCCU Missing Features & Bug Inventory

## 1. Issues & Feature Status

| Issue ID | Severity | Feature / Area | File | Description | Impact | Recommended Fix |
|---|---|---|---|---|---|---|
| `ISSUE-01` | **HIGH** | Database Migrations | `migration_025_draft.sql`, `026`, `027` | Draft migrations exist outside the auto-migration runner | Advanced features (Class Teacher assignment table, attendance periods, notice expiration) require manual execution if auto-migrate is disabled | Review and promote approved draft SQL into `backend/migrations/` under proper sequential version numbers |
| `ISSUE-02` | **MEDIUM** | Noticeboard Expiration | `backend/handlers/notices.go` | Notice cleanup is query-filtered (`expires_at > NOW()`) rather than physically pruned via cron | Database table will accumulate expired notice records over time | Create an automated periodic cleanup task or database trigger to purge expired rows |
| `ISSUE-03` | **LOW** | Timetable View | `frontend/react/src/portal.tsx` | Student Timetable renders a static JPEG schedule image (`timetable.jpg`) | Changes to class periods require image re-upload rather than dynamic table editing | Consider implementing an interactive weekly schedule grid component |
| `ISSUE-04` | **LOW** | Static Asset Resolution Warnings | `vite.config.ts` | Design reference images referenced in CSS produce non-critical build warnings | Zero runtime impact, but clutters build output | Exclude design reference screenshots from production asset pipeline |

---

## 2. Completed Features Inventory (Phases 1–29.1)
- [x] Official Student Academic Result Sheet (Reference 13 layout).
- [x] Official Payment Receipt Template (Reference 14 layout with number-to-words).
- [x] Modern Responsive Login & Registration Redesign.
- [x] Liquid Gold Button Click Interaction Animations.
- [x] Modern File Upload Component with Drag-and-Drop.
- [x] Single-Choice Radio Passport Uniform Exceptions.
- [x] Intelligent First-Time Login Onboarding Flow (Scenarios A & B).
- [x] Class Teacher Assignment & Scoped "MY CLASS" Roster.
- [x] Twice-Daily Attendance Recording (Morning & Closing).
- [x] Continuous Assessment Entry with Subject-Level Permissions.
- [x] Class CA Review Categorized by Subject.
- [x] Result Publication Restricted to Assigned Class Teacher.
- [x] Outstanding Fee Restrictions with Zero-Data Wire Leakage.
- [x] Digital Noticeboard with 7-Day Auto-Expiration.
- [x] Student Attendance Redesign matching Reference `BA53C17A`.
- [x] Universal Dark Mode Global Contrast & Theme Persistence.

