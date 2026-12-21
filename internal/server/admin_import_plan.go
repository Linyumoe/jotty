package server

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

func validateZipEntryName(name string) error {
	if name == "" || len(name) > 512 {
		return errors.New("empty or overlong entry name")
	}
	if strings.ContainsAny(name, "\\\x00:") {
		return errors.New("unsafe entry name")
	}
	if strings.HasPrefix(name, "/") {
		return errors.New("absolute entry name")
	}
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" {
		return errors.New("invalid entry name")
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errors.New("path traversal entry")
		}
	}
	return nil
}

func readZipEntry(zf *zip.File, limit int64) ([]byte, error) {
	if zf.UncompressedSize64 > uint64(limit) {
		return nil, errImportTooLarge
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: corrupt entry", errImportInvalid)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: corrupt entry", errImportInvalid)
	}
	if int64(len(data)) > limit {
		return nil, errImportTooLarge
	}
	return data, nil
}

func decodeZipJSON(zf *zip.File, dst any) error {
	data, err := readZipEntry(zf, maxImportJSONBytes)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func isImportImageVariant(name string) bool {
	switch name {
	case "thumb.webp", "medium.webp", "full.webp", "full.gif":
		return true
	}
	return false
}

// importImageVariants mirrors imageVariantNames for untrusted input: only the
// four known image MIME types are accepted.
func importImageVariants(mime string) ([]string, bool) {
	switch mime {
	case "image/gif":
		return []string{"thumb.webp", "full.gif"}, true
	case "image/webp", "image/png", "image/jpeg":
		return []string{"thumb.webp", "medium.webp", "full.webp"}, true
	}
	return nil, false
}

func validImportAvatarKey(key string, files map[string]*zip.File) bool {
	if !media.ValidateKey(key) || files == nil {
		return false
	}
	return files["thumb.webp"] != nil && files["medium.webp"] != nil
}

// buildImportPlan converts parsed archive JSON into a validated store plan,
// applying the same input rules as the interactive write paths (username,
// display name, title names, colors, icons, tags, visibility, content length,
// timestamps, reaction whitelist, image variants).
func (a *App) buildImportPlan(ar *importArchive, now time.Time) (*store.ImportPlan, importParseStats, error) {
	ps := importParseStats{}
	plan := &store.ImportPlan{}

	// Random one-way hash for newly created members; the plaintext is discarded
	// and must_change_password=1 forces a reset before they can log in.
	tmpPw, err := auth.GeneratePassword(32)
	if err != nil {
		return nil, ps, err
	}
	hash, err := auth.HashPassword(tmpPw)
	if err != nil {
		return nil, ps, err
	}
	plan.PasswordHash = hash

	// --- title / badge catalogs (explicit titles.json / badges.json) ---
	titleSeen := map[string]string{} // lower key -> canonical name
	badgeSeen := map[string]string{}
	addTitle := func(name, color, icon string) string {
		clean, verr := auth.ValidateTitleName(name)
		if verr != nil {
			ps.warn("忽略无效头衔名称「%s」", strings.TrimSpace(name))
			return ""
		}
		key := strings.ToLower(clean)
		if existing, ok := titleSeen[key]; ok {
			return existing
		}
		titleSeen[key] = clean
		c := strings.TrimSpace(color)
		if !ValidTitleColor(c) {
			c = "auto"
		}
		ic := strings.TrimSpace(icon)
		if !ValidBadgeIcon(ic) {
			ic = ""
		}
		plan.Titles = append(plan.Titles, store.ImportCatalog{Name: clean, Color: c, Icon: ic})
		return clean
	}
	addBadge := func(name, color, icon string, system bool) string {
		clean, verr := auth.ValidateTitleName(name)
		if verr != nil {
			ps.warn("忽略无效徽标名称「%s」", strings.TrimSpace(name))
			return ""
		}
		// v0.27.0: the built-in「站长」badge is a system badge. The target site
		// already owns it (imports map the archive name to the local row), so
		// it is flagged as System and never created as a regular library row.
		if system || strings.EqualFold(clean, store.SystemBadgeName) {
			clean = store.SystemBadgeName
			key := strings.ToLower(clean)
			if existing, ok := badgeSeen[key]; ok {
				return existing
			}
			badgeSeen[key] = clean
			plan.Badges = append(plan.Badges, store.ImportCatalog{Name: clean, Color: store.SystemBadgeColor, Icon: store.SystemBadgeIcon, System: true})
			return clean
		}
		key := strings.ToLower(clean)
		if existing, ok := badgeSeen[key]; ok {
			return existing
		}
		badgeSeen[key] = clean
		c := strings.TrimSpace(color)
		if !ValidTitleColor(c) {
			c = "auto"
		}
		ic := strings.TrimSpace(icon)
		if !ValidBadgeIcon(ic) {
			ic = ""
		}
		plan.Badges = append(plan.Badges, store.ImportCatalog{Name: clean, Color: c, Icon: ic})
		return clean
	}
	for _, t := range ar.titles {
		addTitle(t.Name, t.Color, t.Icon)
	}
	for _, b := range ar.badges {
		addBadge(b.Name, b.Color, b.Icon, b.System)
	}

	// --- users ---
	userNames := map[string]string{} // lower key -> canonical username
	for _, eu := range ar.users {
		username, uerr := auth.ValidateUsername(eu.Username)
		if uerr != nil {
			ps.warn("忽略无效用户名「%s」", strings.TrimSpace(eu.Username))
			continue
		}
		key := strings.ToLower(username)
		if _, dup := userNames[key]; dup {
			ps.warn("导出包中用户名 @%s 重复，已忽略后一条", username)
			continue
		}
		userNames[key] = username
		display := username
		if dn, derr := auth.ValidateDisplayName(auth.NormalizeDisplayName(eu.DisplayName)); derr == nil {
			display = dn
		}
		avatarKey := ""
		if eu.AvatarKey != "" {
			if validImportAvatarKey(eu.AvatarKey, ar.avatarFiles[eu.AvatarKey]) {
				avatarKey = eu.AvatarKey
			} else {
				ps.warn("成员 @%s 的头像文件缺失或不完整，已跳过头像恢复", username)
			}
		}
		iu := store.ImportUser{
			Username:    username,
			DisplayName: display,
			Status:      "active",
			CreatedAt:   normalizeImportTime(eu.CreatedAt),
			AvatarKey:   avatarKey,
		}
		if eu.Status == "disabled" {
			iu.Status = "disabled"
		}
		seenT := map[string]bool{}
		addGrantedTitle := func(t *exportTitle) {
			if t == nil {
				return
			}
			name := addTitle(t.Name, t.Color, t.Icon)
			if name == "" {
				return
			}
			k := strings.ToLower(name)
			if !seenT[k] {
				seenT[k] = true
				iu.GrantedTitles = append(iu.GrantedTitles, name)
			}
		}
		for i := range eu.GrantedTitles {
			addGrantedTitle(&eu.GrantedTitles[i])
		}
		addGrantedTitle(eu.CurrentTitle)
		if eu.CurrentTitle != nil {
			if n, verr := auth.ValidateTitleName(eu.CurrentTitle.Name); verr == nil {
				iu.WornTitle = titleSeen[strings.ToLower(n)]
			}
		}
		seenB := map[string]bool{}
		addGrantedBadge := func(b *exportBadge) {
			if b == nil {
				return
			}
			name := addBadge(b.Name, b.Color, b.Icon, b.System)
			if name == "" {
				return
			}
			k := strings.ToLower(name)
			if !seenB[k] {
				seenB[k] = true
				iu.GrantedBadges = append(iu.GrantedBadges, name)
			}
		}
		for i := range eu.GrantedBadges {
			addGrantedBadge(&eu.GrantedBadges[i])
		}
		addGrantedBadge(eu.CurrentBadge)
		if eu.CurrentBadge != nil {
			if n, verr := auth.ValidateTitleName(eu.CurrentBadge.Name); verr == nil {
				iu.WornBadge = badgeSeen[strings.ToLower(n)]
			}
		}
		plan.Users = append(plan.Users, iu)
	}

	// --- notes ---
	nowStr := db.FormatTime(now)
	for idx, en := range ar.notes {
		authorKey := strings.ToLower(strings.TrimSpace(en.Author.Username))
		author, ok := userNames[authorKey]
		if !ok {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记的作者 @%s 不在导出包成员中，已跳过", idx+1, strings.TrimSpace(en.Author.Username))
			continue
		}
		content := strings.TrimSpace(en.Content)
		if content == "" {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记内容为空，已跳过", idx+1)
			continue
		}
		if len([]rune(content)) > 10000 {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记超过 10000 个字符，已跳过", idx+1)
			continue
		}
		visibility := strings.TrimSpace(en.Visibility)
		if visibility == "" {
			visibility = "public"
		}
		if visibility != "public" && visibility != "login" && visibility != "private" {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记的可见范围无效，已跳过", idx+1)
			continue
		}
		created := normalizeImportTime(en.CreatedAt)
		if created == "" {
			created = nowStr
		}
		updated := normalizeImportTime(en.UpdatedAt)
		if updated == "" || updated < created {
			updated = created
		}
		normTags, _ := markdown.NormalizeTags(en.Tags)
		in := store.ImportNote{
			Author:     author,
			Content:    content,
			Visibility: visibility,
			Tags:       normTags,
			Pinned:     en.Pinned,
			CreatedAt:  created,
			UpdatedAt:  updated,
		}
		for _, rx := range en.Reactions {
			emoji := strings.TrimSpace(rx.Emoji)
			if emoji == "" || !allowedEmoji(emoji) || rx.Count <= 0 {
				continue
			}
			count := rx.Count
			if count > maxImportReactionPerEmoji {
				count = maxImportReactionPerEmoji
			}
			in.Reactions = append(in.Reactions, store.ImportReaction{Emoji: emoji, Count: count})
		}
		for _, im := range en.Images {
			key := strings.TrimSpace(im.BaseKey)
			mime := strings.TrimSpace(im.Mime)
			variants, ok := importImageVariants(mime)
			if !ok || !media.ValidateKey(key) {
				ps.imagesSkipped++
				ps.warn("第 %d 条笔记包含无效图片记录，已跳过该图片", idx+1)
				continue
			}
			files := ar.imageFiles[key]
			complete := files != nil
			if complete {
				for _, v := range variants {
					if files[v] == nil {
						complete = false
						break
					}
				}
			}
			if !complete {
				ps.imagesSkipped++
				ps.warn("第 %d 条笔记的图片文件不完整，已跳过该图片", idx+1)
				continue
			}
			if len(in.Images) >= 4 {
				ps.imagesSkipped++
				ps.warn("第 %d 条笔记的图片超过 4 张上限，已跳过多余图片", idx+1)
				continue
			}
			w, h := im.Width, im.Height
			if w < 0 {
				w = 0
			}
			if h < 0 {
				h = 0
			}
			if w > 100000 {
				w = 100000
			}
			if h > 100000 {
				h = 100000
			}
			in.Images = append(in.Images, store.ImportImage{BaseKey: key, Mime: mime, Width: w, Height: h})
		}
		plan.Notes = append(plan.Notes, in)
	}
	return plan, ps, nil
}

// normalizeImportTime accepts RFC3339 timestamps (the export writes UTC with
// second precision) and returns the canonical DB format, or "" when invalid.
func normalizeImportTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return db.FormatTime(t)
}
