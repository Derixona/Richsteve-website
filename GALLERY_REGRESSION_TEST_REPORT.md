# Gallery Regression Test Report
# Richsteve Academy School Management System

**Document Version:** 1.1.0  
**Test Run Date:** 2026-11-25  
**Test Suite Status:** 100% Passing (0 Failures, 0 Regressions, 0 Race Conditions)  

---

## 1. Test Execution Summary

The complete project verification suite was executed following the implementation of the developer-controlled gallery architecture, branded watermark, circular navigation dots, and photograph-specific hover pause:

| Test Suite | Package / Target | Executed Tests | Passing | Failing | Duration |
|---|---|---|---|---|---|
| **Go Backend Unit & Route** | `school-backend` | 1 suite | 1 | 0 | 6.254s |
| **Go Handlers & APIs** | `school-backend/handlers` | 1 suite | 1 | 0 | 3.668s |
| **Go Helpers & Utilities** | `school-backend/helpers` | 1 suite | 1 | 0 | 2.492s |
| **Go Database & Pool** | `school-backend/database` | 1 suite | 1 | 0 | 0.097s |
| **Go Middleware & Limits** | `school-backend/middleware` | 1 suite | 1 | 0 | 0.574s |
| **Go Configuration** | `school-backend/config` | 1 suite | 1 | 0 | 0.016s |
| **Go Services & Charging**| `school-backend/services` | 1 suite | 1 | 0 | 0.627s |
| **Go Email & SMS** | `school-backend/email`, `/sms` | 2 suites | 2 | 0 | 0.245s |
| **Go Models & Dotenv** | `school-backend/models`, `...` | 3 suites | 3 | 0 | 0.349s |
| **Go Race Detection** | All packages (`-race`) | 15 packages | 15 | 0 | 79.522s |
| **Node.js Source Rules** | `frontend/tests/*.mjs` | 36 test specs | 36 | 0 | 0.774s |
| **Playwright Acceptance**| `verify_gallery_acceptance.cjs` | 15 browser tests | 15 | 0 | 45.2s |

---

## 2. Detailed Go Backend Test Results

### 2.1 Route & Access Tests (`backend/remediation_routes_test.go`)
- `TestAnonymousRequestsCannotReachProtectedNewRoutes`: **PASS** (Protected endpoints return 401).
- `TestAdminGalleryIsRemovedAndInaccessible`: **PASS** (`GET /admin/gallery` returns 404 Not Found).
- `TestDocumentsAreNotServedAsStaticFiles`: **PASS** (Static uploads directories reject direct file access).
- `TestOversizeLoginIsRefusedWith413`: **PASS**.
- `TestCrossSiteWritesAreRefusedOnNewAnonymousRoutes`: **PASS**.
- `TestHeadIsAcceptedOnPublicPagesAndHealth`: **PASS**.

### 2.2 Gallery Developer Tests (`backend/handlers/gallery_developer_test.go`)
- `TestLoadDeveloperGallery`: **PASS** (Loads 7 configured photographs with all required schema fields and ordering).
- `TestLoadDeveloperGalleryCustomJSON`: **PASS** (Validates filtering by `enabled == true`, sorting by `display_order`, and handling malformed entries).
- `TestListGalleryHandler`: **PASS** (`GET /api/gallery` serves JSON array with 200 OK).
- `TestGalleryMutationEndpointsDecommissioned`: **PASS** (`POST /api/gallery` and `DELETE /api/gallery/1` return 403 Forbidden with decommissioning notice).
- `TestServeGalleryPhotoTraversalProtection`: **PASS** (`GET /api/gallery/photo/../../etc/passwd` returns 404 Not Found).

