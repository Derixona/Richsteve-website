# RCCU Digital Noticeboard Implementation Report
**Richsteve Academy (RCCU) School Management System**  
*Phase 21: Full-Stack Digital School Noticeboard Architectural Blueprint & Implementation*

---

## 1. Executive Summary

Phase 21 establishes a unified, accessible, and realistic **Digital School Noticeboard** for Richsteve Academy (RCCU). Designed around a tactile bulletin board aesthetic with realistic pastel sticky-paper cards, metallic pushpins, organic rotations, and a prominent brush-script heading, the noticeboard serves all school stakeholders:
- **Administrators**: Complete publishing, editing, archiving, and deletion authority across all announcements.
- **Teachers**: Authoring official classroom and departmental notices, with editing/deletion rights over their own posts.
- **Students**: Reading school events, sports announcements, timetables, and academic guidelines.
- **Parents**: Reviewing PTA notices, term calendars, fee clearance instructions, and general administrative updates.
- **Administrative Staff**: Tracking internal administrative notices and school news.

In strict compliance with RCCU architectural guidelines, **no unapproved database migrations or schema alterations have been applied to PostgreSQL**. This document presents the comprehensive database schema proposal, Go backend API design, security specifications, and completed React 19 frontend integration for explicit stakeholder review and approval.

---

## 2. Visual Design & Frontend Architecture

The noticeboard frontend has been implemented in [`frontend/react/src/Noticeboard.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/Noticeboard.tsx), styled in [`frontend/react/src/styles.css`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/styles.css), and integrated into the portal navigation in [`frontend/react/src/portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx).

### 2.1. Sticky-Paper Card System (6 Cards Visible Per Page)
- **Grid Layout**:
  - **Desktop (>= 1100px)**: 3 columns × 2 rows = exactly 6 cards per view.
  - **Tablet (680px - 1099px)**: 2 columns × 3 rows = 6 cards per view.
  - **Mobile (< 680px)**: 1 column × 6 rows = 6 cards per view.
- **Curated Pastel Palette & Organic Rotations**:
  To emulate an authentic physical bulletin board, the 6 card positions cycle through soft pastel shades with subtle natural inclinations:
  1. **Slot 1 (Pastel Yellow)**: `#FFF9DB` (border: `#F5EEA8`, pin: `#D97706`, rotation: `-1.6°`)
  2. **Slot 2 (Pastel Blue)**: `#E7F5FF` (border: `#D0EBFF`, pin: `#0284C7`, rotation: `+1.4°`)
  3. **Slot 3 (Pastel Pink)**: `#FFF0F6` (border: `#FCC2D7`, pin: `#DB2777`, rotation: `-1.2°`)
  4. **Slot 4 (Pastel Green)**: `#EBFBEE` (border: `#D3F9D8`, pin: `#16A34A`, rotation: `+1.8°`)
  5. **Slot 5 (Pastel Purple)**: `#F3F0FF` (border: `#E5DBFF`, pin: `#7C3AED`, rotation: `-1.4°`)
  6. **Slot 6 (Pastel Orange)**: `#FFF4E6` (border: `#FFE8CC`, pin: `#EA580C`, rotation: `+1.2°`)

- **Interactive Hover Physics**:
  Cards lift upward (`translateY(-8px)`), straighten to `rotate(0deg)`, scale subtly (`scale(1.02)`), and cast a soft diffused shadow (`box-shadow: 0 18px 36px -4px rgba(0, 32, 69, 0.14)`).

### 2.2. Decorative 3D Pushpins
Each card features a centered vector pushpin (`<Pushpin />`) rendered with SVG geometry:
- Fine steel needle insertion line (`#64748B`, stroke width `2.5px`).
- Dark plastic base rim (`#334155`).
- Conical plastic body matching the card's accent color.
- Metallic specular highlight (`#FFFFFF` with `0.65` opacity) and curvature sheen.
- Integrated drop-shadow filter (`dx=1`, `dy=3`, `stdDeviation=2`).

### 2.3. Brush Heading & Brand Typography
- **Heading**: Large brush handwritten script reading `"Notice Board"` in RCCU Navy (`#002045`), rendered in Google Font `'Caveat Brush'` (`clamp(2.8rem, 5vw, 4.2rem)`).
- **Decorative Accent**: Subtle Academic Gold (`#FED65B`) curved brush underline stroke immediately underneath.
- **Subtitle**: `"Stay informed. Stay connected."` in muted slate (`#43474e`).

