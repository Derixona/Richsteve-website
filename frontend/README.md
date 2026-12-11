# Richsteve Academy frontend

HTML5, CSS3 and vanilla JavaScript, rendered by the Go backend. There is nothing to install
or build: edit a file and reload.

```
templates/
  layouts/     base.html (head, theme, data island), public.html, portal.html
  components/  site header and footer, notices
  pages/public/  one file per public page; each defines "content"
  pages/portal/  dashboards, timetable, and workspace.html (the host for a module)
static/
  css/styles.css
  js/public.js   entry for public pages
  js/portal.js   entry for signed-in pages; lists every portal module
  js/core/       dom helpers, API client, shared UI, theme, scoring
  js/components/ reveal, slideshow, gallery, upload, action button...
  js/public/     login, registration, feedback, password recovery
  js/portal/     one module per workspace, each exporting a mount function
  assets/img/
tests/           unit tests; run from the repository root (Node 22+, no dependencies)
tests/e2e/       real-browser journeys using synthetic test data
```

Rules that keep it working:

- Add a public page: a template in `pages/public/`, an entry in `publicPages` in
  `backend/handlers/frontend.go`, and a route in `backend/main.go`.
- Add a portal page: a route, an entry in `portalRoutes` and `portalPageFor`, and a module in
  `js/portal/` registered in `portal.js`.
- A page sees only the fields in `publicPageFields` / `portalPageFields`. Add a field there
  deliberately; it reaches the browser.
- Build DOM with `el()` from `core/dom.js`. Never put data in `innerHTML`.
- Use `place()` for replaceable content when an extra wrapper is unnecessary. Shared print
  rules preserve the ancestor path to official receipts/reports even in nested containers;
  an active dialog takes precedence over a page copy. Test actual PDF content, not only CSS
  visibility, whenever changing printable layouts.
- Changing the inline script in `layouts/base.html` means updating `themeScriptHash` in
  `backend/middleware/security.go`. A test fails until you do.


## Local tests

```bash
cd ~/Richsteve-website
node --experimental-default-type=module --test frontend/tests/*.test.mjs
```

Playwright browser regressions are separate; each file in `tests/e2e/` documents
its fixtures and setup. Public navigation, responsive rank cards, receipt/report
printing and assignment layouts have dedicated synthetic regressions. Test both
themes and reduced-motion settings. Never run browser or database test fixtures
against live school records.

Portal animations use the selected 100 ms preference and keep the current page
visible during navigation. Server responses and writes are still awaited; an
animation must never fabricate successful saving or publication.
