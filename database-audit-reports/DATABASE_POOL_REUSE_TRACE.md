# RICHSTEVE ACADEMY — DATABASE POOL REUSE TRACE

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Go Backend Engineer & Database Administrator  
**Date:** November 22, 2026  
**Scope:** Architecture tracing of `*sql.DB` pool sharing, dependency injection, and connection lifetime across handlers, middleware, and services  
**Audit Status:** Complete — Static Trace Verified

---

## 1. Architectural Overview

A core question of this audit is whether the application properly reuses a single connection pool across all components or inadvertently spawns redundant pools within HTTP handlers, middleware, or background routines.

Our static analysis confirms that **pool reuse is strictly followed through dependency injection**, with only one notable exception where a package-level global handle is maintained for session validation.

```
                         [ main.go:92 ]
                     database.ConnectDB()
                               │
               ┌───────────────┼───────────────┬────────────────┐
               ▼               ▼               ▼                ▼
       helpers.SetSessionDB()  sms.StartWorker  handlers.Start  newRouter(db)
       (Package Global Handle) (Background)     Notification    (All Handlers &
               │                               Worker          Services)
               ▼                               (Background)             │
       helpers.ValidateToken                                            ▼
       (All Authenticated Routes)                              [ 25 Handler Structs ]
```

---

## 2. Handler Dependency Injection Inventory

In [backend/main.go:199-226](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L199-L226), `newRouter(db *sql.DB)` instantiates every handler struct, explicitly passing the startup connection pool reference `db`.

