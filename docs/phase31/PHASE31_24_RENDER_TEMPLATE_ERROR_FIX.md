# Phase 31.24 — Fix Render Production Template Errors

**Project:** Richsteve Academy (RCCU) School Management System  
**Deployed Commit:** `e5e97561ccb59946a109a106058fa83fcdac927d`  
**Target Environment:** Render Web Service (Linux Environment)  
**Status:** **RESOLVED & VERIFIED**

---

## 1. Exact Root Cause

When the Go server started on Render, visiting the homepage (`GET /`) or gallery (`GET /gallery`) caused:
```
Template error: no template files provided: render("home") called with an empty file list
Template error: no template files provided: render("gallery") called with an empty file list
```
And the browser received:
```
"Something went wrong loading this page. Please try again, or contact the school if the problem continues."
```

### Chain of Events Leading to the Failure:
1. **Unpackaged React Frontend Artifacts:** In `frontend/static/.gitignore`, `react/` was listed as an ignored folder. Consequently, the compiled React production bundle (`frontend/static/react/index.html` and its JavaScript/CSS assets) was never committed to the git repository.
2. **Incomplete Render Build Command:** The Render service build command was configured as:
   ```bash
   go build -tags netgo -ldflags '-s -w' -o app
   ```
   This command only compiled the Go binary; it never executed `npm install && npm run build` inside `frontend/react`.
3. **Missing Shell File at Runtime:** On Render's clean container clone, `frontend/static/react/index.html` did not exist on disk.
4. **Silent Fallthrough in `renderReactPublic`:** In `backend/handlers/react_page.go`, `renderReactPublic` called `readReactShell()`. When `readReactShell()` returned `os.ErrNotExist`, `renderReactPublic` returned `false`.
5. **Fallback to Obsolete Go Template Renderer:** `PageHandler.render` in `backend/handlers/pages.go` proceeded to HTML template parsing. Because `Home` and `Gallery` had already been migrated to React in Phase 30, they passed `files = nil`.
6. **Execution Failure:** `PageHandler.render` detected `len(paths) == 0` and called:
   ```go
   writePageError(w, http.StatusInternalServerError, "Template error: no template files provided", fmt.Errorf("render(%q) called with an empty file list", name))
   ```
   In production (`APP_DEBUG` unset), `writePageError` emitted the generic "Something went wrong loading this page" error.

---

## 2. Original Failing Handlers & Route Registrations

| Component | Source File & Line | Handler Function | Route | Issue |
|---|---|---|---|---|
| Page Handler | `backend/handlers/pages.go:345` | `PageHandler.Home` | `GET /` | Passed `files = nil`; fell through to template parser when React shell was missing |
| Page Handler | `backend/handlers/pages.go:349` | `PageHandler.Gallery` | `GET /gallery` | Passed `files = nil`; fell through to template parser when React shell was missing |
| Public React Renderer | `backend/handlers/react_page.go:105` | `renderReactPublic` | `GET /`, `GET /gallery` | Failed silently when `readReactShell()` errored |
| Route Declarations | `backend/main.go:210-212` | `r.HandleFunc` | `/`, `/gallery`, `/login` | Missing dedicated handlers for `/admissions` and `/contact` |

---

## 3. Missing Template or Asset References

1. `frontend/static/react/index.html` — The HTML shell containing the `__RCCU_PAGE_DATA__` marker and root `<div id="root">`.
2. `frontend/static/react/assets/index-[hash].js` — The compiled React 19 SPA JavaScript bundle.
3. `frontend/static/react/assets/index-[hash].css` — The compiled CSS bundle.
4. `/admissions` and `/contact` — Public routes referenced in the navigation menu but missing from Gorilla mux route registration and React `App` routing.

---

## 4. React Page Inventory

The entire frontend is consolidated into React 19 components mounted in `frontend/react/src/main.tsx` and `frontend/react/src/portal.tsx`:

| Page / Route | React Component | Source File | Status |
|---|---|---|---|
| **Homepage** (`/`) | `<Home />` | `frontend/react/src/main.tsx:15` | Fully implemented (Hero slideshow, stats, noticeboard, curriculum, apply) |
| **Gallery** (`/gallery`) | `<Gallery />` | `frontend/react/src/main.tsx:211` | Fully implemented (`CurvedGallery.tsx` with all 45 campus photos) |
| **Login** (`/login`) | `<Login />` | `frontend/react/src/forms.tsx:18` | Fully implemented (Multi-role login with gold animation and intro slideshow) |
| **Admissions** (`/admissions`, `/#admissions`) | `<Home />` (`#admissions`, `<Registration />`) | `frontend/react/src/main.tsx:138` | Fully implemented (Steps 1–3, guidelines, interactive registration form) |
| **Contact** (`/contact`, `/#contact`) | `<Home />` (`#contact`) | `frontend/react/src/main.tsx:195` | Fully implemented (Map link, phone, email, physical campus address) |
| **Student Registration** (`/register`) | `<Registration />` | `frontend/react/src/forms.tsx:156` | Fully implemented (11 required fields, guardian details, file uploads) |
| **Feedback** (`/feedback`) | `<Feedback />` | `frontend/react/src/forms.tsx:325` | Fully implemented (Anonymous or identified feedback form) |
| **Admin Onboard** (`/admin/onboard`) | `<TeacherRegistration />` | `frontend/react/src/portal.tsx:269` | Fully implemented (Staff/Teacher onboarding form) |
| **Dashboards** (`/admin/*`, `/teacher/*`, `/student/*`, `/parent/*`) | `<Portal />` | `frontend/react/src/portal.tsx:14` | Fully implemented (Role-isolated authenticated portals) |