### 2.4. Card Structure & Content
Each card displays:
1. **Header**: Category tag (`Academic`, `Event`, `Sports`, `Holiday`, `Important`, `General`) and formatted publication date.
2. **Subject/Title**: Prominent Montserrat semi-bold heading clamped to 2 lines.
3. **Snippet**: Multi-line excerpt clamped to 3 lines with ellipsis.
4. **Footer**:
   - Author signature block: Full name (`author_name`) and official role (`author_role`).
   - Action controls: Direct "Read notice →" trigger; for authorized publishers, Edit and Delete icons.

### 2.5. Modals & Interactive Flows
- **Detail Modal (Paper-Expansion Sheet)**:
  Clicking any card opens a paper-styled modal overlay presenting the complete announcement text, category badge, target audience, publication timestamp, and verified RCCU official seal with author signature.
- **Post Notice Editor Modal**:
  Available to Administrators and Teachers. Includes input validation for:
  - Subject / Title (required)
  - Category selection
  - Target Audience (`All School Community`, `Students Only`, `Parents Only`, `Teachers Only`, `Administrative Staff`)
  - Full notice text (required)
  - Optional expiration date
  - Immediate publication vs. draft state
  - Certified author preview banner derived from the authenticated session.

### 2.6. Pagination & Cork Empty State
- **Pagination**: Strict 6-item pagination with Previous/Next controls and numerical page pills.
- **Empty State**: Displays an illustrated pinned memo on a bulletin board texture stating *"Notice Board is Currently Clear"* and inviting authorized staff to post the first notice.

---

## 3. Database Architecture Proposal (Pending Approval)

To support the noticeboard without disturbing existing tables, academic grading logic, or past migrations, we propose an additive migration:  
`backend/migrations/025_school_noticeboard.sql`

### 3.1. Proposed SQL Schema

```sql
-- Migration 025: Create School Notices Table for Richsteve Academy Digital Noticeboard
CREATE TABLE IF NOT EXISTS school_notices (
    id SERIAL PRIMARY KEY,
    subject VARCHAR(255) NOT NULL,
    content TEXT NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT 'General',
    audience VARCHAR(32) NOT NULL DEFAULT 'all', -- 'all', 'students', 'parents', 'teachers', 'staff'
    status VARCHAR(32) NOT NULL DEFAULT 'published', -- 'published', 'draft', 'archived'
    author_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    author_name VARCHAR(128) NOT NULL,
    author_role VARCHAR(64) NOT NULL,
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Performance and Query Optimization Indexes
CREATE INDEX IF NOT EXISTS idx_school_notices_status_created 
    ON school_notices (status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_school_notices_audience 
    ON school_notices (audience);

CREATE INDEX IF NOT EXISTS idx_school_notices_author 
    ON school_notices (author_id);
```

### 3.2. Column Specifications & Constraints
| Column Name | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id` | `SERIAL` | `PRIMARY KEY` | Auto-incrementing unique identifier |
| `subject` | `VARCHAR(255)` | `NOT NULL` | Announcement title/subject |
| `content` | `TEXT` | `NOT NULL` | Formatted announcement body |
| `category` | `VARCHAR(64)` | `NOT NULL`, default `'General'` | Category tag (Academic, Event, Sports, etc.) |
| `audience` | `VARCHAR(32)` | `NOT NULL`, default `'all'` | Target audience filter |
| `status` | `VARCHAR(32)` | `NOT NULL`, default `'published'` | Visibility status (`published`, `draft`, `archived`) |
| `author_id` | `INTEGER` | `NOT NULL REFERENCES users(id)` | User ID of the publishing staff member |
| `author_name` | `VARCHAR(128)` | `NOT NULL` | Author's verified display name |
| `author_role` | `VARCHAR(64)` | `NOT NULL` | Author's certified role (Administrator, Teacher) |
| `pinned` | `BOOLEAN` | `NOT NULL`, default `FALSE` | High-priority sticky notice flag |
| `expires_at` | `TIMESTAMP WITH TIME ZONE` | Nullable | Optional automatic archiving timestamp |
| `created_at` | `TIMESTAMP WITH TIME ZONE` | `NOT NULL DEFAULT CURRENT_TIMESTAMP` | Initial publication timestamp |
| `updated_at` | `TIMESTAMP WITH TIME ZONE` | `NOT NULL DEFAULT CURRENT_TIMESTAMP` | Last modification timestamp |

### 3.3. Rollback Strategy
```sql
-- Down Migration 025
DROP INDEX IF EXISTS idx_school_notices_author;
DROP INDEX IF EXISTS idx_school_notices_audience;
DROP INDEX IF EXISTS idx_school_notices_status_created;
DROP TABLE IF EXISTS school_notices;
```

---

## 4. Go Backend Architecture Proposal (Pending Approval)

### 4.1. Model Definition (`backend/models/notice.go`)

```go
package models

