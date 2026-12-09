# Passport-free report cards — incremental patch

## Starting point

Apply `Richsteve-Passport-Free-Reports.patch` in `~/Richsteve-website` after the
previous Snappy / Keep Current patch and its prerequisites. This patch contains
only the report-card follow-up. The local construction baseline b3665f5 is not a
required remote commit hash; `git apply --check` verifies your actual files.

**No new migration, data rewrite, upload permission or production deployment.**

## What changes

- Remove the student passport image, silhouette placeholder and photo box from
  the shared official report renderer—not merely hide an image with CSS.
- Stop passing stored student avatars or a signed-in user's profile avatar to
  the report renderer. An old caller supplying an avatar is ignored as well.
- Let the two-column student-details grid fill the available width, without a
  reserved passport column, on screen and paper.
- Keep the school crest, name, admission/registration number, class, session,
  term, issue date, subject scores, grades, positions, remarks and signatures.
- Apply the same passport-free renderer to admin/admin-staff review previews,
  class-teacher published previews, parent previews and inline printed reports.
  The dormant student layout remains dormant; its shared renderer is also clean.
- Print report and Save as PDF use the same passport-free document.

This patch does not delete files from disk/Cloudinary, clear database avatar
fields or alter stored school records. It does not re-enable student passport
uploads or introduce teacher photo-upload duties. Unrelated account avatars,
school gallery images and the school crest remain unchanged. Existing result
permissions, publication locks, parent links and fee gates are unchanged.

Previously downloaded/printed PDFs cannot be changed retroactively. Open the
updated portal and generate a fresh PDF to obtain the passport-free version.
This is separate from a missing admin-profile avatar/Cloudinary 404 or a bell 503;
it does not repair those unrelated storage/database issues.

## Local installation

Stop the local app and preserve/commit your previous patches and personal work.
Take your usual private code/configuration/media backup before applying. Keep
backups out of Git and do not share pupil records or secrets.

Assuming the downloaded patch is in Downloads:

```bash
cd ~/Richsteve-website
git status --short
PATCH="$HOME/Downloads/Richsteve-Passport-Free-Reports.patch"
git apply --check "$PATCH"
git apply "$PATCH"
git diff --check
node --test frontend/tests/*.test.mjs
cd backend
go test ./...
go run .
```

If checking fails, stop and compare the prerequisite patches/local edits; do not
force or use --reject. Restart your normal local service instead of `go run .`
if applicable. **No migration command is needed.** No frontend build is needed.
Hard-refresh the browser so the new renderer and CSS are loaded.

Ordinary Go tests skip opt-in database suites unless their dedicated variables
are set. Never point those test variables at a live school database.

## Verify locally

1. Admin/admin staff: open a student's result preview. There should be a school
   crest, but no passport, placeholder or empty photo box.
2. Check full name, registration number, class, session/term, scores and remarks.
3. Check a class teacher's allowed published preview and a linked parent's report.
4. Use Print report and Save as PDF; verify the generated document is photo-free.
5. Check both light/dark themes. The report itself stays a white official paper.
6. Existing student photos/files should remain stored; no upload controls should
   have been added, and parent result fee gates should still apply.

## Validation performed

- Frontend tests: **51/51 PASS**. The shared renderer is tested with a legacy
  avatar getter that throws if read: the report never touches it. School crest,
  student identity, marks/remarks and print/no-toolbar modes are preserved.
- Go tests: PASS (standard run; opt-in DB suites remain gated).
- Real-database/browser journey on a disposable synthetic local schema: PASS,
  including existing role, timetable, result, correction, promotion, fee-gate,
  bell and logout journeys at desktop/mobile widths.
- Actual admin, staff, teacher and parent report previews in both themes: PASS.
  Full-width metadata grid, no image/placeholder box and one crest verified.
- Nine actual generated PDFs (four roles × two themes, plus direct parent print):
  identity/marks/remarks preserved, no passport text or photo. Embedded-image
  inspection finds only the school crest and its transparency mask.
- Preview screenshot visually reviewed; changed JS syntax and whitespace: PASS.

These checks use synthetic records, not live pupil data.

## Code-only recovery

Stop the app and preserve any later modifications. If this exact patch is
otherwise unmodified:

```bash
cd ~/Richsteve-website
PATCH="$HOME/Downloads/Richsteve-Passport-Free-Reports.patch"
git apply --reverse --check "$PATCH"
git apply --reverse "$PATCH"
```

Restart and hard-refresh. There is no SQL rollback and no deleted media to
restore. Reversing the patch restores the old photo-enabled report renderer.
