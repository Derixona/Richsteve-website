# Parent portal

**Evidence labels:** EXISTING means confirmed in the current working-tree source; PARTIAL means a visible shell, API-only capability or observed mismatch; PROPOSED means design guidance, not implemented functionality. This is a static source review, not a live-service test. Use fictional data only in Figma. Source paths are repository-relative.

Each page specification inherits its shared shell and authorization rules below. Where no page-specific form, table, filter or modal is listed, none was found; global navigation and setup/confirmation dialogs are documented separately.

## Scope and permissions

Parents have four page URLs but three distinct templates, including the student results template. Parent-child relationships are many-to-many and checked server-side. Parents cannot self-link children, enter results or initialize payments. Their existing financial view is a first-child balance summary and linked-child payment read APIs, not a complete family billing portal.

## EXISTING — navigation and shared behavior

Dashboard; My Children; Child Results; School News; Logout. No Settings or Payments sidebar destination exists.

Source: `frontend/templates/dashboard-layout.html`, `frontend/static/js/dashboard.js`, `backend/middleware/auth.go`. The shared shell has school logo, role-specific sidebar, active link, profile card, mobile hamburger/drawer, skip-to-content link and logout. Account setup uses a password/photo modal when server flags require it; see AUTHENTICATION.md. Page guards return 401/403 JSON before rendering; client scripts also redirect missing stored sessions to login. There is no dedicated designed error page.

## Parent Dashboard and My Children (shared view)

**EXISTING — page and purpose.** Parent-linked child overview; both Dashboard and My Children URLs render this same body.

**Page URLs / authorized role:** `GET /parent/dashboard`, `GET /parent/children` — parent.

**Source:** `frontend/templates/parent/dashboard.html`; `PageHandler.ParentDashboard`, `PageHandler.ParentChildren` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** My Children table Name, Reg Number, Class shows all links. Summary cards and recent result table describe the first linked child, explicitly naming that child when multiple exist. Payment status and outstanding derive from that child’s current fee balance; Current Session; static latest-news empty panel. Links to child results and school news.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** Static table headers: Name; Reg Number; Class; Subject; Score; Grade. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** No child linked: contact office. No published results; fee unavailable versus no-fees/paid/unpaid states. No inline child creation or linking. Relationship query errors return a page error, not a false empty family.

**Related backend routes.** GET /parent/dashboard; GET /parent/children; linked children and fee balance loaded server-side.

**PARTIAL — limits and mismatches.** My Children is an alias, not a distinct child detail interface. No dashboard switcher for fee summary, parent checkout, payment history page, student attendance or dedicated parent settings page.

**PROPOSED — responsive requirements and UI/UX improvements.** Propose a persistent child selector shared with results, but per-child fee data support must be wired before claiming it works. On mobile stack child identities and keep summary scope explicit; never imply first-child totals represent the whole family. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## Child Results

**EXISTING — page and purpose.** Read and print published academic results; shared student/parent template with ownership-specific API.

**Page URLs / authorized role:** `GET /parent/result` — parent.

**Source:** `frontend/templates/student/result.html`; `PageHandler.ParentResult` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Student sees own results; parent selects linked child. Table Subject, CA, Exam, Total, Grade, Session, Term; publication summary and term-to-print selector; Print Result creates a printable report sheet with student identity, scores, summary, rank when provided and term admin remark.

**EXISTING — form controls.** `printTermSelect` (select, disabled)

**EXISTING — labels and table columns.** Labels: Term to print. Static table headers: Subject; CA; Exam; Total; Grade; Session; Term. 

**EXISTING — buttons, filters and search.** Source button labels: Linked child name (class); Print Result. Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Loading results; no published results; no linked children; fetch error; print disabled until available. Parent selection reloads child-scoped result data. Server never returns draft results through these endpoints.

**Related backend routes.** GET /result/my-results (student); GET /result/child-results?child_id= (parent); /result/my is a guarded compatibility alias.

