# Gallery Architecture Change Report
# Richsteve Academy School Management System

**Document Version:** 1.0.0  
**Status:** Implemented & Verified  
**Authority:** Project Owner Directive — Developer-Controlled School Gallery  

---

## 1. Executive Summary

Per the Project Owner Directive, public website gallery content has been transitioned from administrator management to **exclusive developer control via the project codebase**. 

School administrators no longer have access to upload, edit, or delete public gallery content. The administrator gallery management portal and associated mutation APIs have been completely decommissioned. Public website gallery content is now served from a declarative single source of truth located at `frontend/data/gallery.json`, backed by local static images and verified Cloudinary assets.

The visual design, 3D coverflow carousel, reflections, responsive layouts, mobile touch swiping, keyboard accessibility, and lightbox functionality are 100% preserved.

---

## 2. Audit Findings of Legacy Architecture

Prior to this change, the gallery system comprised:
1. **Admin Portal UI:** A dedicated management page at `/admin/gallery` with an image upload form, title input, consent checkbox, and table of existing items with delete buttons.
2. **Admin Sidebar Navigation:** Menu entry `{"School Gallery", "gallery"}` in `backend/handlers/frontend.go` under `portalMenus["admin"]`.
3. **Admin Page Routing:** Route mapping `"/admin/gallery": "admin"` in `portalRoutes` and explicit route registration `adminPage("/admin/gallery", ...)` in `backend/main.go`.
4. **Portal Workspace Mapping:** Frontend JavaScript route dispatcher `portalPageFor` and `content-managers.js` rendering `mountGalleryManager`.
5. **Mutation API Endpoints:** `POST /api/gallery` (uploading image files and inserting records into `gallery_items` table) and `DELETE /api/gallery/{id}` (deleting database rows and unlinking filesystem images).
6. **Public API Endpoint:** `GET /api/gallery` querying SQL table `gallery_items` and falling back to hardcoded client items if empty.

---

## 3. Structural Architectural Changes

### 3.1 Single Source of Truth (`frontend/data/gallery.json`)
A centralized, schema-validated JSON configuration file was created at `frontend/data/gallery.json`. It contains complete metadata for all curated school photographs:
- `id`: Unique identifier string.
- `title`: Presentation title.
- `description`: Detailed caption for lightbox.
- `category`: School discipline/pillar.
- `image_src`: Path to local asset or HTTPS URL.
- `alt_text`: Accessibility description.
- `display_order`: Display sequence integer.
- `enabled`: Boolean toggle for publication.
- `featured`: Showcase indicator.

