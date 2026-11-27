# Developer Gallery Management Guide
# Richsteve Academy School Management System

This guide documents the developer-controlled School Gallery system. Following the Project Owner Directive, public website gallery content is exclusively controlled by the developer through the project codebase. School administrators do not have access to upload, edit, or delete public gallery content.

---

## 1. Architecture Overview

- **Configuration File:** `frontend/data/gallery.json` (Single Source of Truth)
- **Local Photograph Storage:** `frontend/static/images/gallery/`
- **Backend Loader:** `school-backend/handlers/gallery.go` (`LoadDeveloperGallery`)
- **Public API Endpoint:** `GET /api/gallery` (read-only, public cached or same-origin)
- **Decommissioned Mutation Endpoints:** `POST /api/gallery` and `DELETE /api/gallery/{id}` return `403 Forbidden`
- **Frontend Presentation:** `frontend/static/js/components/gallery.js` (3D coverflow carousel with lightbox)

---

## 2. Configuration Schema (`frontend/data/gallery.json`)

The configuration file is a JSON array of photograph objects. Each photograph item conforms to the following schema:

```json
[
  {
    "id": "practical-science-session",
    "title": "Practical Science Session",
    "description": "Hands-on laboratory experiments fostering inquiry, analytical thinking, and scientific precision.",
    "category": "Discovery & STEM",
    "image_src": "/static/images/gallery/sudent_Pratical.jpeg",
    "alt_text": "Students conducting hands-on chemistry and biology experiments in the science laboratory",
    "display_order": 1,
    "enabled": true,
    "featured": true
  }
]
```

### Field Definitions

| Field | Type | Required | Description |
|---|---|---|---|
| `id` | `string` | **Yes** | Unique identifier (lowercase alphanumeric with hyphens, e.g., `stem-lab-2026`). |
| `title` | `string` | **Yes** | Display title rendered on cards, coverflow captions, and lightbox headers. |
| `description` | `string` | No | Descriptive summary of the activity or event, shown in the enlarged lightbox modal. |
| `category` | `string` | **Yes** | School category badge (e.g., `Discovery & STEM`, `Academic Excellence`, `Culture & Arts`). |
| `image_src` | `string` | **Yes** | Relative path to local image (`/static/images/gallery/...`) or approved HTTPS URL (`https://res.cloudinary.com/...`). |
| `alt_text` | `string` | **Yes** | Detailed descriptive accessibility text for screen readers. Fallback defaults to `title`. |
| `display_order` | `integer` | **Yes** | Sequence number (ascending). Lower numbers appear first in the carousel. |
| `enabled` | `boolean` | **Yes** | `true` to display publicly; `false` to hide without deleting the record. |
| `featured` | `boolean` | No | `true` if highlighted for special showcase or hero placement; defaults to `false`. |

---

## 3. Step-by-Step Management Workflows

### 3.1 Adding a New Photograph

1. **Verify Consent & Privacy:**
   Ensure parental and guardian publication consent is verified on file for all identifiable students appearing in the photograph.

2. **Prepare the Image File:**
   - Optimize and compress image (WebP, JPEG, or PNG).
   - Target dimensions: `1200 x 800 px` (3:2 aspect ratio) or `1024 x 768 px` (4:3 aspect ratio).
   - Max file size: `< 350 KB`.

3. **Store the Image Asset:**
   - **Local Asset (Recommended):** Copy file to `frontend/static/images/gallery/<descriptive_filename>.jpg`.
   - **Cloudinary Asset:** Upload to school's Cloudinary storage and copy the secure HTTPS delivery URL.

4. **Update `frontend/data/gallery.json`:**
   Add a new item to the array:
   ```json
   {
     "id": "stem-robotics-exhibition",
     "title": "Robotics & Innovation Showcase",
     "description": "Students demonstrating automated robotics and programming projects during STEM week.",
     "category": "Technology & STEM",
     "image_src": "/static/images/gallery/stem_robotics_2026.jpg",
     "alt_text": "Secondary school students collaborating on a robotics project with sensors and circuitry",
     "display_order": 8,
     "enabled": true,
     "featured": false
   }
   ```

5. **Verify Locally:**
   - Start backend: `cd backend && go run .`
   - Visit `http://localhost:8080/gallery`
   - Verify carousel navigation, coverflow reflection, image loading, and lightbox presentation.

6. **Run Verification Tests:**
   ```bash
   cd backend && go test -v ./handlers -run TestLoadDeveloperGallery
   node --test frontend/tests/*.mjs
   ```

---

### 3.2 Modifying or Reordering Photographs

1. **Reorder Carousel:**
   Adjust the `display_order` integers. The backend sorts ascending:
   - Photograph with `display_order: 1` appears as the center card on initial load.
   - Subsequent numbers sequence clockwise/next.

2. **Temporary Hide / Unpublish:**
   Change `"enabled": true` to `"enabled": false`. The photograph will immediately be excluded from `/api/gallery` and the public carousel without removing configuration or deleting files.

3. **Feature a Photograph:**
   Set `"featured": true`.

---

### 3.3 Removing a Photograph

1. Set `"enabled": false` in `frontend/data/gallery.json` or remove the item object from the array.
2. If the local image is no longer used anywhere, optionally delete it from `frontend/static/images/gallery/`.
3. Verify carousel functions without breaking when count changes.

---

## 4. Image Specifications and Budgets

| Specification | Recommendation | Hard Maximum |
|---|---|---|
| **Format** | WebP, JPEG, PNG | No SVGs, GIFs, or EXEs |
| **Dimensions** | 1200 x 800 px (Landscape) | 1920 x 1280 px |
| **Aspect Ratio** | 3:2 or 4:3 | Avoid extreme vertical banners |
| **File Size** | 150 KB – 300 KB | 600 KB |
| **Color Profile** | sRGB | sRGB |

---

## 5. Privacy, Child Protection & Consent Guidelines

Under Nigerian Data Protection Regulation (NDPR) and school child protection policies:
1. **Consent Gate:** Never add or publish photographs of students without signed parental/guardian consent verified on file.
2. **Identification Limits:** Do not publish full names, home addresses, contact details, or sensitive student records in photo titles or descriptions.
3. **Appropriate Attire:** Ensure students are appropriately dressed in school uniforms or designated sports gear.
4. **Immediate Photograph Withdrawal Procedure:**
   - **Step 1 (Emergency Hide):** If a parent/guardian requests takedown or revokes consent, immediately open `frontend/data/gallery.json` and set `"enabled": false` on the target photograph. This hides it immediately upon deployment without breaking layout or requiring database updates.
   - **Step 2 (Permanent Removal):** Delete the photograph object from `frontend/data/gallery.json`. The codebase JSON is authoritative; removed items are never restored.
   - **Step 3 (Asset Cleanup):** If the image is locally stored and not referenced elsewhere, delete the file from `frontend/static/images/gallery/`.
5. **Safe Empty & Fallback States:**
   - If all photographs are disabled or `gallery.json` is empty (`[]`), the gallery gracefully displays a neutral empty state featuring the official school crest and "No photographs available at this time."
   - Missing or unparseable configurations fall back safely to default neutral items.

---

## 6. Rollback Procedures

If an invalid JSON syntax or broken asset is introduced:
1. The backend automatically catches unmarshaling or reading errors and falls back to `defaultDeveloperGallery()`, ensuring the public site **never renders a broken or blank gallery**.
2. To roll back via git:
   ```bash
   git checkout HEAD -- frontend/data/gallery.json
   ```
3. Restart or reload the service. No database migrations or rollback scripts are required.