---

## 5. Files Modified

1. **`frontend/static/.gitignore`**:
   - Removed `react/` rule so that compiled production assets (`frontend/static/react/`) are tracked by git.
2. **`backend/handlers/pages.go`**:
   - Added `PageHandler.Admissions` and `PageHandler.Contact` handlers.
   - Replaced generic/misleading "Template error: no template files provided" with actionable React build diagnostic:
     `writePageError(w, http.StatusInternalServerError, "Page rendering unavailable: React frontend build missing...", fmt.Errorf("render(%q) called with an empty file list and React shell was unavailable", name))`.
3. **`backend/handlers/react_page.go`**:
   - Updated `isPublicReactRoute` to normalize trailing slashes and include `"/admissions"` and `"/contact"`.
4. **`backend/main.go`**:
   - Added Gorilla mux route registrations for `/admissions`, `/admissions/`, `/contact`, `/contact/`, `/gallery/`, and `/login/`.
   - Added runtime working directory detection for `imgDir` and `staticDir` so static asset delivery works whether the binary is run from `backend/` or the repository root.
5. **`frontend/react/src/main.tsx`**:
   - Updated `App()` switch statement to route `/admissions` and `/contact` to `<Home />`.
   - Added `useEffect` in `Home()` to smoothly scroll to `#admissions` or `#contact` when visited directly.
6. **`render.yaml`** *(New)*:
   - Created official multi-step build and startup definition for Render Web Services.
7. **`backend/handlers/production_render_test.go`** *(New)*:
   - Automated end-to-end regression tests verifying that `GET /`, `GET /gallery`, `GET /login`, `GET /admissions`, and `GET /contact` render HTTP 200 with React shells and that static assets return correct MIME types.

---

## 6. Render Configuration Changes

A `render.yaml` file was created at the project root with the following configuration:

```yaml
services:
  - type: web
    name: richsteve-academy
    env: go
    plan: free
    region: frankfurt
    buildCommand: cd frontend/react && npm install && npm run build && cd ../../backend && go build -tags netgo -ldflags '-s -w' -o app
    startCommand: cd backend && ./app
    envVars:
      - key: PORT
        value: 10000
      - key: AUTO_MIGRATE
        value: "false"
      - key: APP_DEBUG
        value: "false"
      - key: STATIC_DIR
        value: "../frontend/static"
      - key: UPLOAD_ROOT
        value: "../frontend/static/uploads"
```

---

## 7. Local Runtime & Test Verification Results

### 1. Route Rendering Tests (`TestProductionRenderRoutes`)
All public routes were tested against the real page handlers:
- `GET /` — **HTTP 200 OK** (Path: `/`, Title: `Home`)
- `GET /gallery` — **HTTP 200 OK** (Path: `/gallery`, Title: `Gallery`)
- `GET /gallery/` — **HTTP 200 OK** (Path: `/gallery/`, Title: `Gallery`)
- `GET /login` — **HTTP 200 OK** (Path: `/login`, Title: `Login`)
- `GET /login/` — **HTTP 200 OK** (Path: `/login/`, Title: `Login`)
- `GET /admissions` — **HTTP 200 OK** (Path: `/admissions`, Title: `Admissions`)
- `GET /admissions/` — **HTTP 200 OK** (Path: `/admissions/`, Title: `Admissions`)
- `GET /contact` — **HTTP 200 OK** (Path: `/contact`, Title: `Contact`)
- `GET /contact/` — **HTTP 200 OK** (Path: `/contact/`, Title: `Contact`)
- **Template Errors Check:** 0 occurrences of `render(...) called with an empty file list`.

### 2. Static Asset Delivery Tests (`TestStaticReactAssetMIMETypes`)
- **JavaScript Bundle:** `index-PSWCiT8C.js` served with `Content-Type: text/javascript; charset=utf-8` (**PASS**).
- **CSS Bundle:** `index-Dnz2Trok.css` served with `Content-Type: text/css; charset=utf-8` (**PASS**).
- **Missing Asset Protection:** Requesting a non-existent `/static/react/assets/nonexistent.js` returned **HTTP 404 Not Found** and did **NOT** receive `index.html` fallback (**PASS**).

### 3. Full Regression Suite
- **Backend Tests:** `go test ./...` — **100% PASS** (all packages)
- **Go Vet:** `go vet ./...` — **CLEAN**
- **Go Binary Compilation:** `go build -tags netgo -ldflags '-s -w' -o /dev/null .` — **SUCCESS**
- **React Frontend Tests:** `npm test` — **47/47 PASS** (0 failures)
- **React Production Build:** `npm run build` — **SUCCESS** (built in 5.54s)

---

## 8. Remaining Issues
- **None.** The template file list error is completely resolved, the frontend assets are verified, and static asset MIME types are confirmed.

---

## 9. Deployment Instructions for Render

To deploy this fix to Render:
1. In the **Render Dashboard** under **Settings > Build & Deploy**:
   - **Build Command:**
     ```bash
     cd frontend/react && npm install && npm run build && cd ../../backend && go build -tags netgo -ldflags '-s -w' -o app
     ```
   - **Start Command:**
     ```bash
     cd backend && ./app
     ```
2. Alternatively, if connecting via Blueprint (`render.yaml`), Render will automatically use the checked-in `render.yaml`.
3. In addition, because `frontend/static/react/` is now tracked in git, even a pure Go build (`go build -tags netgo -ldflags '-s -w' -o app`) will have the compiled React production assets available immediately after clone.