### 3.2 Local Image Storage (`frontend/static/images/gallery/`)
Dedicated directory created for local static photograph assets:
- `sudent_Pratical.jpeg` (Practical Science Session)
- `sudent_Pratical5.jpeg` (Advanced Laboratory Exploration)
- `student_in_class.jpg` (Engaged Classroom Learning)
- `sudent_Pratical3.jpeg` (Collaborative Group Study)
- `student_background.jpg` (Campus Life & Community)
- `timetable.jpg` (Structured Academic Timetable)
- `proprietor.jpg` (Proprietor's Leadership)

### 3.3 Backend Handler Redesign (`backend/handlers/gallery.go`)
1. **`LoadDeveloperGallery()`**:
   - Reads `frontend/data/gallery.json` across workspace paths (`frontend/data/gallery.json`, `../frontend/data/gallery.json`, `../../frontend/data/gallery.json`).
   - Filters only `enabled == true` items with non-empty `id`, `title`, and `image_src`.
   - Populates backward-compatible `photo_url = image_src` and `alt_text` fallbacks.
   - Sorts items ascending by `display_order`.
   - On file read or unmarshal error, logs warning and seamlessly returns `defaultDeveloperGallery()`.
2. **`ListGallery`**:
   - Returns JSON representation of `LoadDeveloperGallery()`.
   - Does not query database tables.
3. **Decommissioned Mutation Endpoints**:
   - `CreateGalleryItem`: Rejects with `403 Forbidden` and explanatory message: `"Administrator gallery management is decommissioned. Public gallery content is developer-controlled via codebase configuration."`
   - `DeleteGalleryItem`: Rejects with `403 Forbidden` and explanatory message.
4. **`ServeGalleryPhoto`**:
   - Preserved with regex and traversal guards to serve legacy file uploads if referenced, returning 404 for missing or unverified files.

### 3.4 Removal of Administrator UI and Routes
1. **`backend/handlers/frontend.go`**:
   - Removed `{"School Gallery", "gallery"}` from `portalMenus["admin"]`.
   - Removed `"/admin/gallery": "admin"` from `portalRoutes`.
   - Removed `/admin/gallery` case from `portalPageFor`.
2. **`backend/main.go`**:
   - Removed `adminPage("/admin/gallery", pageHandler.AdminMediaPage("School Gallery"))`.
   - Any HTTP request to `/admin/gallery` now returns `404 Not Found`.
3. **`frontend/static/js/portal.js`**:
   - Removed `'gallery-manager'` mapping from client page router.
4. **`frontend/static/js/portal/content-managers.js`**:
   - Replaced `mountGalleryManager` with an informative decommissioning notice.

### 3.5 Frontend Public Component & Branded Watermark Presentation
- Updated `fetch('/api/gallery')` processor to accept both modern fields (`image_src`, `alt_text`, `featured`, `display_order`) and legacy aliases (`photo_url`).
- **Official Logo Watermark:** Integrated `frontend/static/assets/img/Rcculogo.png` as a large, centered, stationary background watermark behind the coverflow carousel (450–600px desktop, responsive down to 220px on 320px mobile) with 5.5% light-mode opacity and 7.5% dark-mode opacity.
- **Subtle Animated Ambient Lighting:** Dual soft gold and pale blue radial ambient gradients drifting over 24-second cycles, fully respecting `prefers-reduced-motion`.
- **Theme Support:** Clean white background in light mode and refined charcoal/dark slate (`#0f172a`) in dark mode, avoiding heavy saturated midnight blue.
- **Interactive Controls:** Added automatic carousel scrolling (5s intervals), hover-to-pause and resume, focus-to-pause, accessible pause/play toggle button (`⏸` / `▶`), touch swipe reset, keyboard arrows, and lightbox pause integration.
- Preserved 3D coverflow carousel, reflections, dynamic card positioning, keyboard arrow navigation, touch swiping, pagination dots, lightbox zoom, and error fallbacks.

---

## 4. Database and Asset Safety Verifications

- **Zero Database Tables Dropped:** The `gallery_items` table was **not** dropped, adhering to safe migration practices and avoiding unrecoverable data loss.
- **Zero Cloudinary Assets Deleted:** Cloudinary assets used for student profiles, staff avatars, admission PDF documents, and royalty showcases remain untouched.
- **Migration Safety:** No applied migrations were modified.

---

## 5. Architectural Comparison Summary

| Feature | Legacy Administrator Model | New Developer-Controlled Model |
|---|---|---|
| **Content Authority** | School Administrator | Software Developer / Codebase |
| **Storage Mechanism** | PostgreSQL table `gallery_items` | JSON configuration `frontend/data/gallery.json` |
| **Image Hosting** | Filesystem upload `/static/uploads/gallery/` | Local static assets `/static/images/gallery/` & CDN |
| **Admin UI Access** | Sidebar link to `/admin/gallery` | None (Removed; returns 404 Not Found) |
| **API Mutation Access**| `POST /api/gallery`, `DELETE /api/gallery/{id}` | Decommissioned (returns 403 Forbidden) |
| **Public API Read** | `GET /api/gallery` querying SQL DB | `GET /api/gallery` reading validated JSON config |
| **Public UX & Design** | 3D coverflow carousel with lightbox | 3D coverflow carousel with lightbox (100% Preserved) |
| **Rollback Mechanism** | Manual DB updates / file restoration | Git version control rollback |
