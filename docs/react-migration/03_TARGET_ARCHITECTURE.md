# 03 · Target architecture

```
Browser ── HTML5, CSS3, native ES modules
   │
Go html/template  (backend/handlers/frontend.go, frontend/templates)
   │
Existing Go handlers and services  (unchanged contract)
   │
Neon PostgreSQL · Cloudinary · Brevo · Paystack
```

## Decisions

**Server-rendered where the content is known; modules where it is interactive.** Public pages and dashboards are complete HTML from Go. Data-heavy workspaces render a shell plus a module that calls the same JSON endpoints React called. This leaves the API untouched.

**No build step.** Render builds Go only. Scripts are native ES modules, loaded on demand per page, with `modulepreload` hints for the shared core.

**Same stylesheet.** `react/src/styles.css` moved to `static/css/styles.css` unchanged, plus two additions at the end: a `[hidden]` rule, and report-card dialog rules (D5).

**Same data boundary.** `publicPageFields` and `portalPageFields` are the allowlists React's shell used. Templates and the JSON island receive only those fields.

**Each page parsed in its own clone** of the layout, so every page can define `content` without collisions.

**Fail at startup.** `ValidateFrontend()` runs before the server takes traffic. A deploy with a broken or missing template exits, and Render keeps the previous instance.

## JavaScript conventions

- `el()` builds DOM with text nodes and `setAttribute`, so data cannot become markup.
- `place()` marks replaceable content with no wrapper element. This matters: the stylesheet's `.stack > .notice` and the print rules' `.workspace > .stack` need real direct parents. An early version with wrapper elements visibly broke spacing and would have blanked printed report cards.
- `createResource()` replaces `useResource`, including aborting stale requests.
- Inputs are never rebuilt while being typed in.
- Dialogs use native `<dialog>`, placed inside the page's `.stack`, as React's were.

## What changed in the backend

| File | Change |
|---|---|
| `handlers/frontend.go` | New. Replaces `handlers/react_page.go`. |
| `handlers/pages.go` | Calls the new renderers. |
| `main.go` | Startup validation; `/static` code revalidates; two route order fixes (D1, D2). |
| `helpers/static_files.go` | `RevalidateCode`: `no-cache` on `/static/js` and `/static/css`, because file names no longer carry a build hash. |
| `handlers/continuous_assessment.go` | Removes the non-existent column from the CA insert (D4). |
| `middleware/security.go` | Comment only; the CSP and the theme script hash are unchanged. |

No migration, table or schema change. No new Go dependency.
