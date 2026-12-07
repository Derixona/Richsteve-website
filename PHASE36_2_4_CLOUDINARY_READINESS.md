# Phase 36.2.4 — Cloudinary Readiness

**Project:** Richsteve Academy School Management System  
**Phase Status:** **BLOCKED (Cloudinary PDF Delivery HTTP 401 Requires Account Security Setting Update & Re-Verification)**  
**Safety Compliance:** Zero real student/staff documents uploaded, zero production configuration changes, synthetic test files only upon explicit authorization.

---

## 1. Initial State & Historical Evidence

Inspected [phase36-2-evidence/logs/cloudinary_paystack_probe.log](file:///home/student/Richsteve-website/phase36-2-evidence/logs/cloudinary_paystack_probe.log) and [phase36-2-evidence/logs/go_cloudinary_paystack_tests.log](file:///home/student/Richsteve-website/phase36-2-evidence/logs/go_cloudinary_paystack_tests.log):

- Unit & mocked tests in `services` and `handlers` (`TestStoreUploadsAsAuthenticatedAssetOnTheWire`, `TestSignedURLIsSignedAndAuthenticated`, `TestOpenDocumentDeliversAPDFAndOpenStillRefusesIt`, `TestBrowserNeverTalksToCloudinaryDirectly`, `TestPartialCloudinaryConfigurationDoesNotSilentlyWriteLocalFiles`) passed against `httptest` stubs.
- **Prior External Synthetic Probe (`cloudinary_paystack_probe.log`):**
  - `invalid credentials store rejection PASS`
  - `png store PASS (authenticated)`
  - `png signed fetch PASS: contentType=image/png bytesMatch=true len=70`
  - `png unsigned fetch HTTP status=401` (unsigned access properly refused)
  - `png delete PASS` (with `WARN still fetchable (CDN cache)` immediately after delete)
  - `pdf store PASS (authenticated)`
  - **`pdf signed fetch FAIL: cloudinary: fetch asset: unexpected status 401`**
  - `pdf delete PASS`

---

## 2. Detailed Implementation Audit

### 2.1 Upload & Storage Routing ([upload_storage.go](file:///home/student/Richsteve-website/backend/handlers/upload_storage.go), [cloudinary_service.go](file:///home/student/Richsteve-website/backend/services/cloudinary_service.go))
- **Env Configuration:** Reads `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET`.
  - If all 3 are unset: returns `nil, nil` (allowed only in `APP_ENV=development|test`, where local `UPLOAD_ROOT` is used; `APP_ENV=production|staging` refuses to start via `ValidateDeploymentConfiguration` and `StoreUpload` returns `ErrDurableStorageUnavailable`).
  - If 1 or 2 are set (partial config): fails loudly rather than silently writing to ephemeral container disk.
- **Unguessable Naming & Extension Stripping:**
  - Callers generate `<prefix>_<32-char-random-hex>.<ext>` via `uploadToken()` (`crypto/rand`).
  - `CloudinaryPublicID` strips `/static/uploads/` and the trailing file extension before calling Cloudinary, ensuring the upload public ID and signed delivery public ID match identically.

### 2.2 Signed Upload & Delivery Enforcement ([cloudinary_service.go](file:///home/student/Richsteve-website/backend/services/cloudinary_service.go#L160-L361))
- **Upload Delivery Type:** `Store()` uploads with `Type: api.Authenticated`, `Overwrite: true`, and explicitly verifies `result.Type == "authenticated"` in the response (deleting the asset immediately if Cloudinary ever stored it under another delivery type). It also checks `result.Error.Message` because the Cloudinary Go SDK does not automatically return API-level upload errors as Go `error` values.
- **Signed Delivery URLs:** `newCloudinaryClient` enables `cld.Config.URL.SignURL = true`; `SignedURL` overrides `asset.DeliveryType = api.Authenticated`.
- **Server-Side Proxy Only (No Browser Direct Access):**
  - Signed URLs are never logged, rendered in templates, or returned to browsers.
  - `AvatarHandler.ServeAvatar` ([avatars.go](file:///home/student/Richsteve-website/backend/handlers/avatars.go)), `AdmissionDocumentHandler.ServeDocument` ([admission_documents.go](file:///home/student/Richsteve-website/backend/handlers/admission_documents.go)), `GalleryHandler.ServeGalleryPhoto`, and `RoyaltyHandler.ServeRoyaltyPhoto` fetch bytes server-side (`Open` / `OpenDocument`) with a `15s` timeout (`cloudinaryFetchTimeout`) and `5 MiB` read cap (`maxCloudinaryAssetBytes`).

### 2.3 Root Cause of PDF Delivery HTTP 401
1. **How PDFs Are Stored & Requested:**
   - `Store()` calls `s.client.Upload.Upload(ctx, r, uploader.UploadParams{ PublicID: publicID, Type: api.Authenticated, Overwrite: &overwrite })` without setting `ResourceType` (defaulting to Cloudinary's `image` resource type, format `pdf`).
   - `SignedURL()` builds the signed delivery URL via `s.client.Image(publicID)` (`.../image/authenticated/s--...--/<publicID>`).
2. **Why Cloudinary Returns HTTP 401 on PDFs (While PNGs Return 200):**
   - By default, Cloudinary accounts restrict delivery of PDF and ZIP files under the `image` resource type at the CDN layer, returning **HTTP 401** (`unexpected status 401`) even for validly signed `authenticated` URLs.
   - Note that [backend/cmd/integration-check/main.go](file:///home/student/Richsteve-website/backend/cmd/integration-check/main.go#L111) already identifies this exact setting:
     `"signed delivery failed (for a PDF, check Settings > Security > PDF and ZIP files delivery)"`.
   - Because `OpenDocument` relies on `s.client.Image(publicID)` (supporting PDF, JPEG, and PNG documents uniformly through `CloudinaryPublicID`, which strips extensions), **either**:
     - **Option A (Recommended — Zero Code Change):** Enable **"Allow delivery of PDF and ZIP files"** in Cloudinary Console -> **Settings** -> **Security**; **or**
     - **Option B (Code Alternative if Option A is not desired by owner):** Store/deliver PDFs under `resource_type = raw` (which requires preserving `.pdf` in the `raw` public ID, using `s.client.Raw(...)` for `SignedURL`, and `AssetType: api.Raw` for `DeleteAssets`). Note Option B adds format-branching complexity and risks breaking extension-stripped paths if not migrated carefully.

### 2.4 File Access Permissions, AuthZ, Validation, Size Limits & Deletion
- **Authentication & Authorization (`PASS`):**
  - `/static/uploads/{rest:.*}` requires `AuthMiddleWare` + `AvatarHandler.ServeAvatar`: resolves DB owner across `students`, `teachers`, `parents`, `admin_credentials`; enforces self/admin/staff(non-admin-avatar)/assigned-teacher/verified-parent rules (`mayViewAvatar`).
  - Public `/static/` mount is hardened with `helpers.NoUploadsServed("uploads")` and `helpers.NoDirectoryListing(...)`.
  - `/registration/{id}/document` requires `RequireAnyRole("admin", "staff")` + handler role re-check + `/static/uploads/documents/` prefix validation + `Cache-Control: private, no-store` + audit logging.
- **Maximum File Size & Body Limits (`upload_limits.go`, `registration.go`):**
  - Single avatar / document max size: **`5 MiB`** (`maxAvatarUploadBytes = 5 << 20`).
  - Single upload request body cap: **`6 MiB`** (`maxAvatarUploadBodyBytes = 5 MiB + 1 MiB`) via `http.MaxBytesReader` before `ParseMultipartForm`.
  - Registration application body cap (passport + academic result): **`11 MiB`** (`maxRegistrationBodyBytes = 2*5 MiB + 1 MiB`).
- **Content-Type & File Validation (`admin_settings.go`, `admission_documents.go`):**
  - Avatars (`validateAvatarFile`): allowlisted extensions (`.jpg`, `.jpeg`, `.png`, `.gif`), 512-byte `http.DetectContentType` MIME check (`image/jpeg`, `image/png`, `image/gif`), full header decode via `image.DecodeConfig`, and rewind to byte 0.
  - Admission documents (`validateAdmissionDocument`): allowlisted extensions (`.pdf`, `.jpg`, `.jpeg`, `.png`) mapped 1:1 to `http.DetectContentType` (`application/pdf`, `image/jpeg`, `image/png`), and rewind to byte 0.
  - Proxy delivery checks: `Open` refuses any non-`image/*` response; `OpenDocument` allows only `application/pdf`, `image/jpeg`, `image/png`.
- **File Deletion (`cloudinary_service.go:389-407`):**
  - Calls `Admin.DeleteAssets` with `AssetType: api.Image`, `DeliveryType: api.Authenticated`.
  - Replaced avatars and failed registration uploads are cleaned up via `deleteUploadQuietly` (`context.WithoutCancel`, 15s timeout).
  - **Minor Observation (`CDN cache after delete`):** `DeleteAssetsParams` does not pass `Invalidate: api.Bool(true)`, explaining the `WARN still fetchable (CDN cache)` observed immediately after deletion in `cloudinary_paystack_probe.log`. Adding `Invalidate: api.Bool(true)` is a safe optional hardening step (does not affect business logic).

---

## 3. Required Owner Actions

1. **Enable PDF/ZIP Delivery in Cloudinary Console:**
   - Log into Cloudinary Console -> **Settings** (gear icon) -> **Security**.
   - Locate **"PDF and ZIP files delivery"** (or **"Allow delivery of PDF and ZIP files"**) and enable it, then click **Save**.
2. **Confirm Credentials:** Confirm `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, and `CLOUDINARY_API_SECRET` in Render match this Cloudinary account.
3. **Authorize Synthetic Verification Probe:** Explicitly authorize running:
   ```bash
   INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check cloudinary
   ```
   (Uses only a 1x1 synthetic PNG and 1-page synthetic PDF and deletes both immediately.)

---

## 4. Current Phase Verdict

- **Upload Auth, Validation, Size Limits, Proxy Security:** **PASS** (verified by code inspection and unit/mocked tests).
- **Live Cloudinary Image Upload/Signed Fetch/Delete:** Previously verified (`cloudinary_paystack_probe.log`), pending re-verification in Phase 36.2.6.
- **Live Cloudinary PDF Signed Delivery:** **BLOCKED** — HTTP `401` due to Cloudinary account Security setting disabling PDF/ZIP delivery under `image` resource type.
