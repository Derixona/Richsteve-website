# RICHSTEVE ACADEMY — SQL QUERY PERFORMANCE & EFFICIENCY AUDIT

**Project:** Richsteve Academy School Management System  
**Auditor:** Senior Database Administrator & Application Performance Specialist  
**Date:** November 22, 2026  
**Scope:** Static SQL query analysis, index coverage evaluation, N+1 pattern identification, and compute optimization  
**Audit Status:** Complete — Static Inspection Across Handlers and Migrations

---

## 1. Executive Summary

While idle background queries are responsible for keeping Neon compute awake 24/7, query efficiency determines the CPU intensity and duration of active compute cycles. Inefficient queries, unindexed expressions, and N+1 query patterns increase compute load per request, causing higher CPU utilization and preventing the compute node from quickly returning to an idle state.

This audit analyzed all SQL queries in the Go backend, cross-referencing them against the database schema and indexes defined in `backend/migrations/*.sql`.

### Key Performance Findings
1. **Unindexed Date Truncations on `payments`:** Frequently executed queries on the dashboard use `date_trunc('month', date_paid) = ...`. Because `date_trunc` is a function call on a column, PostgreSQL cannot use the standard B-tree index on `date_paid`, forcing a sequential scan.
2. **N+1 Queries in Continuous Assessment:** The CA review endpoint ([handlers/continuous_assessment.go:463-490](file:///home/learn2earnlab/Richsteve-website/backend/handlers/continuous_assessment.go#L463-L490)) fetches subjects, then iterates over each subject executing an individual query joining `students` and `results`.
3. **N+1 Queries in Result Validation:** The publication readiness check ([services/result_service.go:251-265](file:///home/learn2earnlab/Richsteve-website/backend/services/result_service.go#L251-L265)) executes a loop running individual `COUNT(DISTINCT ...)` queries for each subject.
4. **Admin Dashboard Fan-Out:** Loading `/admin/dashboard` executes **over 12 individual queries**, including 6 sequential `COUNT(*)` statements and an unbounded select across all teachers.
5. **Audience Filter Missing in Notice Count:** The total count query on `notices` does not apply the user's audience filter, resulting in an inaccurate count and redundant scans.

---

## 2. Identified Inefficient Query Patterns

### 2.1 Unindexed Function Expressions on `payments`

#### The Problem
In [backend/handlers/pages.go:568](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go#L568) (`feeCollectionMonthQuery`):
```sql
SELECT to_char(m, 'Mon YYYY'), to_char(m, 'Mon'), COALESCE(SUM(p.amount_paid), 0)
FROM generate_series(
    date_trunc('month', NOW()) - INTERVAL '11 months',
    date_trunc('month', NOW()),
    INTERVAL '1 month'
) AS m
LEFT JOIN payments p
    ON date_trunc('month', p.date_paid) = m
    AND p.payment_status = 'success'
    AND p.approval_status = 'approved'
GROUP BY m
ORDER BY m
```
And in [backend/handlers/pages.go:639](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go#L639) (`dashboardReceiptsQuery`):
```sql
SELECT
    COALESCE(SUM(amount_paid) FILTER (
        WHERE approval_status = 'approved'
        AND date_trunc('month', date_paid) = date_trunc('month', NOW())
    ), 0),
    COALESCE(SUM(amount_paid) FILTER (WHERE approval_status = 'pending'), 0)
FROM payments
WHERE payment_status = 'success'
```

#### Why This Causes High Compute
Migration `001_core_tables.sql:94` defines `CREATE INDEX idx_payments_date_paid ON payments (date_paid)`. However, wrapping `date_paid` inside `date_trunc('month', p.date_paid)` completely disables the B-tree index. For every month in the generated series, PostgreSQL must scan the entire `payments` table and compute `date_trunc` on every row.

#### Optimized Query Design (Sargable Range Query)
Rewriting the predicate to a range query allows PostgreSQL to perform an **Index Range Scan**:
```sql
-- For dashboardReceiptsQuery:
SELECT
    COALESCE(SUM(amount_paid) FILTER (
        WHERE approval_status = 'approved'
        AND date_paid >= date_trunc('month', NOW())
        AND date_paid < date_trunc('month', NOW()) + INTERVAL '1 month'
    ), 0),
    COALESCE(SUM(amount_paid) FILTER (WHERE approval_status = 'pending'), 0)
FROM payments
WHERE payment_status = 'success'
```

---

### 2.2 N+1 Query Pattern: Continuous Assessment Review

#### The Problem
In [backend/handlers/continuous_assessment.go:437-490](file:///home/learn2earnlab/Richsteve-website/backend/handlers/continuous_assessment.go#L437-L490):
```go
// 1. First query: fetch subjects for class
subRows, err := h.DB.Query(`SELECT s.id, s.name FROM subjects s ... WHERE cs.class_id = $1`, classID)
...
// 2. Loop over each subject:
for _, sh := range classSubjects {
    rows, err := h.DB.Query(`
        SELECT s.id, s.full_name, s.reg_number,
               COALESCE(r.ca_score, 0), COALESCE(r.exam_score, 0), ...
        FROM students s
        LEFT JOIN results r ON r.student_id = s.id 
               AND r.subject = $1 
               AND r.session = $2 
               AND r.term = $3
        WHERE s.class = $4 AND s.status = 'active'
        ORDER BY s.full_name
    `, sh.Name, sessionName, termName, className)
    ...
}
```

#### Impact
If a class offers 15 subjects, this handler executes **1 initial query + 15 sequential subject queries = 16 queries**. Each query involves a table join and sorting.

#### Optimized Query Design
A single query can fetch all CA review records for all subjects in the class:
```sql
SELECT 
    s.id AS subject_id, s.name AS subject_name,
    st.id AS student_id, st.full_name, st.reg_number,
    COALESCE(r.ca_score, 0) AS ca_score,
    COALESCE(r.exam_score, 0) AS exam_score,
    COALESCE(r.total_score, 0) AS total_score,
    COALESCE(r.grade, '—') AS grade,
    COALESCE(r.entered_by, 'Not entered') AS entered_by,
    CASE 
        WHEN r.is_published = TRUE THEN 'published'
        WHEN r.id IS NOT NULL THEN 'prepared'
        ELSE 'draft'
    END AS status
FROM subjects s
JOIN class_subjects cs ON cs.subject_id = s.id AND cs.class_id = $1
CROSS JOIN students st
LEFT JOIN results r ON r.student_id = st.id 
       AND r.subject = s.name 
       AND r.session = $2 
       AND r.term = $3
WHERE st.class = $4 AND st.status = 'active'
ORDER BY s.name, st.full_name;
```
This reduces 16 database round trips to **1 single query**.

---

### 2.3 N+1 Query Pattern: Result Completion Validation

#### The Problem
In [backend/services/result_service.go:251-265](file:///home/learn2earnlab/Richsteve-website/backend/services/result_service.go#L251-L265):
```go
for _, subject := range classSubjects {
    resultCount := 0
    if err := q.QueryRow(`
        SELECT COUNT(DISTINCT r.student_id) FROM results r
        JOIN students s ON s.id = r.student_id
        WHERE r.class = $1 AND r.session = $2 AND r.term = $3 AND r.subject = $4
          AND s.class = $1 AND s.status = 'active'
    `, className, sessionName, termName, subject).Scan(&resultCount); err != nil {
        return false, 0, nil, fmt.Errorf("count results: %w", err)
    }
    if resultCount < studentCount {
        missingSubjects = append(missingSubjects, subject)
    }
}
```

#### Optimized Query Design
Compute all subject counts in one aggregate query:
```sql
SELECT r.subject, COUNT(DISTINCT r.student_id)
FROM results r
JOIN students s ON s.id = r.student_id
WHERE r.class = $1 AND r.session = $2 AND r.term = $3
  AND s.class = $1 AND s.status = 'active'
GROUP BY r.subject;
```
The Go service can then compare the returned map against `classSubjects` in memory.

---

### 2.4 Admin Dashboard Query Fan-Out

In [backend/handlers/pages.go:747-890](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go#L747-L890):
Every time an administrator navigates to or refreshes `/admin/dashboard`:
1. 6 separate `SELECT COUNT(*)` queries executed sequentially in a slice loop ([pages.go:763](file:///home/learn2earnlab/Richsteve-website/backend/handlers/pages.go#L763)).
2. `countPaymentsAwaitingApproval(db)` (1 query).
3. `services.TotalAmountPaid(db)` (1 query).
4. `SELECT ... FROM students ... LIMIT 5` (1 query).
5. `SELECT id, full_name, subject, COALESCE(avatar_path, ''), is_present FROM teachers` (1 full table scan, no `LIMIT`).
6. `loadFeeCollection(db)` (1 query with generate_series join).
7. `loadClassPopulation(db)` (1 query with group by).
8. `dashboardReceiptsQuery` (1 query).
9. `currentSessionName(db)` (1 query).
10. `currentTermName(db)` (1 query).

**Total:** 15 database queries per dashboard page load!

#### Optimization Opportunity
Combine the 6 independent count queries into a single multi-column aggregation:
```sql
SELECT
    (SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active'),
    (SELECT COUNT(*) FROM teachers),
    (SELECT COUNT(*) FROM parents),
    (SELECT COUNT(*) FROM teachers WHERE is_present = true),
    (SELECT COUNT(*) FROM students WHERE role = 'student' AND created_at >= NOW() - INTERVAL '7 days'),
    (SELECT COUNT(*) FROM students WHERE status = 'pending');
```
This collapses 6 round trips into **1 round trip**.

---

## 3. Index Coverage & Recommendations

| Table | Recommended Index | Justification |
|---|---|---|
| `payments` | Range query refactoring (or Expression Index on `date_trunc('month', date_paid)`) | Eliminates sequential scan on monthly fee collection chart and receipts summary. |
| `students` | `CREATE INDEX idx_students_roll ON students (role, status, class)` | Speeds up `classPopulationQuery` and dashboard active student counts. |
| `teachers` | Add pagination / `LIMIT 20` to dashboard attendance preview | Prevents full table scan as faculty size expands. |
| `notices` | Include `audience` in `total` count query | Synchronizes pagination count with filtered results and prevents full active notice scan. |