**PARTIAL — limits and mismatches.** No edit, result appeal, downloadable signed PDF service or full progression history page. Browser print can save PDF but is not a server-generated certificate.

**PROPOSED — responsive requirements and UI/UX improvements.** Group results by session/term and keep print context explicit. Use readable print typography and pagination; mobile term selector and contained score-table scrolling. Keep child identity visible throughout parent use. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## School News

**EXISTING — page and purpose.** Parent School News placeholder page.

**Page URLs / authorized role:** `GET /parent/news` — parent.

**Source:** `frontend/templates/parent/news.html`; `PageHandler.News` in `backend/handlers/pages.go`.

**EXISTING — sections, interactions, actions and dialogs.** Page intro, No new updates chip, Latest Updates card and fixed no-announcements message. Shared parent navigation only.

**EXISTING — form controls.** No page-body input form. Dynamic/modal inputs, if any, are described above.

**EXISTING — labels and table columns.** No static table header; dynamic tables/cards, where present, are described above. 

**EXISTING — buttons, filters and search.** Page-specific filters/actions are described above; no additional filter or search workflow is implied.

**EXISTING — validation, errors, loading and empty states.** Static empty state; no fetch, article action, search, category, pagination or editor.

**Related backend routes.** GET /parent/news.

**PARTIAL — limits and mismatches.** No news storage/feed/publishing route supports this page. Public events/news and student notice board are likewise not a functioning CMS.

**PROPOSED — responsive requirements and UI/UX improvements.** Design the current empty state clearly. News cards/article layouts may be future frames marked PROPOSED and must not be counted as existing pages. Use the shared states and accessibility contract in DESIGN_SYSTEM.md.

## EXISTING — ownership and multi-child behavior

`parent_children` supports multiple children per parent and multiple parent links per student. Main Admin’s parent modal and office parent registration manage links. Parent self-registration or self-link is not available. Parent detail/child-list endpoints restrict parent callers to their own ID; result/payment requests check linked child ownership.

Dashboard and My Children both render `parent/dashboard.html` through `renderParentDashboard`. All children appear in its table, while summary cards and recent results use the first linked child. Child Results uses a picker and GET /result/child-results?child_id= for whichever linked child is selected. Changing a result picker does not change the dashboard’s first-child fee scope. No-child and no-published-result are distinct states.

## PARTIAL — finance, attendance, notification and account boundaries

| Area | Confirmed implementation | Missing interface / limitation |
|---|---|---|
| Fees | First-child paid/unpaid/no-fee/unavailable summary and outstanding | No family fee breakdown, fee selector or multi-child dashboard switcher |
| Payments | GET /payment/all for linked children; GET /payment/{id} checks relationship | No parent payment list page; /payment/initialize excludes parents |
| Receipts | Transactional notification/receipt code may notify linked parents | No receipt download screen or delivery guarantee |
| Results | Published linked-child scores and printable report | No draft access or result edit |
| Attendance | No student attendance feature found | Do not adapt teacher staff attendance into pupil attendance |
| News | School News and latest-news cards contain fixed empty text | No feed/editor/article route |
| Notifications | Email and optional consent-based SMS infrastructure | No in-app inbox, push preferences or notification bell workflow |
| Account | First-login password/photo modal; PUT /change-password and POST /parent/avatar | No persistent Settings navigation/page after setup |

There is an older `ParentHandler.GetParentDashboard` function in `backend/handlers/parents.go`, but it is not registered as the rendered parent page in `backend/main.go`. Its payment-related code is not evidence of a hidden current parent payment interface. The actual page uses `PageHandler.ParentDashboard` and `parentDashboardView`.

## PROPOSED — parent design direction

Keep child identity visible on every result and financial summary. Distinguish a no-link support action from an empty result history. A child-focused dashboard with selector, fee detail and persistent account settings would improve usability, but those additions need explicit implementation and permission review; mark their frames PROPOSED. Do not expose Pay Now to parents against a student-only endpoint. Keep family views calm and readable on mobile, with large child-selection controls and printable reports that identify the selected child unambiguously.

