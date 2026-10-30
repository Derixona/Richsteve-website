# Design system and Figma direction

## Evidence contract

**EXISTING** is confirmed source styling or behavior. **PARTIAL** identifies implementation gaps or source-level design risks. **PROPOSED** is a redesign specification, not a claim about current implementation. Responsive findings below are static code observations; no browser screenshot audit or device usability test was performed in this task.

## EXISTING — brand foundations

| Token / role | Current value | Evidence |
|---|---|---|
| Primary navy | #002045 | global.css --primary-color |
| Primary gold | #FED65B | global.css --secondary-color |
| Primary container | #1A365D | --primary-container |
| Gold text on pale gold | #735C00 | --secondary-dark |
| Surface | #F8F9FF | --surface |
| Raised card | #FFFFFF | --surface-raised |
| Surface container | #E6EEFF | --surface-container |
| Sunken surface | #F1F4FA | --surface-sunken |
| Main text | #0D1C2E | --on-surface / --text-color |
| Secondary text | #43474E | --on-surface-variant |
| Muted text | #74777F | --muted-color |
| Success | #1A7A4A | --success-color |
| Danger | #BA1A1A | --danger-color |
| Success surface / text | #DCFCE7 / #166534 | --success-surface / --success-on-surface |
| Warning surface / text | #FEF9C3 / #854D0E | --warning-surface / --warning-on-surface |
| Neutral surface / text | #EEF2F7 / #475569 | --neutral-surface / --neutral-on-surface |
| Chart bar / emphasis | #1D3F6E / #C99A1E | --chart-bar / --chart-bar-emphasis |

Primary brand colors must remain unchanged. Logo: `frontend/static/assets/img/Rcculogo.png`. Neutral avatar: `frontend/static/assets/img/default-avatar.svg`. Public template assets and private uploaded avatars have different access rules; never use a real student photograph as a generic empty-avatar placeholder.

### Typography, spacing and geometry

EXISTING headings use Montserrat, body uses Inter, both with Segoe UI/sans-serif fallbacks. Type tokens: 0.72, 0.82, 0.98, 1.05, 1.25, 1.6, 2 and 2.6 rem. Weights 400, 500, 600, 700, 800; line-heights 1.2, 1.4, 1.6. Spacing scale: 4, 8, 12, 16, 24, 32, 48, 64, 96 px. Radius scale: .25, .5, .75, 1, 1.5 rem and full pills. Container max 1200 px, gutter 32 px, baseline header 84 px with component overrides. Sidebar baseline width 270 px.

Shadows progress from `0 1px 2px` to `0 18px 38px` in navy-tinted alpha. Layer tokens: base 1, header 20, drawer 1200, modal 2500, toast 3000. Focus ring baseline is 3 px with 2 px offset; dark contexts switch ring color. Source: `frontend/static/assets/css/global.css`, `dashboard.css`, `page.css`.

## EXISTING — layout families

| Family | Structure | Sources |
|---|---|---|
| Public marketing | School header/nav, large hero, content sections, shared branded/contact footer | layout.html; public/home.html; page.css |
| Standalone authentication | Login visual stage plus credential panel; standalone registration shell | public/login.html; public/register.html; login.css |
| Portal | Navy sidebar, role profile, topbar, main content, cards/grids/tables | dashboard-layout.html; dashboard.css |
| Office form | Main form card and guidance sidecard; conditional sections | admin/registration.html; admin/emails.html |
| Dense workspace | Context filters, status summary, table with inline or modal actions | teacher/score-entry.html; admin-staff/result-entry.html |
| Results print | Injected printable sheet, school/student identity, scores and remarks | notify.js buildResultSheet/printResultSheet; print.css |

## EXISTING — reusable component inventory