| Handler | Struct Definition | Initialization in `main.go` | Pool Reference Type |
|---|---|---|---|
| `AuthHandler` | [handlers/auth.go:27](file:///home/learn2earnlab/Richsteve-website/backend/handlers/auth.go#L27) | `&handlers.AuthHandler{DB: db}` (L200) | `*sql.DB` field |
| `AvatarHandler` | [handlers/avatars.go:20](file:///home/learn2earnlab/Richsteve-website/backend/handlers/avatars.go#L20) | `&handlers.AvatarHandler{DB: db}` (L201) | `*sql.DB` field |
| `StudentHandler` | [handlers/student.go:21](file:///home/learn2earnlab/Richsteve-website/backend/handlers/student.go#L21) | `&handlers.StudentHandler{DB: db}` (L202) | `*sql.DB` field |
| `TeacherHandler` | [handlers/teachers.go:21](file:///home/learn2earnlab/Richsteve-website/backend/handlers/teachers.go#L21) | `&handlers.TeacherHandler{DB: db}` (L203) | `*sql.DB` field |
| `ParentHandler` | [handlers/parents.go:24](file:///home/learn2earnlab/Richsteve-website/backend/handlers/parents.go#L24) | `&handlers.ParentHandler{DB: db}` (L204) | `*sql.DB` field |
| `PaymentHandler` | [handlers/payment.go:29](file:///home/learn2earnlab/Richsteve-website/backend/handlers/payment.go#L29) | `&handlers.PaymentHandler{DB: db}` (L205) | `*sql.DB` field |
| `PageHandler` | [handlers/pages.go:42](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go#L42) | `&handlers.PageHandler{DB: db}` (L206) | `*sql.DB` field |
| `EmailHandler` | [handlers/email.go:20](file:///home/learn2earnlab/Richsteve-website/backend/handlers/email.go#L20) | `&handlers.EmailHandler{DB: db}` (L207) | `*sql.DB` field |
| `ResultHandler` | [handlers/result.go:28](file:///home/learn2earnlab/Richsteve-website/backend/handlers/result.go#L28) | `handlers.NewResultHandler(db)` (L208) | `*sql.DB` field |
| `AdminSettingsHandler` | [handlers/admin_settings.go:16](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admin_settings.go#L16) | `handlers.NewAdminSettingsHandler(db)` (L209) | `*sql.DB` field |
| `AcademicSessionHandler` | [handlers/academic_session.go:16](file:///home/learn2earnlab/Richsteve-website/backend/handlers/academic_session.go#L16) | `handlers.NewAcademicSessionHandler(db)` (L210) | `*sql.DB` field |
| `ClassManagementHandler` | [handlers/class_management.go:17](file:///home/learn2earnlab/Richsteve-website/backend/handlers/class_management.go#L17) | `handlers.NewClassManagementHandler(db)` (L211) | `*sql.DB` field |
| `PromotionHandler` | [handlers/promotion.go:19](file:///home/learn2earnlab/Richsteve-website/backend/handlers/promotion.go#L19) | `handlers.NewPromotionHandler(db)` (L212) | `*sql.DB` field |
| `FeeStructureHandler` | [handlers/fee_structure.go:16](file:///home/learn2earnlab/Richsteve-website/backend/handlers/fee_structure.go#L16) | `handlers.NewFeeStructureHandler(db)` (L213) | `*sql.DB` field |
| `StudentRegistrationHandler` | [handlers/registration.go:34](file:///home/learn2earnlab/Richsteve-website/backend/handlers/registration.go#L34) | `handlers.NewStudentRegistrationHandler(db)` (L214) | `*sql.DB` field |
| `FeedbackHandler` | [handlers/feedback.go:21](file:///home/learn2earnlab/Richsteve-website/backend/handlers/feedback.go#L21) | `handlers.NewFeedbackHandler(db)` (L215) | `*sql.DB` field |
| `StudentAttendanceHandler` | [handlers/student_attendance.go:20](file:///home/learn2earnlab/Richsteve-website/backend/handlers/student_attendance.go#L20) | `handlers.NewStudentAttendanceHandler(db)` (L216) | `*sql.DB` field |
| `ContinuousAssessmentHandler` | [handlers/continuous_assessment.go:18](file:///home/learn2earnlab/Richsteve-website/backend/handlers/continuous_assessment.go#L18) | `handlers.NewContinuousAssessmentHandler(db)` (L217) | `*sql.DB` field |
| `NoticeHandler` | [handlers/notices.go:18](file:///home/learn2earnlab/Richsteve-website/backend/handlers/notices.go#L18) | `handlers.NewNoticeHandler(db)` (L218) | `*sql.DB` field |
| `RoyaltyHandler` | [handlers/royalty.go:18](file:///home/learn2earnlab/Richsteve-website/backend/handlers/royalty.go#L18) | `handlers.NewRoyaltyHandler(db)` (L219) | `*sql.DB` field |
| `GalleryHandler` | [handlers/gallery.go:18](file:///home/learn2earnlab/Richsteve-website/backend/handlers/gallery.go#L18) | `handlers.NewGalleryHandler(db)` (L220) | `*sql.DB` field |
| `PasswordResetHandler` | [handlers/password_reset.go:25](file:///home/learn2earnlab/Richsteve-website/backend/handlers/password_reset.go#L25) | `handlers.NewPasswordResetHandler(db)` (L221) | `*sql.DB` field |
| `AdmissionDocumentHandler` | [handlers/admission_documents.go:20](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_documents.go#L20) | `&handlers.AdmissionDocumentHandler{DB: db}` (L222) | `*sql.DB` field |
| `AccountActivationHandler` | [handlers/account_activation.go:24](file:///home/learn2earnlab/Richsteve-website/backend/handlers/account_activation.go#L24) | `handlers.NewAccountActivationHandler(db)` (L223) | `*sql.DB` field |
| `NotificationOutboxHandler` | [handlers/notification_outbox.go:17](file:///home/learn2earnlab/Richsteve-website/backend/handlers/notification_outbox.go#L17) | `handlers.NewNotificationOutboxHandler(db)` (L224) | `*sql.DB` field |

**Verification:** No handler allocates an internal `sql.Open()`, `ConnectDB()`, or `OpenDB()`.

---

## 3. Middleware and Service Pool Reuse

### 3.1 Middleware Analysis
- **`middleware.RequireStudentOnboardingComplete(db)`** ([middleware/auth.go:142](file:///home/learn2earnlab/Richsteve-website/backend/middleware/auth.go#L142)):  
  Receives `db *sql.DB` directly from route wiring in `main.go`. Executes:
  `SELECT COALESCE(avatar_path, ''), is_first_login FROM students WHERE id = $1` on student requests. Reuses the shared pool.
- **`middleware.AuthMiddleWare(db)`** ([middleware/auth.go:108](file:///home/learn2earnlab/Richsteve-website/backend/middleware/auth.go#L108)):  
  Accepts `db *sql.DB` as a parameter, but delegates token validation to `helpers.ValidateToken(token)`. `ValidateToken` accesses the package-level `sessionDB` set during startup by `helpers.SetSessionDB(db)`. No new pool is created.
- **`handlers.Health(db)`** ([handlers/health.go:30](file:///home/learn2earnlab/Richsteve-website/backend/handlers/health.go#L30)):  
  Injected with `db *sql.DB` in [main.go:494](file:///home/learn2earnlab/Richsteve-website/backend/main.go#L494). Invokes `db.PingContext(ctx)` on the shared pool.

### 3.2 Services Analysis
- **`services.ResultService`** ([services/result_service.go:34](file:///home/learn2earnlab/Richsteve-website/backend/services/result_service.go#L34)):  
  Accepts `db *sql.DB` upon instantiation in `NewResultService(db)`.
- **`services.ParentService`** ([services/parent_service.go:22](file:///home/learn2earnlab/Richsteve-website/backend/services/parent_service.go#L22)):  
  Accepts `db *sql.DB` in `NewParentService(db)`.
- **`services.NotificationService`** ([services/notification_service.go:32](file:///home/learn2earnlab/Richsteve-website/backend/services/notification_service.go#L32)):  
  Accepts `db *sql.DB` in `NewNotificationService(db)`.

All services cleanly accept and reuse the shared pool pointer.

---

## 4. Connection Lifecycle & Hygiene Trace

When a request executes against `*sql.DB`:
1. `Query`, `QueryRow`, or `Exec` retrieves a connection from the pool.
2. If all connections in the pool are busy and the count is below `MaxOpenConns`, a new connection is established with Neon.
3. Once the query concludes and `rows.Close()` is called, the connection is returned to the pool for reuse.

### 4.1 Rows Closure Verification
Static grep analysis of all `db.Query(...)` calls across the codebase showed that `defer rows.Close()` or inline `rows.Close()` is systematically employed. For example:
- [handlers/parents.go:117](file:///home/learn2earnlab/Richsteve-website/backend/handlers/parents.go#L117): `defer resultRows.Close()`
- [handlers/pages.go:817](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go#L817): `defer rows.Close()`
- [handlers/notices.go:88](file:///home/learn2earnlab/Richsteve-website/backend/handlers/notices.go#L88): `defer rows.Close()`
- [services/result_service.go:222](file:///home/learn2earnlab/Richsteve-website/backend/services/result_service.go#L222): `defer subjectRows.Close()`

No unclosed `*sql.Rows` leaks were identified.

### 4.2 Transaction Rollback & Commit Hygiene
All transactions inspected follow the standard Go defensive pattern:
```go
tx, err := db.BeginTx(ctx, nil)
if err != nil { return err }
defer tx.Rollback() // Safe no-op if tx.Commit() succeeds
...
return tx.Commit()
```
Examples:
- [handlers/admission_notifications.go:318](file:///home/learn2earnlab/Richsteve-website/backend/handlers/admission_notifications.go#L318): `defer tx.Rollback()` in `deliverOneOutboxMessage`.
- [handlers/registration.go:502](file:///home/learn2earnlab/Richsteve-website/backend/handlers/registration.go#L502): `defer tx.Rollback()` in registration approval.

No abandoned open transactions were detected.

---

## 5. Summary Finding on Pool Reuse

| Question | Audit Finding | Evidence |
|---|---|---|
| Is connection pooling implemented correctly? | **Yes** | Uses Go standard `database/sql` backed by `pgx/v5`. |
| Is the same pool reused across the backend? | **Yes** | Injected from `main.go:92` across all 25 handlers, middleware, and services. |
| Are rogue connection pools created? | **No** | Zero occurrences of `sql.Open`, `pgx.Connect`, or `pgxpool.New` in handlers or background workers. |
| Are connections leaking? | **No** | Rows and transactions are consistently closed. |
| Why did quota exhaust? | **Query Frequency** | The single pool is used by background jobs and health checks that query PostgreSQL around the clock, keeping Neon compute awake. |
