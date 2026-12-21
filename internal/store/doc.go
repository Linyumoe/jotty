// Package store is Jotty's SQL persistence layer: users, sessions, memos,
// comments, reactions, images, titles, badges, API tokens, settings, visit
// statistics and backup import/export. Every exported function takes a
// context and a *sql.DB and returns sentinel errors (ErrXxx) or wrapped
// errors that the HTTP layer maps to flash codes or API responses.
//
// Invariants owned by this package:
//   - Visible memo reads go through visibleScope (SPEC §3.4, §4.1): invisible
//     notes return no rows (404 at the HTTP layer) and never leak counts or
//     tags. The owner can see other users' public/login notes but never
//     another user's private note.
//   - Deleting a memo is a soft delete (memos.deleted_at). The note vanishes
//     from every visible scope but keeps its images and reactions so the
//     author (or the owner, never for another user's private note) can
//     restore it within TrashRetentionDays. Permanent removal deletes rows in
//     one transaction and returns the image directories to remove from disk.
//   - Visit statistics store per-day counters plus one salted hash per
//     (day, visitor); raw IP addresses and user agents are never persisted,
//     and UV hash rows are pruned the next day after a 90-day retention.
//   - API tokens persist only their SHA-256 hash (api_tokens.token_hash) and
//     a short display prefix; the plaintext is shown exactly once.
package store