| Component | Confirmed variants / interactions | Figma treatment (PROPOSED) |
|---|---|---|
| Public header | Home anchor navigation, Login, Apply Now, mobile menu | Desktop/mobile instances; current section and keyboard focus |
| Portal sidebar | Five role menus; active link; profile card; close; logout; Admin feedback badge | Role property; expanded/collapsed/drawer states |
| Topbar | Page title, hamburger, contextual date/session/identity | Slot for optional context, wrap without clipping |
| Profile/avatar | Photo or neutral fallback, user/role label | Loading/error/placeholder variants without real data |
| Page intro | Pill, title, supporting copy, optional chips | Compact/full density variants |
| Card | Header/title/action, body, optional footer | Named content slots and consistent padding |
| Metric | Navy/neutral/success/danger styles, number and label | No fake number for unavailable data; scope subtitle |
| Button | Primary, small, secondary, destructive, disabled/loading | One sizing system; visible focus and busy labels |
| Field | Text/email/phone/password/number/date/select/textarea/file | Label, help, required, invalid, read-only, disabled states |
| Check/radio | Attendance, select all, SMS consent, rating, remember choice | Distinguish action switches from permission/consent choices |
| Search/filter | Client directory search; class filter; server feedback/date filters | Clear active filters and reset affordance |
| Table | Static and fetched data, row actions, empty colspan rows | Sticky identity/header when useful; contained horizontal scroll |
| Badge/chip | Academic status, admission state, fee/gateway/approval status | Text + icon/color; separate distinct business state vocabularies |
| Inline status | form-status success/error/info, aria-live | Persistent summary and contextual recovery action |
| Toast | showToast temporary feedback | Non-blocking, legible, no critical information solely in toast |
| Modal | openModal/showModal, small/large, body/footer, close/backdrop/Escape | Title, focus trap, return focus, scrollable body |
| Confirmation | confirmAction promise, confirm/cancel | Consequence, item identity and explicit action verb |
| Setup dialog | Password and photo steps, skip/defer states | Step-aware and honest about what remains incomplete |
| Score grid | CA/exam inputs, total/grade/remark preview, row/batch save | Dirty/saving/error/published locked variants |
| Result review | Completeness badges, missing scores, remark editor | Read-only marks with independently editable remark |
| Print selector | Session/term grouping and Print Result | Preview of chosen scope; print-safe layout |
| Child picker | Parent linked-child result buttons | Large targets; selected child remains visible |
| Class picker | Ordered tiles with active-student counts | Tile, selected detail and no-students variants |
| Timeline | Student registration/progression/departure history | Only observed history, no fabricated milestones |
| Chart | Fee monthly bars, population bars, subject scores, CA/exam | Visible scales, label scope, data-table equivalent |
| Photo uploader | File choice, preview, removal/upload, size/type error | Neutral preview, validation before request, clear saved state |
| Feedback rating | No rating plus 1–5 radio choices | Do not encode meaning only through star color |
| Payment checkout | Server-created Paystack transaction popup/hosted fallback | Separate external provider frame, returning/verification states |
| Empty-state block | Missing records/results/assignments/configuration | Use specific explanations; avoid generic No data everywhere |

Shared functions and interaction details: `frontend/static/js/notify.js`, `dashboard.js`, `register.js`. Icons are primarily inline SVG and a dashboard symbol/use sprite; some text/emoji and hamburger glyphs remain. No externally managed icon-library system is required by source.

## EXISTING — motion and accessibility behavior

Global durations are 120/180/200/300 ms and entrance 460 ms, with easing variables. Reduced-motion styles effectively remove animated durations/stagger. Login has a bundled Three.js character, skip-intro control, reduced-motion/static fallback, WebGL failure handling and state hooks for focus/loading/error/success. Footer SVG doodles use visibility/intersection logic and reduced-motion handling. Neither animation is a data or authorization requirement.

Shared modals manage focus trapping, Escape and return focus; shared setup modal also implements focus behavior. Dashboard has skip-to-content and navigation current-state attributes. Many status regions use role=status and aria-live. Source already contains several accessibility improvements; retain them rather than assuming the application has none.

## PARTIAL — responsive and consistency findings

