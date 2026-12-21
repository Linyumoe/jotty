package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Linyumoe/jotty/internal/db"
)

// ApplyImport applies plan inside a single transaction. Any error rolls the
// database back; files already written through hooks must be cleaned by the
// caller when err != nil.
func ApplyImport(ctx context.Context, sqlDB *sql.DB, ownerID int64, plan *ImportPlan, hooks ImportHooks) (ImportResult, error) {
	if plan == nil {
		return ImportResult{}, errors.New("empty import plan")
	}
	if strings.TrimSpace(plan.PasswordHash) == "" {
		return ImportResult{}, errors.New("import plan is missing a password hash for new users")
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var grantedBy any
	if ownerID > 0 {
		grantedBy = ownerID
	}
	run := &importRun{
		ctx:       ctx,
		tx:        tx,
		ownerID:   ownerID,
		grantedBy: grantedBy,
		plan:      plan,
		hooks:     hooks,
		now:       db.Now(),
		titleIDs:  map[string]int64{},
		badgeIDs:  map[string]int64{},
		userIDs:   map[string]int64{},
		existing:  map[string]*importExistingUser{},
	}
	if err := run.applyCatalogs(); err != nil {
		return run.res, err
	}
	if err := run.applyUsers(); err != nil {
		return run.res, err
	}
	if err := run.applyNotes(); err != nil {
		return run.res, err
	}
	if err := tx.Commit(); err != nil {
		return run.res, err
	}
	return run.res, nil
}

type importExistingUser struct {
	id        int64
	avatarKey sql.NullString
	titleID   sql.NullInt64
	badgeID   sql.NullInt64
}

// importRun carries the transaction and lookup tables for one ApplyImport call.
type importRun struct {
	ctx       context.Context
	tx        *sql.Tx
	ownerID   int64
	grantedBy any
	plan      *ImportPlan
	hooks     ImportHooks
	now       string
	res       ImportResult

	titleIDs   map[string]int64
	badgeIDs   map[string]int64
	sysBadgeID int64
	userIDs    map[string]int64
	existing   map[string]*importExistingUser
}

// applyCatalogs loads the existing title / badge libraries, creates the
// missing catalog rows within the per-library caps and resolves the local
// system badge id.
func (r *importRun) applyCatalogs() error {
	titleCount := 0
	if err := func() error {
		rows, err := r.tx.QueryContext(r.ctx, `SELECT id, name FROM titles ORDER BY id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			r.titleIDs[strings.ToLower(strings.TrimSpace(name))] = id
			titleCount++
		}
		return rows.Err()
	}(); err != nil {
		return err
	}
	badgeCount := 0
	if err := func() error {
		rows, err := r.tx.QueryContext(r.ctx, `SELECT id, name FROM badges ORDER BY id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			r.badgeIDs[strings.ToLower(strings.TrimSpace(name))] = id
			badgeCount++
		}
		return rows.Err()
	}(); err != nil {
		return err
	}

	for _, item := range r.plan.Titles {
		name := strings.TrimSpace(item.Name)
		key := strings.ToLower(name)
		if key == "" {
			continue
		}
		if _, ok := r.titleIDs[key]; ok {
			continue
		}
		if titleCount >= MaxTitles {
			r.res.Warnings = append(r.res.Warnings, fmt.Sprintf("头衔数量已达上限 %d，忽略「%s」", MaxTitles, name))
			continue
		}
		id, err := execInsertID(r.ctx, r.tx, `INSERT INTO titles (name, color, icon, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			name, importColor(item.Color), item.Icon, r.now, r.now)
		if err != nil {
			return err
		}
		r.titleIDs[key] = id
		titleCount++
		r.res.TitlesCreated++
	}
	for _, item := range r.plan.Badges {
		name := strings.TrimSpace(item.Name)
		key := strings.ToLower(name)
		if key == "" {
			continue
		}
		if item.System || strings.EqualFold(name, SystemBadgeName) {
			// The target site always has its own system badge; map the archive
			// name to it (creating it only if somehow missing) and never count
			// it against the library cap.
			if _, ok := r.badgeIDs[key]; !ok {
				sysID, serr := ensureSystemBadgeTx(r.ctx, r.tx)
				if serr != nil {
					return serr
				}
				r.badgeIDs[key] = sysID
			}
			continue
		}
		if _, ok := r.badgeIDs[key]; ok {
			continue
		}
		if badgeCount >= MaxBadges {
			r.res.Warnings = append(r.res.Warnings, fmt.Sprintf("徽标数量已达上限 %d，忽略「%s」", MaxBadges, name))
			continue
		}
		id, err := execInsertID(r.ctx, r.tx, `INSERT INTO badges (name, color, icon, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			name, importColor(item.Color), item.Icon, r.now, r.now)
		if err != nil {
			return err
		}
		r.badgeIDs[key] = id
		badgeCount++
		r.res.BadgesCreated++
	}
	sysBadgeID, err := systemBadgeIDTx(r.ctx, r.tx)
	if err != nil {
		return err
	}
	r.sysBadgeID = sysBadgeID
	return nil
}

// execInsertID inserts one title or badge row and returns its new id.
func execInsertID(ctx context.Context, tx *sql.Tx, query string, args ...any) (int64, error) {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// applyUsers matches existing accounts by username, creates missing ones and
// restores their title / badge grants and worn selections.
func (r *importRun) applyUsers() error {
	if err := func() error {
		rows, err := r.tx.QueryContext(r.ctx, `SELECT id, username, avatar_key, title_id, badge_id FROM users`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u importExistingUser
			var username string
			if err := rows.Scan(&u.id, &username, &u.avatarKey, &u.titleID, &u.badgeID); err != nil {
				return err
			}
			r.existing[strings.ToLower(strings.TrimSpace(username))] = &u
		}
		return rows.Err()
	}(); err != nil {
		return err
	}

	// Copied avatars are written once per key even if two accounts reference it.
	copiedAvatars := map[string]bool{}
	copyAvatar := func(key string) error {
		if key == "" || r.hooks.CopyAvatar == nil || copiedAvatars[key] {
			return nil
		}
		if err := r.hooks.CopyAvatar(key); err != nil {
			return err
		}
		copiedAvatars[key] = true
		return nil
	}

	for _, iu := range r.plan.Users {
		username := strings.TrimSpace(iu.Username)
		key := strings.ToLower(username)
		if key == "" {
			continue
		}
		if _, dup := r.userIDs[key]; dup {
			r.res.Warnings = append(r.res.Warnings, fmt.Sprintf("导出包中用户名 @%s 重复，已忽略后一条", username))
			continue
		}
		uid, err := r.upsertImportedUser(key, username, iu, copyAvatar)
		if err != nil {
			return err
		}
		r.userIDs[key] = uid

		// --- grants: union with existing rows, worn only when currently empty ---
		eu := r.existing[key]
		if eu == nil {
			eu = &importExistingUser{id: uid}
			r.existing[key] = eu
		}
		if err := r.applyUserTitles(uid, eu, iu); err != nil {
			return err
		}
		if err := r.applyUserBadges(uid, eu, iu); err != nil {
			return err
		}
	}
	return nil
}

// upsertImportedUser returns the local user id for one imported member,
// creating the account (and copying its avatar) when no match exists.
func (r *importRun) upsertImportedUser(key, username string, iu ImportUser, copyAvatar func(string) error) (int64, error) {
	if eu, ok := r.existing[key]; ok {
		uid := eu.id
		r.res.UsersMatched++
		if iu.AvatarKey != "" && (!eu.avatarKey.Valid || eu.avatarKey.String == "") {
			if err := copyAvatar(iu.AvatarKey); err != nil {
				return 0, err
			}
			if _, err := r.tx.ExecContext(r.ctx, `UPDATE users SET avatar_key = ?, avatar_updated_at = ?, updated_at = ? WHERE id = ?`,
				iu.AvatarKey, r.now, r.now, uid); err != nil {
				return 0, err
			}
			eu.avatarKey = sql.NullString{String: iu.AvatarKey, Valid: true}
			r.res.AvatarsImported++
		}
		return uid, nil
	}

	var avatarKey sql.NullString
	var avatarUpdated any
	if iu.AvatarKey != "" {
		if err := copyAvatar(iu.AvatarKey); err != nil {
			return 0, err
		}
		avatarKey = sql.NullString{String: iu.AvatarKey, Valid: true}
		avatarUpdated = r.now
		r.res.AvatarsImported++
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
		createdAt = r.now
	}
	id, err := execInsertID(r.ctx, r.tx, `INSERT INTO users
		(username, display_name, password_hash, role, status, must_change_password,
		 avatar_key, avatar_updated_at, created_at, updated_at)
		VALUES (?, ?, ?, 'user', ?, 1, ?, ?, ?, ?)`,
		username, displayName, r.plan.PasswordHash, status, avatarKey, avatarUpdated, createdAt, r.now)
	if err != nil {
		return 0, err
	}
	r.existing[key] = &importExistingUser{id: id, avatarKey: avatarKey}
	r.res.UsersCreated = append(r.res.UsersCreated, username)
	return id, nil
}

// applyUserTitles inserts granted titles and restores the worn title only
// when the account currently wears none.
func (r *importRun) applyUserTitles(uid int64, eu *importExistingUser, iu ImportUser) error {
	wornTitleID := int64(0)
	if name := strings.TrimSpace(iu.WornTitle); name != "" {
		if id, ok := r.titleIDs[strings.ToLower(name)]; ok {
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
		tid, ok := r.titleIDs[nk]
		if !ok {
			continue
		}
		res, err := r.tx.ExecContext(r.ctx, `INSERT OR IGNORE INTO user_titles (user_id, title_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
			uid, tid, r.now, r.grantedBy)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			r.res.GrantsAdded++
		}
	}
	if !eu.titleID.Valid && wornTitleID > 0 {
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE users SET title_id = ?, updated_at = ? WHERE id = ?`, wornTitleID, r.now, uid); err != nil {
			return err
		}
		eu.titleID = sql.NullInt64{Int64: wornTitleID, Valid: true}
	}
	return nil
}

// applyUserBadges inserts granted badges and restores the worn badge. The
// system badge (v0.27.0) may only be held or worn by the local owner; for the
// owner, the default system badge does not block restoring the archive's
// explicit worn badge.
func (r *importRun) applyUserBadges(uid int64, eu *importExistingUser, iu ImportUser) error {
	wornBadgeID := int64(0)
	if name := strings.TrimSpace(iu.WornBadge); name != "" {
		if id, ok := r.badgeIDs[strings.ToLower(name)]; ok {
			wornBadgeID = id
		}
	}
	if uid != r.ownerID {
		if wornBadgeID == r.sysBadgeID && r.sysBadgeID > 0 {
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
		bid, ok := r.badgeIDs[nk]
		if !ok {
			continue
		}
		if bid == r.sysBadgeID && r.sysBadgeID > 0 && uid != r.ownerID {
			continue
		}
		res, err := r.tx.ExecContext(r.ctx, `INSERT OR IGNORE INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
			uid, bid, r.now, r.grantedBy)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			r.res.GrantsAdded++
		}
	}
	restoreWorn := !eu.badgeID.Valid
	if uid == r.ownerID && wornBadgeID > 0 && eu.badgeID.Valid && r.sysBadgeID > 0 && eu.badgeID.Int64 == r.sysBadgeID {
		restoreWorn = true
	}
	if restoreWorn && wornBadgeID > 0 {
		if _, err := r.tx.ExecContext(r.ctx, `UPDATE users SET badge_id = ?, updated_at = ? WHERE id = ?`, wornBadgeID, r.now, uid); err != nil {
			return err
		}
		eu.badgeID = sql.NullInt64{Int64: wornBadgeID, Valid: true}
	}
	return nil
}

// applyNotes imports notes idempotently (existing author + createdAt + content
// fingerprints are skipped), with their synthetic reactions and images.
func (r *importRun) applyNotes() error {
	noteCounts := map[string]int{}
	if err := func() error {
		rows, err := r.tx.QueryContext(r.ctx, `SELECT user_id, created_at, content FROM memos`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var userID int64
			var createdAt, content string
			if err := rows.Scan(&userID, &createdAt, &content); err != nil {
				return err
			}
			noteCounts[importNoteKey(userID, createdAt, content)]++
		}
		return rows.Err()
	}(); err != nil {
		return err
	}
	imageKeys := map[string]bool{}
	if err := func() error {
		rows, err := r.tx.QueryContext(r.ctx, `SELECT base_key FROM memo_images`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				return err
			}
			imageKeys[key] = true
		}
		return rows.Err()
	}(); err != nil {
		return err
	}

	for idx, in := range r.plan.Notes {
		authorKey := strings.ToLower(strings.TrimSpace(in.Author))
		uid, ok := r.userIDs[authorKey]
		if !ok {
			r.res.NotesSkipped++
			r.res.Warnings = append(r.res.Warnings, fmt.Sprintf("第 %d 条笔记的作者 @%s 不在导出包成员中，已跳过", idx+1, in.Author))
			continue
		}
		visibility := in.Visibility
		if visibility == "" {
			visibility = "public"
		}
		if visibility != "public" && visibility != "login" && visibility != "private" {
			r.res.NotesSkipped++
			r.res.Warnings = append(r.res.Warnings, fmt.Sprintf("第 %d 条笔记的可见范围无效，已跳过", idx+1))
			continue
		}
		createdAt := in.CreatedAt
		if createdAt == "" {
			createdAt = r.now
		}
		updatedAt := in.UpdatedAt
		if updatedAt == "" {
			updatedAt = createdAt
		}
		fp := importNoteKey(uid, createdAt, in.Content)
		if noteCounts[fp] > 0 {
			noteCounts[fp]--
			r.res.NotesSkipped++
			continue
		}
		pinned := 0
		if in.Pinned {
			pinned = 1
		}
		memoID, err := execInsertID(r.ctx, r.tx, `INSERT INTO memos (user_id, content, tags, visibility, pinned, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			uid, in.Content, encodeTags(in.Tags), visibility, pinned, createdAt, updatedAt)
		if err != nil {
			return err
		}
		r.res.NotesImported++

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
				if _, err := r.tx.ExecContext(r.ctx, `INSERT OR IGNORE INTO reactions (memo_id, emoji, actor_key, created_at)
					VALUES (?, ?, ?, ?)`, memoID, emoji, actor, createdAt); err != nil {
					return err
				}
				reactionRows++
				r.res.ReactionsImported++
			}
		}

		scope := "public"
		if visibility != "public" {
			scope = "private"
		}
		for _, img := range in.Images {
			if img.BaseKey == "" || imageKeys[img.BaseKey] {
				r.res.ImagesSkipped++
				continue
			}
			if r.hooks.CopyImage == nil {
				r.res.ImagesSkipped++
				continue
			}
			full, medium, thumb, err := r.hooks.CopyImage(scope, img.BaseKey, img.Mime)
			if err != nil {
				return err
			}
			if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO memo_images
				(user_id, memo_id, storage_scope, base_key, mime, width, height, dominant_color,
				 size_bytes, medium_size_bytes, thumb_size_bytes, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?)`,
				uid, memoID, scope, img.BaseKey, img.Mime, img.Width, img.Height, full, medium, thumb, createdAt); err != nil {
				return err
			}
			imageKeys[img.BaseKey] = true
			r.res.ImagesImported++
		}
	}
	return nil
}
