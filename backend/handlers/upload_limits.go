package handlers

import "net/http"

// maxAvatarUploadBytes is the ceiling for a single avatar image, and it is the
// one place that number is written down. It is passed to ParseMultipartForm as
// the memory threshold AND used for the explicit per-file size check, so the
// two can no longer disagree.
const maxAvatarUploadBytes = 5 << 20

// maxAvatarUploadBodyBytes caps the ENTIRE request body, which is a different
// thing from the ParseMultipartForm argument and was the source of a real bug.
//
// ParseMultipartForm's argument is only the number of bytes Go buffers in
// memory before spilling file parts to temporary files in os.TempDir(). It
// does not reject a larger upload and it does not stop reading: every upload
// here is authenticated, but any logged-in student could send a multi-gigabyte
// body and have Go spool all of it to disk before the handler ever saw a byte
// -- with the temp files held for as long as the sender cared to keep the
// request open.
//
// The per-file Size check further down ran too late to help, and was bypassable
// besides: FormFile returns only the "avatar" part, so a small valid image sent
// alongside a second oversized part passed every check while the oversized part
// was still written to disk.
//
// MaxBytesReader fixes both by refusing the body at the socket. The allowance
// is the 5 MB image plus generous room for the small text fields and multipart
// boundaries.
const maxAvatarUploadBodyBytes = maxAvatarUploadBytes + (1 << 20)

// maxRegistrationBodyBytes caps the public application, which carries TWO files
// (passport and academic result), each allowed the full 5 MB. Sharing the
// one-file cap meant two legal files were refused with "Invalid registration form".
const maxRegistrationBodyBytes = 2*maxAvatarUploadBytes + (1 << 20)

// capAvatarUploadBody bounds the request body before any multipart parsing
// happens. Call it as the first statement of an upload handler.
//
// On overrun, MaxBytesReader makes the subsequent ParseMultipartForm fail with
// an error that every caller already reports as a 400, so a rejected oversized
// upload still produces a sensible response without any extra branching.
func capAvatarUploadBody(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarUploadBodyBytes)
}