| Source observation | Consequence / scope | PROPOSED treatment |
|---|---|---|
| dashboard.css has 880 px table minimum width and table-scroll helpers | Dense finance/result tables require scrolling; blanket compression destroys legibility | Scroll inside labelled table region; keep student identity/action visible |
| Numerous breakpoints in dashboard.css/page.css plus media.css | Repeated overrides make behavior vary between page families | Consolidate design decisions into named phone/tablet/desktop layouts while respecting content needs |
| Sidebar JS closes initially at ≤980 px; several CSS tiers exist | Drawer state and focus need testing at transition widths | Document drawer open/closed/keyboard behavior and resize acceptance cases |
| Parent tables and history table markup do not always wrap with table-scroll | Different overflow containment patterns | Standardize scroll wrapper and non-clipping card width |
| Home 480 px rules already scale long title, stack CTAs/statistics | Previous narrow-phone overflow has a source fix | Retain the fix; do not report it as an observed current visual failure |
| Payment reference and identity strings can be long | Rigid cells may exceed mobile viewport | Wrapping/copy control for proposed reference UI, with full value accessible |
| Timetable is an image | Text is not structured for mobile or assistive reading | Image zoom fallback now; structured schedule only after data implementation |
| Mark inputs can show zero for absent rows | Untouched entries may look intentionally scored | Proposed explicit unentered state and deliberate zero handling |
| Reused parent dashboard still titles My Children body as Parent Dashboard | Navigation expectations do not match destination content | Make alias relationship intentional or propose a distinct child directory using existing data |
| Mixed action copy: Result Entry vs Result Review, Graduated vs Archived, Prepare vs send | Users may misunderstand consequences | Unify copy without granting new capabilities |
| Some action handlers only reload after fetch without status checks | Failed actions can look like completion | Proposed persistent failure feedback and retry preserving context |
| Muted colors and small type are heavily used | Source alone does not establish contrast or readability compliance | Verify contrast at actual size; use navy text on gold, avoid gold body text on white |
| Native file accept attributes differ from actual image validation | Picker may offer unsupported image types | Match JPEG/PNG/GIF and size limit in all upload designs |

## PROPOSED — premium educational visual direction

Use navy for structural navigation and strong text, gold for selected states and focused calls to action, and mostly neutral surfaces for operational reading. Keep charts restrained and meaningful; use green/red only for semantic states. Give public pages more editorial whitespace and warmth; keep score grids efficient. Prefer one clear primary action per task region. Reduce heavy card shadows and decorative gradients where they compete with dense data.

Keep Montserrat/Inter to preserve identity and reduce migration cost. Proposed baseline: body 16 px/24 px, secondary 14 px/20 px, control labels 14–16 px, dashboard heading 28–32 px, public hero responsive 32–56 px. Do not shrink data labels to fit. Use the existing 4/8 spacing foundation with 16/24/32 px page/card rhythm, 12–16 px card radii and 44 px preferred interactive target height. These are design recommendations, not current measurements.

### Responsive frame contract

Create phone frames at 320 and 390 px, tablet at 768 px, small laptop at 1024 px, desktop at 1440 px. These are review targets, not claims about exact existing breakpoints. Existing CSS also uses 480, 520, 560, 640, 720, 900, 980, 1100, 1180 and 1360 px tiers.

- Phone: single-column forms/cards, drawer navigation, full-width key actions, wrapping page context, no viewport-wide overflow. Dense tables may scroll in their own region.
- Tablet: use two columns only when field labels, validation and child identity fit; keep score editing usable with touch keyboard.
- Desktop: stable sidebar and flexible main grid; meaningful max widths for reading/forms; table space follows workload rather than decorative whitespace.
- Dialogs: fit viewport with body scrolling, visible close and action controls; long result/guardian/history details must not escape the dialog.
- Print: remove application chrome, preserve logo/student/session/term context, repeat score headers where practical, avoid splitting a result row. Do not print drafts as published reports.

### State and accessibility contract for every page

Prototype default, loading, successful empty response, configuration unavailable, network failure, validation error, success, disabled and authorization-denied variants when relevant. Keep missing data distinct from zero. Describe what happened and how to recover. Preserve input after failures; protect unsaved score edits. Restore focus after dialog dismissal; all interactive elements must work by keyboard. Announce async status without repeatedly interrupting reading. Use textual state labels in addition to color, visible focus, descriptive field errors and semantic tables.

Target accessible contrast (4.5:1 for normal text, 3:1 for large text and relevant non-text controls) and 200% text zoom. These are proposed acceptance targets, not an accessibility certification. Never convey private feedback, marks or identifiers in a public frame. Figma fixtures must be clearly fictional and must not reproduce source test records.

### Component and prototype acceptance

Use Figma auto layout, variables for color/type/spacing, and component properties for role, state, size and density. Prototype admissions → pending review → first-login setup; teacher score save → office completion review → published student/parent result; student checkout → awaiting approval → Admin decision; class preview → promotion/graduation → archived history. Include failure branches, not just happy paths. Any API-only or missing capability must carry PARTIAL or PROPOSED annotation and must not enter the existing-page count.
