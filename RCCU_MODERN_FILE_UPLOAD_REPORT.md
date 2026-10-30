# RCCU Modern File Upload UI Redesign Report
**Phase 24.4 — Modern File Upload UI Redesign: Reference Image Matching + Drag & Drop**  
**Project:** Richsteve Academy (RCCU) School Management System  
**Date:** October 2026  
**Status:** Implemented & Verified  

---

## 1. Executive Summary

Phase 24.4 modernizes the file intake pipeline on the public student registration form by introducing the reusable `RegistrationFileUpload` component. The component accurately replicates the user-provided design reference ([upload-reference.png](file:///home/learn2earnlab/Richsteve-website/frontend/static/assets/design/upload-reference.png), derived from `media_1793327998739_b2bcbfda.png`), adapting its clean, minimal aesthetic to official Richsteve Academy branding (`#002045` navy, `#FED65B` gold, `#EEF4FF` soft light-blue backdrop).

---

## 2. Visual Architecture & Reference Matching

```
┌────────────────────────────────────────────────────────┐  ◄── .upload-card-outer (#EEF4FF, radius: 22px)
│                                                        │
│  ┌──────────────────────────────────────────────────┐  │  ◄── .upload-card-inner (#FFFFFF, radius: 16px)
│  │                                                  │  │
│  │             Upload your files                    │  │  ◄── .upload-heading
│  │        Files should be .jpg, .png, .pdf          │  │  ◄── .upload-subtext
│  │                                                  │  │
│  │  ┌ - - - - - - - - - - - - - - - - - - - - - ┐   │  │  ◄── .upload-dropzone (2px dashed #93c5fd)
│  │  |                                           |   │  │
│  │  |                     ↑                     |   │  │  ◄── Upload tray & arrow SVG icon
│  │  |                                           |   │  │
│  │  |        Drag & Drop your Files or          |   │  │  ◄── .upload-instruction
│  │  |            Max. file size 10MB            |   │  │  ◄── .upload-max-size
│  │  |                                           |   │  │
│  │  |              [Browse Files]               |   │  │  ◄── .upload-browse-btn (Navy #002045)
│  │  |                                           |   │  │
│  │  └ - - - - - - - - - - - - - - - - - - - - - ┘   │  │
│  └──────────────────────────────────────────────────┘  │
└────────────────────────────────────────────────────────┘
```

---

## 3. Component Specification: `RegistrationFileUpload`

The component ([RegistrationFileUpload.tsx](file:///home/learn2earnlab/Richsteve-website/frontend/react/src/RegistrationFileUpload.tsx)) encapsulates:

1. **HTML5 Native Drag-and-Drop:**
   - Highlights the dashed perimeter with active background state on `dragover` (`.is-drag-over`: `#e0edff` background, `#1d4ed8` active border).
   - Validates dropped files against configured MIME types, file extensions, and byte size limits.
2. **Keyboard Accessibility:**
   - Drop zone is focusable (`tabIndex={0}`, `role="button"`).
   - Actuating `Enter` or `Space` triggers the hidden native file input.
   - Screen-reader accessible `aria-label` declaring file requirements.
3. **Validation Engine:**
   - Strict size bounds (5 MB for Passport; 10 MB for Academic Result).
   - Strict format matching (Passport: JPEG, PNG, GIF; Academic Result: PDF, JPEG, PNG, GIF).
   - Real-time client error surfacing via `onError(msg)`.
4. **Conditional Square 1:1 Preview:**
   - **Hidden Before Upload:** No empty gray containers or unpopulated placeholder boxes.
   - **Aspect Ratio 1:1:** Sized to `width: min(100%, 240px); aspect-ratio: 1 / 1; border-radius: 14px; overflow: hidden; background: #f8fafc;`.
   - **Image Previews:** Rendered with `object-fit: contain; object-position: center;` to prevent cropping or distorting student portraits and academic certificates.
   - **PDF Previews:** Rendered via `.pdf-card-preview` with red PDF badge, truncated filename, `"✓ Uploaded successfully"`, and `"View Document"` link.
   - **Replace & Remove Actions:** Dedicated `"Replace"` and `"Remove"` controls. Removing a file immediately clears the preview and recalculates registration progress.

---

## 4. Application Deployments in Registration Form

### 4.1 Student Passport Photograph
- **Heading:** `"Upload Student Passport Photograph *"`
- **Subtext:** `"JPG, JPEG or PNG — Maximum 5 MB"`
- **Drop Instruction:** `"Drag & Drop Your Photo Here"`
- **Action Button:** `"Browse Files"`
- **Context:** Rendered directly beneath the 7-point **Passport Photograph Requirements Card** and paired with the mandatory `passport_confirmed` confirmation checkbox and `uniform_exception` workflow.

### 4.2 Previous Academic Result
- **Heading:** `"Upload Previous Academic Result" + (resultMandatory ? ' *' : ' (Optional)')`
- **Subtext:** `"PDF, JPG, JPEG or PNG — Maximum 10 MB"`
- **Drop Instruction:** `"Drag & Drop Your Result Here"`
- **Action Button:** `"Browse Files"`
- **Context:** Enforces existing class rules (Primary 6 result for JSS 1, last-term result for transfers, previous report for Primary 2–6, optional for early childhood Nursery/Primary 1 without transfer).

---

## 5. Verification & Testing

- **React Unit Tests:** **38 / 38 passed (0 failed)** (`cd frontend/react && npm test`)
  - Includes new suite verifying drag-and-drop events, card layout, Browse Files interaction, and square preview geometry.
- **Production Build:** `npm run build` compiled cleanly with 0 TypeScript/Vite errors.
- **Go Backend Tests:** **All Go packages passed (0 failed)** (`cd backend && go test ./...`).
- **Responsive Testing:** Verified layout stability across 1440px (Desktop), 768px (Tablet), and 390px (Mobile) with 0px horizontal overflow.
- **Safety Safeguards:** No database modifications, no backend API changes, no git commits, no git pushes, and migration 025 remains safe in `migration_025_draft.sql`.

