# 01 · Pre-migration audit

Taken on 2026-11-05 from branch `migration/react-to-html-css-js`, before any change, against the working tree (which carried a large body of uncommitted work). Findings below were read from the code or observed by running the app against a throwaway local database.

## What existed

| Area | Finding |
|---|---|
| Frontend | React 19 + TypeScript + Vite in `frontend/react` (41 source files; 18k lines plus a 15k-line unused data file; 7.4k-line `styles.css`). Built to `frontend/static/react`. |
| Rendering | One HTML shell. Go injected a JSON data island through a marker. `frontend/templates` did not exist: earlier templates were already removed. |
| Routing | No React Router. Go routes pick the page; `main.tsx` and `portal.tsx` switch on the path and `?view=`. |
| State | `useState`/`useEffect` per component, one `ThemeContext`, one `useResource` fetch hook. No global store. |
| Dependencies | `react`, `react-dom`; dev: `typescript`, `vite`, type packages. |
| Charts | No library. Hand-built CSS bars (`.column-chart`, `.score-bars`). |
| Backend | Go, gorilla/mux, pgx. 45 portal routes plus 21 public routes and roughly 90 JSON endpoints. |
| Auth | HttpOnly session cookie (JWT validated against a session table) set by `/login`. Role decided by the server. Same-origin write check in `middleware/csrf.go`. |
| Security headers | CSP with a single hashed inline script, `frame-ancestors 'none'`, nosniff, HSTS over TLS. |
| Integrations | Cloudinary, Brevo email and SMS (`SMS_ENABLED` flag), Paystack Popup V2 with server verification and HMAC webhook. All server-side. |
| Deployment | `render.yaml`: `npm ci`, `npm run build`, `go build`. Start `cd backend && ./app`. Refuses to start on unsafe config or pending migrations. |
| Tests before | Go: all passing except `TestPublicStaticAssetsAreStillServed` (referenced design images already deleted from the working tree). Node: 62 of 63, `coverage.test.mjs` failing (it reads a deleted `FIGMA_FRONTEND_MAPPING.md`). Most Node tests were string checks on TSX source. |

## Code that was unused and therefore not migrated

Confirmed by searching for uses, not assumed:

- `EducationalParticleField.tsx` and `EducationalShapeRegistry.ts` (904 + 15,217 lines): only a commented-out reference.
- `CurvedGallery.tsx` (`StackedCarouselGallery`): imported but never rendered. Only its `DEFAULT_GALLERY_ITEMS` list was used, and it moved to `components/gallery.js`.
- `ApplyPage` in `PublicPages.tsx`: a duplicate; `main.tsx` used its own.

## Defects found in the React build

All reproduced against the unmodified React build unless noted. See `06_SECURITY_VERIFICATION.md` and `10_FINAL_MIGRATION_REPORT.md` for how each was handled.

| # | Defect | Effect on users |
|---|---|---|
| D1 | `GET /student/my-attendance` shadowed by `/student/{id}` | Student attendance page always showed "Forbidden" |
| D2 | `GET /teacher/my-class` shadowed by the page route | My Class and Publish Results could not load |
| D3 | Teacher sidebar "Attendance" opened the student attendance page | Teachers got a 403 from their own menu |
| D4 | `/teacher/ca/save` writes a `results.student_name` column that does not exist | Saving a CA score always returned a 500 |
| D5 | "View Official Report Card" dialog rendered empty (`.print-result { display: none }`) | Students, parents and office could not preview the card |
| D6 | Noticeboard showed six invented "official" notices, signed with invented staff names, on load and on any fetch failure | False announcements |
| D7 | Noticeboard reported success when a save or delete had failed | Staff believed a notice was posted when it was not |
| D8 | Noticeboard asks the server for 6 per page, then pages those 6 again | Never more than 6 notices visible |
| D9 | Newly posted notice rendered as a blank card until reload | Confusing after posting |
| D10 | Edit notice calls `PUT /api/notices/{id}`, which has no route | Editing cannot work (see report) |
| D11 | `/admin-staff/add-parent` falls through to the "School news" placeholder | Page exists but has no form; not in the staff menu |