import "time"

type SchoolNotice struct {
    ID         int        `json:"id"`
    Subject    string     `json:"subject"`
    Content    string     `json:"content"`
    Category   string     `json:"category"`
    Audience   string     `json:"audience"` // "all", "students", "parents", "teachers", "staff"
    Status     string     `json:"status"`   // "published", "draft", "archived"
    AuthorID   int        `json:"author_id"`
    AuthorName string     `json:"author_name"`
    AuthorRole string     `json:"author_role"`
    Pinned     bool       `json:"pinned"`
    ExpiresAt  *time.Time `json:"expires_at,omitempty"`
    CreatedAt  time.Time  `json:"created_at"`
    UpdatedAt  time.Time  `json:"updated_at"`
}

type NoticeListResponse struct {
    Notices    []SchoolNotice `json:"notices"`
    TotalCount int            `json:"total_count"`
    Page       int            `json:"page"`
    PageSize   int            `json:"page_size"`
    TotalPages int            `json:"total_pages"`
}
```

### 4.2. REST Endpoints Specification

| Method | Endpoint | Allowed Roles | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/notices` | All authenticated users | Returns paginated notices (limit 6). Audience-filtered based on user role. |
| `GET` | `/api/notices/{id}` | All authenticated users | Fetches a single notice by ID. |
| `POST` | `/api/notices` | `admin`, `teacher` | Creates a new notice. Author ID, name, and role derived server-side. |
| `PUT` | `/api/notices/{id}` | `admin`, author `teacher` | Updates an existing notice. Non-admin teachers can only update their own. |
| `DELETE`| `/api/notices/{id}` | `admin`, author `teacher` | Deletes a notice. Non-admin teachers can only delete their own. |

### 4.3. Server-Side Security & Author Derivation
- **No Client Trust for Identity**: The client payload does **not** determine `author_id`, `author_name`, or `author_role`. The Go handler extracts the verified `claims.UserID` and `claims.Role` from the cryptographically verified JWT / session cookie.
- **Ownership Verification on Mutation**:
  ```go
  if userRole != "admin" {
      var ownerID int
      err := db.QueryRow("SELECT author_id FROM school_notices WHERE id = $1", noticeID).Scan(&ownerID)
      if err != nil || ownerID != userID {
          http.Error(w, "Forbidden: you can only edit notices you authored", http.StatusForbidden)
          return
      }
  }
  ```
- **XSS & Content Sanitization**: Subject and body text are sanitized before persistence.

---

## 5. Portal Navigation & Route Integration

In [`frontend/react/src/portal.tsx`](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/portal.tsx), the sidebar navigation menu now includes `Noticeboard`:
- **Admin**: `['Noticeboard', 'noticeboard']` (placed beside Feedback/Settings)
- **Staff**: `['Noticeboard', 'noticeboard']`
- **Teacher**: `['Noticeboard', 'noticeboard']`
- **Student**: `['Noticeboard', 'noticeboard']`
- **Parent**: `['Noticeboard', 'noticeboard']` (and existing `/parent/news` cleanly routes to `<Noticeboard />`)

When accessing any role's noticeboard path (e.g. `/admin/noticeboard`, `/parent/news`), the workspace dynamically renders `<Noticeboard />` with role-aware controls.

---

## 6. Verification & Automated Test Status

### 6.1. React Frontend Test Suite
- Executed `npm test --prefix frontend/react`.
- **Result**: **32 out of 32 tests passing** (including comprehensive Phase 21 test verifying 6-card grid, pastel palette, pushpin SVG, brush typography, RBAC permissions, detail/edit modals, and portal routing).
- Executed `npm run build --prefix frontend/react`: **0 errors, TypeScript strict compilation succeeded**.

### 6.2. Go Backend Test Suite
- Executed `cd backend && go test -count=1 ./...`.
- **Result**: **100% of existing backend test suites pass with zero regressions**.

---

## 7. Action Required: Stakeholder Approval

Under RCCU project governance rules:
> **"Before introducing new database tables, migrations, or backend business logic, present the proposed changes for approval. Do not execute unapproved schema changes."**

Please review this proposal and confirm if you approve proceeding with:
1. Creating migration `backend/migrations/025_school_noticeboard.sql`
2. Implementing Go backend model `backend/models/notice.go` and handlers `backend/handlers/notice.go`
3. Registering the `/api/notices` REST endpoints in `backend/main.go`