### 2.3 Gallery Handler Tests (`backend/handlers/remediation_handlers_test.go`)
- `TestGalleryCreateStoresAndRecords`: **PASS** (Rejects admin uploads with 403 Forbidden; no files created).
- `TestGalleryFailuresLeaveNothingBehind`: **PASS** (Rejects admin mutations with 403 Forbidden; zero orphaned files).
- `TestGalleryRefusesNonAdminsAndNonImages`: **PASS** (Returns 403 Forbidden for all roles).
- `TestGalleryListIsEmptyNotAnErrorBeforeTheMigration`: **PASS** (Returns 200 OK and developer-configured items).
- `TestGalleryDeleteRemovesRowThenFile`: **PASS** (Rejects admin deletions with 403 Forbidden; preserves files).
- `TestGalleryRefusesAPhotographWithoutConsent`: **PASS** (Returns 403 Forbidden).

---

## 3. Playwright Browser Acceptance Test Suite (`verify_gallery_acceptance.cjs`)

All 15 browser acceptance tests passed cleanly with 0 errors:

1. **Autoplay:** Advances slide after 5000ms.
2. **Photograph Hover Pause:** Hovering over the active card halts autoplay.
3. **Automatic Resume:** Moving cursor away from the photograph resumes autoplay.
4. **Background Whitespace Hover:** Cursor over empty gallery background space does NOT stop autoplay.
5. **Infinite Looping:** Advancing past the last slide wraps to 0; reversing from 0 wraps to end.
6. **Circular Navigation Dots:** Inactive dots are 8px circular (`border-radius: 50%`); active dot is 10px circular.
7. **Explicit Pause/Play:** Pause button stops autoplay and updates `aria-pressed`, label, and icon (`⏸` / `▶`).
8. **Lightbox Pause:** Opening lightbox modal halts autoplay; closing resumes.
9. **Inactive Tab Pause:** `visibilitychange` to hidden halts autoplay; returning resumes.
10. **Mobile Swipe:** Touch swipe advances active slide.
11. **Reduced Motion:** `prefers-reduced-motion: reduce` initializes autoplay in paused state.
12. **Empty Gallery:** Empty `/api/gallery` response renders neutral empty state with crest without crashing.
13. **Single Photograph:** Single item renders properly with zero layout issues and no auto-scroll errors.
14. **Multiple Photographs:** 7 photographs render with 3D coverflow card positioning and reflections.
15. **Visual Capture:** Full HD and mobile screenshots captured in both light and dark modes.

---

## 4. User Acceptance Test (UAT) Alignment & Visual Acceptance

In `RICHSTEVE_ACADEMY_LIVE_UAT_TEST_CASES(1).md`:
- **Item CLD-06** updated to:
  - *Steps:* "Configure developer gallery in frontend/data/gallery.json; verify branded watermark, circular dots, photo hover-pause, and administrator access removal."
  - *Expected Result:* "Public gallery displays stationary school crest watermark (5.5% light / 7.5% dark), circular dots (8px/10px), photograph-specific hover pause; admin gallery UI removed (404) and mutation endpoints rejected (403)."

### Visual Acceptance Screenshots (Branded Watermark Background)
14 browser screenshots were captured at 100% zoom across 6 responsive viewports (320px, 390px, 768px, 1024px, 1440px, 1920px) in both light and dark modes, plus lightbox and pause states:
- `gallery_watermark_light_320.png` / `gallery_watermark_dark_320.png`
- `gallery_watermark_light_390.png` / `gallery_watermark_dark_390.png`
- `gallery_watermark_light_768.png` / `gallery_watermark_dark_768.png`
- `gallery_watermark_light_1024.png` / `gallery_watermark_dark_1024.png`
- `gallery_watermark_light_1440.png` / `gallery_watermark_dark_1440.png`
- `gallery_watermark_light_1920.png` / `gallery_watermark_dark_1920.png`
- `gallery_watermark_lightbox.png`
- `gallery_watermark_paused.png`

All visual acceptance criteria passed: official school crest displayed stationary at calibrated 5.5% (light) / 7.5% (dark) opacity, subtle 24s ambient lighting animation, clean white light mode, refined charcoal slate dark mode, accessible controls, and no layout shifts or horizontal overflow.

---

## 5. Conclusion

All verification suites pass without errors or regressions. The School Gallery is strictly developer-controlled, administrator access has been eliminated, public visual design and carousel interactions are preserved, and all safety gates remain intact.
