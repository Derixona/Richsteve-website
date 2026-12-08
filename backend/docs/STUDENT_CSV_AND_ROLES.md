# Student information CSV and supported roles

Office **admin and admin-staff** can preview and confirm imports from the student
directory. It creates information records, not login accounts or parent links.
Manual add uses the same validated import transaction.

```csv
full_name,reg_number,class,session,gender
Ada Example,RSA-2026-001,Primary 4,2026/2027,female
Tunde Example,RSA-2026-002,Primary 4,2026/2027,male
```

- Required headers: full_name, reg_number, class, session. Optional: gender only.
- Full name: 2–150 characters; admission number: 1–50 characters, required and
  case-insensitively unique both within the CSV and against existing records.
- Class and session must exactly match configured names. Gender: male, female or
  blank. Maximum 500 pupils and a request under 1 MB; quote CSV values normally.
- Preview checks the same constraints as confirmation but does not persist records.
  Confirmation rechecks under the import lock, so stale previews cannot bypass
  duplicate protection. A validation error rejects the batch.
- Unsupported headers are rejected, including email/contact, password, photo,
  passport and document fields. There is no attachment column or file upload.
- Import does not send student activation messages, create parent accounts or grant
  parent access. No student passport/admission-document upload is supported for
  any role. Existing stored records/files are retained.

Parents register themselves with their own password and sign in immediately. The
office uses **Link parent** for an existing account only after relationship
verification. A contact email or phone match is not authorization. Parents cannot
self-link children, prepare marks, add Principal remarks or publish results.

The class teacher prepares/submits the result cohort. Both office roles review,
add Principal remarks, publish, unpublish and return corrections. Unpublish alone
never unlocks teacher editing. The main admin additionally reviews held/exhausted
notification deliveries. The student dashboard layout remains for future use but
student login, registration and activation remain inactive.
