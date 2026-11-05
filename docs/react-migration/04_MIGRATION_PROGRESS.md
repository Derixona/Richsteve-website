# 04 · Migration progress

| Phase | Status | Notes |
|---|---|---|
| 1. Audit and inventory | PASS | Baseline captured from the running React build before any change |
| 2. Template architecture | PASS | `layouts/`, `components/`, `pages/`; per-page clones; startup validation |
| 3. Public pages | PASS | HTML generated from the real React components, then templated, so copy and classes match |
| 4. Authentication pages | PASS | Login, forgot, reset, activate |
| 5. Administrator dashboards | PASS | Server-rendered; all office workspaces ported |
| 6. Teacher, student, parent | PASS | Includes first-login setup |
| 7. Forms, charts, tables, interaction | PASS | Charts were already plain CSS; none needed a library |
| 8. Integration verification | PARTIAL | Local code paths verified. Real Paystack, Cloudinary and Brevo BLOCKED: need test credentials |
| 9. Security and regression | PASS | See 06, 07, 08 |
| 10. React removal and deployment prep | PARTIAL | Removed from build, runtime and CI, proven by running with the folders absent. Folder deletion waits for a commit, because uncommitted React work exists only on disk |

## Problems met during the migration

- Loader ran before the page's variables existed. Fixed in `createResource` at the root.
- Wrapper elements broke `.stack > .notice` spacing and would have blanked printed report cards. Replaced with `place()`, which adds no element. Found by the visual comparison and by reading the print rules.
- Avatars that failed before scripts loaded stayed broken. Now checked on startup.
- `frontend_conventions_test.go` had been skipping since the old templates were removed and woke up with the new ones. It flagged `window.confirm`; replaced with `confirmAction`.
