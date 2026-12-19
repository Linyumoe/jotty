package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Linyumoe/jotty/internal/db"
)

// Import-side persistence for the owner-only full-site export ZIP (v0.26.0).
// The HTTP layer parses and validates the archive into an ImportPlan; this file
// applies it inside one BEGIN IMMEDIATE transaction, using callbacks supplied
// by the server to materialise image and avatar files.
//
// Rules:
//   - Existing users are matched case-insensitively by username and never have
//     their password, role, status or display name overwritten. Grants are
//     merged (union) and a worn title/badge is only restored when the account
//     currently wears none. An avatar is only restored when the account has none.
//   - Missing users are created as regular members with must_change_password=1
//     and an unusable shared random hash: imported archives never contain
//     password material, so the owner resets their passwords later.
//   - Missing titles / badges are created by name (capped at MaxTitles /
//     MaxBadges). Existing entries are reused.
//   - Notes identical to an existing row (same author, created_at, content) are
//     skipped, making repeated imports idempotent without losing legitimate
//     duplicates inside the archive.
//   - Image rows are keyed by base_key; existing keys are skipped. Reaction
//     counts are restored as synthetic actor rows ("import:<memo>:<emoji>:<n>").

// ImportCatalog is one title or badge library entry from the archive.
// System marks the built-in「站长」badge (v0.27.0): the target site already
// owns that badge, so imports map to the local row instead of creating one.
type ImportCatalog struct {
	Name   string
	Color  string
	Icon   string
	System bool
}

// ImportUser is one member from users_public.json (v1 or v2).
type ImportUser struct {
	Username      string
	DisplayName   string
	Status        string
	CreatedAt     string
	AvatarKey     string
	GrantedTitles []string
	WornTitle     string
	GrantedBadges []string
	WornBadge     string
}

// ImportImage is one image row attached to an imported note. The file
// variants are materialised through ImportHooks.CopyImage.
type ImportImage struct {
	BaseKey string
	Mime    string
	Width   int
	Height  int
}

// ImportReaction is one aggregated emoji count for an imported note.
type ImportReaction struct {
	Emoji string
	Count int
}

// ImportNote is one note from notes.json.
type ImportNote struct {
	Author     string
	Content    string
	Visibility string
	Tags       []string
	Pinned     bool
	CreatedAt  string
	UpdatedAt  string
	Reactions  []ImportReaction
	Images     []ImportImage
}

// ImportPlan is the validated archive ready to be applied.
type ImportPlan struct {
	// PasswordHash is the random argon2id hash assigned to newly created
	// members (the plaintext is discarded by the caller).
	PasswordHash string
	Users        []ImportUser
	Titles       []ImportCatalog
	Badges       []ImportCatalog
	Notes        []ImportNote
}

// ImportHooks materialises media files referenced by the plan. Both callbacks
// are invoked inside the database transaction; the caller is responsible for
// removing already-written directories when the import fails.
type ImportHooks struct {
	// CopyImage writes the variant files for baseKey into the scope directory
	// ("public" -> uploads, "private" -> private_uploads) and returns the
	// full / medium / thumb byte sizes.
	CopyImage func(scope, baseKey, mime string) (full, medium, thumb int64, err error)
	// CopyAvatar writes the avatar variants for avatarKey into avatars/.
	CopyAvatar func(avatarKey string) error
}

// ImportResult summarises what an import changed, for the admin UI summary.
type ImportResult struct {
	UsersMatched      int
	UsersCreated      []string
	TitlesCreated     int
	BadgesCreated     int
	GrantsAdded       int
	NotesImported     int
	NotesSkipped      int
	ImagesImported    int
	ImagesSkipped     int
	ReactionsImported int
	AvatarsImported   int
	Warnings          []string
}

const maxImportedReactionRowsPerNote = 5000

func importColor(c string) string {
	switch c {
	case "auto", "primary", "secondary", "tertiary", "rose", "amber", "emerald", "sky", "violet":
		return c
	}
	return "auto"
}

