# Phase 31 — Academic Management System Corrections

**Project:** Richsteve Academy (RCCU) School Management System  
**Document:** Academic Workflow, Class/Subject Teacher Separation, Continuous Assessment, and Result Publication  
**Location:** [`backend/handlers/continuous_assessment.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/continuous_assessment.go), [`backend/handlers/result.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/result.go), [`backend/services/result_service.go`](file:///home/learn2earnlab/Richsteve-website/backend/services/result_service.go), [`frontend/react/src/AcademicManagement.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AcademicManagement.tsx)  

---

## 1. Role and Responsibility Separation

In RCCU, **Teacher** is the single authentication and database role (`role = 'teacher'`). Teachers can be dynamically assigned two distinct operational duties:

```
                            +--------------------+
                            |   TEACHER ACCOUNT  |
                            |   (role = 'teacher')|
                            +---------+----------+
                                      |
         +----------------------------+----------------------------+
         |                                                         |
         v                                                         v
+-------------------------------+                         +-------------------------------+
|     CLASS TEACHER DUTIES      |                         |    SUBJECT TEACHER DUTIES     |
| (Table: class_teacher_assign) |                         | (Table: teacher_assignments)  |
+-------------------------------+                         +-------------------------------+
| - Oversees 1 assigned class   |                         | - Teaches specific subjects   |
| - Views class roster & streaks|                         |   across one or more classes  |
| - Compiles term result sheets |                         | - Records CA scores (0 - 30)  |
| - Publishes class results     |                         | - Records exam scores (0 - 70)|
| - Records morning/closing att.|                         | - Unassigned subjects read-only|
+-------------------------------+                         +-------------------------------+
```

---

## 2. Continuous Assessment (CA) and Grading Corrections

### A. Strict Score Limits
- **CA Score:** Range $[0, 30]$ (Maximum **30**).
- **Exam Score:** Range $[0, 70]$ (Maximum **70**).
- **Total Score:** Maximum **100** ($CA + Exam$).

### B. Code Remediation Performed
1. In [`backend/handlers/continuous_assessment.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/continuous_assessment.go#L283-L287), updated `SaveStudentCAScore`:
   ```go
   // Validate score bounds: CA maximum is 30 in RCCU standard grading
   if req.CAScore < 0 || req.CAScore > 30 {
       writeJSONError(w, http.StatusBadRequest, "CA score must be between 0 and 30")
       return
   }
   ```
2. In [`frontend/react/src/AcademicManagement.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/AcademicManagement.tsx#L588-L605), updated input constraints:
   ```tsx
   <label htmlFor={`ca-score-${sub.subject_id}`}>
       CA Score (Max 30):
   </label>
   <input
       id={`ca-score-${sub.subject_id}`}
       type="number"
       min={0}
       max={30}
       step={0.5}
       disabled={!sub.is_editable || isBusy}
       value={caScores[sub.subject_id] ?? ''}
       onChange={e =>
           setCaScores({
               ...caScores,
               [sub.subject_id]: parseFloat(e.target.value) || 0,
           })
       }
   />
   ```

### C. Standard Official Grade Boundaries
Implemented in [`backend/services/result_service.go`](file:///home/learn2earnlab/Richsteve-website/backend/services/result_service.go#L55-L95):

| Score Range | Grade | Remark | Status |
| :--- | :---: | :--- | :--- |
| **75.0 – 100.0** | **A** | Excellent | Distinction |
| **65.0 – 74.9** | **B** | Very Good | Credit |
| **55.0 – 64.9** | **C** | Good | Credit |
| **40.0 – 54.9** | **D** | Pass | Pass |
| **0.0 – 39.9** | **E** | Fail | Needs Improvement |

---

## 3. Result Compilation, Publication & Fee Restrictions

1. **Compilation Guard:**
   - In [`backend/handlers/result.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/result.go#L630-L750), `PublishResults` can only be invoked by the assigned Class Teacher for that class.
   - Administrators and staff are prevented from directly clicking publish (returns `403 Forbidden`).
2. **Fee Restriction Enforcement:**
   - When a student or parent requests report cards via `/result/my-results` or `/parent/child-results`:
     ```go
     outstanding, err := services.OutstandingForStudent(h.DB, studentID)
     if err == nil && outstanding > 0 {
         writeJSONError(w, http.StatusForbidden, "You are unable to view your result. Contact the admin office for more details.")
         return
     }
     ```
   - Complete fee clearance is required before the official report card PDF or table displays.