// ApplyImport applies plan inside a single transaction. Any error rolls the
// database back; files already written through hooks must be cleaned by the
// caller when err != nil.
func ApplyImport(ctx context.Context, sqlDB *sql.DB, ownerID int64, plan *ImportPlan, hooks ImportHooks) (ImportResult, error) {
	var res ImportResult
	if plan == nil {
		return res, errors.New("empty import plan")
	}
	if strings.TrimSpace(plan.PasswordHash) == "" {
		return res, errors.New("import plan is missing a password hash for new users")
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	now := db.Now()
	var grantedBy any
	if ownerID > 0 {
		grantedBy = ownerID
	}

	// --- existing catalogs ---
	titleIDs := map[string]int64{}
	titleCount := 0
	if rows, err := tx.QueryContext(ctx, `SELECT id, name FROM titles ORDER BY id`); err != nil {
		return res, err
	} else {
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return res, err
			}
			titleIDs[strings.ToLower(strings.TrimSpace(name))] = id
			titleCount++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return res, err
		}
		rows.Close()
	}
	badgeIDs := map[string]int64{}
	badgeCount := 0
	if rows, err := tx.QueryContext(ctx, `SELECT id, name FROM badges ORDER BY id`); err != nil {
		return res, err
	} else {
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return res, err
			}
			badgeIDs[strings.ToLower(strings.TrimSpace(name))] = id
			badgeCount++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return res, err
		}
		rows.Close()
	}

	for _, item := range plan.Titles {
		name := strings.TrimSpace(item.Name)
		key := strings.ToLower(name)
		if key == "" {
			continue
		}
		if _, ok := titleIDs[key]; ok {
			continue
		}
		if titleCount >= MaxTitles {
			res.Warnings = append(res.Warnings, fmt.Sprintf("头衔数量已达上限 %d，忽略「%s」", MaxTitles, name))
			continue
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO titles (name, color, icon, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			name, importColor(item.Color), item.Icon, now, now)
		if err != nil {
			return res, err
		}
		id, err := r.LastInsertId()
		if err != nil {
			return res, err
		}
		titleIDs[key] = id
		titleCount++
		res.TitlesCreated++
	}
	for _, item := range plan.Badges {
		name := strings.TrimSpace(item.Name)
		key := strings.ToLower(name)
		if key == "" {
			continue
		}
		if item.System || strings.EqualFold(name, SystemBadgeName) {
			// The target site always has its own system badge; map the archive
			// name to it (creating it only if somehow missing) and never count
			// it against the library cap.
			if _, ok := badgeIDs[key]; !ok {
				sysID, serr := ensureSystemBadgeTx(ctx, tx)
				if serr != nil {
					return res, serr
				}
				badgeIDs[key] = sysID
			}
			continue
		}
		if _, ok := badgeIDs[key]; ok {
			continue
		}
		if badgeCount >= MaxBadges {
			res.Warnings = append(res.Warnings, fmt.Sprintf("徽标数量已达上限 %d，忽略「%s」", MaxBadges, name))
			continue
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO badges (name, color, icon, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			name, importColor(item.Color), item.Icon, now, now)
		if err != nil {
			return res, err
		}
		id, err := r.LastInsertId()
		if err != nil {
			return res, err
		}
		badgeIDs[key] = id
		badgeCount++
		res.BadgesCreated++
	}
	sysBadgeID, err := systemBadgeIDTx(ctx, tx)
	if err != nil {
		return res, err
	}

	// --- existing users ---
	type existingUser struct {
		id        int64
		avatarKey sql.NullString
		titleID   sql.NullInt64
		badgeID   sql.NullInt64
	}
	existing := map[string]*existingUser{}
	if rows, err := tx.QueryContext(ctx, `SELECT id, username, avatar_key, title_id, badge_id FROM users`); err != nil {
		return res, err
	} else {
		for rows.Next() {
			var u existingUser
			var username string
			if err := rows.Scan(&u.id, &username, &u.avatarKey, &u.titleID, &u.badgeID); err != nil {
				rows.Close()
				return res, err
			}
			existing[strings.ToLower(strings.TrimSpace(username))] = &u
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return res, err
		}
		rows.Close()
	}

	userIDs := map[string]int64{}
	// Copied avatars are written once per key even if two accounts reference it.
	copiedAvatars := map[string]bool{}
	copyAvatar := func(key string) error {
		if key == "" || hooks.CopyAvatar == nil || copiedAvatars[key] {
			return nil
		}
		if err := hooks.CopyAvatar(key); err != nil {
			return err
		}
		copiedAvatars[key] = true
		return nil
	}

	for _, iu := range plan.Users {
		username := strings.TrimSpace(iu.Username)
		key := strings.ToLower(username)
		if key == "" {
			continue
		}
		if _, dup := userIDs[key]; dup {
			res.Warnings = append(res.Warnings, fmt.Sprintf("导出包中用户名 @%s 重复，已忽略后一条", username))
			continue
		}
		var uid int64
		if eu, ok := existing[key]; ok {
			uid = eu.id
			res.UsersMatched++
			if iu.AvatarKey != "" && (!eu.avatarKey.Valid || eu.avatarKey.String == "") {
				if err := copyAvatar(iu.AvatarKey); err != nil {
					return res, err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE users SET avatar_key = ?, avatar_updated_at = ?, updated_at = ? WHERE id = ?`,
					iu.AvatarKey, now, now, uid); err != nil {
					return res, err
				}
				eu.avatarKey = sql.NullString{String: iu.AvatarKey, Valid: true}
				res.AvatarsImported++
			}
		} else {
			var avatarKey sql.NullString
			var avatarUpdated any
			if iu.AvatarKey != "" {
				if err := copyAvatar(iu.AvatarKey); err != nil {
					return res, err
				}
				avatarKey = sql.NullString{String: iu.AvatarKey, Valid: true}
				avatarUpdated = now
				res.AvatarsImported++
			}
			displayName := strings.TrimSpace(iu.DisplayName)
			if displayName == "" {
				displayName = username
			}
			status := "active"
			if iu.Status == "disabled" {
				status = "disabled"
			}
			createdAt := iu.CreatedAt
			if createdAt == "" {
				createdAt = now
			}
			r, err := tx.ExecContext(ctx, `INSERT INTO users
				(username, display_name, password_hash, role, status, must_change_password,
				 avatar_key, avatar_updated_at, created_at, updated_at)
				VALUES (?, ?, ?, 'user', ?, 1, ?, ?, ?, ?)`,
				username, displayName, plan.PasswordHash, status, avatarKey, avatarUpdated, createdAt, now)
			if err != nil {
				return res, err
			}
			id, err := r.LastInsertId()
			if err != nil {
				return res, err
			}
			uid = id
			userIDs[key] = uid
			existing[key] = &existingUser{id: uid, avatarKey: avatarKey}
			res.UsersCreated = append(res.UsersCreated, username)
			// Fresh accounts must end up in the map with their new id.
			existing[key].id = uid
		}
		userIDs[key] = uid

		// --- grants: union with existing rows, worn only when currently empty ---
		eu := existing[key]
		if eu == nil {
			eu = &existingUser{id: uid}
			existing[key] = eu
		}
		wornTitleID := int64(0)
		if name := strings.TrimSpace(iu.WornTitle); name != "" {
			if id, ok := titleIDs[strings.ToLower(name)]; ok {
				wornTitleID = id
			}
		}
		seen := map[string]bool{}
		for _, name := range append(append([]string{}, iu.GrantedTitles...), iu.WornTitle) {
			nk := strings.ToLower(strings.TrimSpace(name))
			if nk == "" || seen[nk] {
				continue
			}
			seen[nk] = true
			tid, ok := titleIDs[nk]
			if !ok {
				continue
			}
			r, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_titles (user_id, title_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
				uid, tid, now, grantedBy)
			if err != nil {
				return res, err
			}
			if n, _ := r.RowsAffected(); n > 0 {
				res.GrantsAdded++
			}
		}
		if !eu.titleID.Valid && wornTitleID > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET title_id = ?, updated_at = ? WHERE id = ?`, wornTitleID, now, uid); err != nil {
				return res, err
			}
			eu.titleID = sql.NullInt64{Int64: wornTitleID, Valid: true}
		}

		wornBadgeID := int64(0)
		if name := strings.TrimSpace(iu.WornBadge); name != "" {
			if id, ok := badgeIDs[strings.ToLower(name)]; ok {
				wornBadgeID = id
			}
		}
		// System badge (v0.27.0): only the local owner may hold or wear it.
		if uid != ownerID {
			if wornBadgeID == sysBadgeID && sysBadgeID > 0 {
				wornBadgeID = 0
			}
		}
		seenBadge := map[string]bool{}
		for _, name := range append(append([]string{}, iu.GrantedBadges...), iu.WornBadge) {
			nk := strings.ToLower(strings.TrimSpace(name))
			if nk == "" || seenBadge[nk] {
				continue
			}
			seenBadge[nk] = true
			bid, ok := badgeIDs[nk]
			if !ok {
				continue
			}
			if bid == sysBadgeID && sysBadgeID > 0 && uid != ownerID {
				continue
			}
			r, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
				uid, bid, now, grantedBy)
			if err != nil {
				return res, err
			}
			if n, _ := r.RowsAffected(); n > 0 {
				res.GrantsAdded++
			}
		}
		// A worn badge is only restored when the account currently wears none.
		// For the owner, the default system badge (worn automatically since
		// v0.27.0) does not block restoring the archive's explicit worn badge.
		restoreWorn := !eu.badgeID.Valid
		if uid == ownerID && wornBadgeID > 0 && eu.badgeID.Valid && sysBadgeID > 0 && eu.badgeID.Int64 == sysBadgeID {
			restoreWorn = true
		}
		if restoreWorn && wornBadgeID > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET badge_id = ?, updated_at = ? WHERE id = ?`, wornBadgeID, now, uid); err != nil {
				return res, err
			}
			eu.badgeID = sql.NullInt64{Int64: wornBadgeID, Valid: true}
		}
	}

	// --- existing note fingerprints + image keys for idempotent re-import ---
	noteCounts := map[string]int{}
	if rows, err := tx.QueryContext(ctx, `SELECT user_id, created_at, content FROM memos`); err != nil {
		return res, err
	} else {
		for rows.Next() {
			var userID int64
			var createdAt, content string
			if err := rows.Scan(&userID, &createdAt, &content); err != nil {
				rows.Close()
				return res, err
			}
			noteCounts[importNoteKey(userID, createdAt, content)]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return res, err
		}
		rows.Close()
	}
	imageKeys := map[string]bool{}
	if rows, err := tx.QueryContext(ctx, `SELECT base_key FROM memo_images`); err != nil {
		return res, err
	} else {
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				rows.Close()
				return res, err
			}
			imageKeys[key] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return res, err
		}
		rows.Close()
	}

	// --- notes, reactions, images ---
	for idx, in := range plan.Notes {
		authorKey := strings.ToLower(strings.TrimSpace(in.Author))
		uid, ok := userIDs[authorKey]
		if !ok {
			res.NotesSkipped++
			res.Warnings = append(res.Warnings, fmt.Sprintf("第 %d 条笔记的作者 @%s 不在导出包成员中，已跳过", idx+1, in.Author))
			continue
		}
		visibility := in.Visibility
		if visibility == "" {
			visibility = "public"
		}
		if visibility != "public" && visibility != "login" && visibility != "private" {
			res.NotesSkipped++
			res.Warnings = append(res.Warnings, fmt.Sprintf("第 %d 条笔记的可见范围无效，已跳过", idx+1))
			continue
		}
		createdAt := in.CreatedAt
		if createdAt == "" {
			createdAt = now
		}
		updatedAt := in.UpdatedAt
		if updatedAt == "" {
			updatedAt = createdAt
		}
		fp := importNoteKey(uid, createdAt, in.Content)
		if noteCounts[fp] > 0 {
			noteCounts[fp]--
			res.NotesSkipped++
			continue
		}
		pinned := 0
		if in.Pinned {
			pinned = 1
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO memos (user_id, content, tags, visibility, pinned, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			uid, in.Content, encodeTags(in.Tags), visibility, pinned, createdAt, updatedAt)
		if err != nil {
			return res, err
		}
		memoID, err := r.LastInsertId()
		if err != nil {
			return res, err
		}
		res.NotesImported++

		reactionRows := 0
		for _, rx := range in.Reactions {
			emoji := strings.TrimSpace(rx.Emoji)
			if emoji == "" || rx.Count <= 0 {
				continue
			}
			for i := 0; i < rx.Count; i++ {
				if reactionRows >= maxImportedReactionRowsPerNote {
					break
				}
				actor := fmt.Sprintf("import:%d:%s:%d", memoID, emoji, i)
				if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO reactions (memo_id, emoji, actor_key, created_at)
					VALUES (?, ?, ?, ?)`, memoID, emoji, actor, createdAt); err != nil {
					return res, err
				}
				reactionRows++
				res.ReactionsImported++
			}
		}

		scope := "public"
		if visibility != "public" {
			scope = "private"
		}
		for _, img := range in.Images {
			if img.BaseKey == "" || imageKeys[img.BaseKey] {
				res.ImagesSkipped++
				continue
			}
			if hooks.CopyImage == nil {
				res.ImagesSkipped++
				continue
			}
			full, medium, thumb, err := hooks.CopyImage(scope, img.BaseKey, img.Mime)
			if err != nil {
				return res, err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO memo_images
				(user_id, memo_id, storage_scope, base_key, mime, width, height, dominant_color,
				 size_bytes, medium_size_bytes, thumb_size_bytes, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?)`,
				uid, memoID, scope, img.BaseKey, img.Mime, img.Width, img.Height, full, medium, thumb, createdAt); err != nil {
				return res, err
			}
			imageKeys[img.BaseKey] = true
			res.ImagesImported++
		}
	}

	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

func importNoteKey(userID int64, createdAt, content string) string {
	return fmt.Sprintf("%d\x00%s\x00%s", userID, createdAt, content)
}
