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

// importPlanBuilder accumulates one validated store.ImportPlan from parsed
// archive JSON, deduplicating catalogs and usernames as it goes.
type importPlanBuilder struct {
	plan      *store.ImportPlan
	ps        importParseStats
	ar        *importArchive
	titleSeen map[string]string // lower key -> canonical name
	badgeSeen map[string]string // lower key -> canonical name
	userNames map[string]string // lower key -> canonical username
}

// buildImportPlan converts parsed archive JSON into a validated store plan,
// applying the same input rules as the interactive write paths (username,
// display name, title names, colors, icons, tags, visibility, content length,
// timestamps, reaction whitelist, image variants).
func (a *App) buildImportPlan(ar *importArchive, now time.Time) (*store.ImportPlan, importParseStats, error) {
	b := &importPlanBuilder{
		plan:      &store.ImportPlan{},
		ar:        ar,
		titleSeen: map[string]string{},
		badgeSeen: map[string]string{},
		userNames: map[string]string{},
	}
	// Random one-way hash for newly created members; the plaintext is discarded
	// and must_change_password=1 forces a reset before they can log in.
	tmpPw, err := auth.GeneratePassword(32)
	if err != nil {
		return nil, b.ps, err
	}
	hash, err := auth.HashPassword(tmpPw)
	if err != nil {
		return nil, b.ps, err
	}
	b.plan.PasswordHash = hash

	b.buildCatalogs()
	b.buildUsers()
	b.buildNotes(now)
	return b.plan, b.ps, nil
}

// buildCatalogs adds the explicit titles.json / badges.json libraries.
func (b *importPlanBuilder) buildCatalogs() {
	for _, t := range b.ar.titles {
		b.addTitle(t.Name, t.Color, t.Icon)
	}
	for _, badge := range b.ar.badges {
		b.addBadge(badge.Name, badge.Color, badge.Icon, badge.System)
	}
}

// addTitle validates and deduplicates a title, returning its canonical name or
// "" when the input is invalid.
func (b *importPlanBuilder) addTitle(name, color, icon string) string {
	clean, verr := auth.ValidateTitleName(name)
	if verr != nil {
		b.ps.warn("忽略无效头衔名称「%s」", strings.TrimSpace(name))
		return ""
	}
	key := strings.ToLower(clean)
	if existing, ok := b.titleSeen[key]; ok {
		return existing
	}
	b.titleSeen[key] = clean
	c := strings.TrimSpace(color)
	if !ValidTitleColor(c) {
		c = "auto"
	}
	ic := strings.TrimSpace(icon)
	if !ValidBadgeIcon(ic) {
		ic = ""
	}
	b.plan.Titles = append(b.plan.Titles, store.ImportCatalog{Name: clean, Color: c, Icon: ic})
	return clean
}

// addBadge validates and deduplicates a badge. The built-in「站长」badge is a
// system badge: the target site already owns it (imports map the archive name
// to the local row), so it is flagged as System and never created as a regular
// library row.
func (b *importPlanBuilder) addBadge(name, color, icon string, system bool) string {
	clean, verr := auth.ValidateTitleName(name)
	if verr != nil {
		b.ps.warn("忽略无效徽标名称「%s」", strings.TrimSpace(name))
		return ""
	}
	if system || strings.EqualFold(clean, store.SystemBadgeName) {
		clean = store.SystemBadgeName
		key := strings.ToLower(clean)
		if existing, ok := b.badgeSeen[key]; ok {
			return existing
		}
		b.badgeSeen[key] = clean
		b.plan.Badges = append(b.plan.Badges, store.ImportCatalog{Name: clean, Color: store.SystemBadgeColor, Icon: store.SystemBadgeIcon, System: true})
		return clean
	}
	key := strings.ToLower(clean)
	if existing, ok := b.badgeSeen[key]; ok {
		return existing
	}
	b.badgeSeen[key] = clean
	c := strings.TrimSpace(color)
	if !ValidTitleColor(c) {
		c = "auto"
	}
	ic := strings.TrimSpace(icon)
	if !ValidBadgeIcon(ic) {
		ic = ""
	}
	b.plan.Badges = append(b.plan.Badges, store.ImportCatalog{Name: clean, Color: c, Icon: ic})
	return clean
}

func (b *importPlanBuilder) buildUsers() {
	for _, eu := range b.ar.users {
		username, uerr := auth.ValidateUsername(eu.Username)
		if uerr != nil {
			b.ps.warn("忽略无效用户名「%s」", strings.TrimSpace(eu.Username))
			continue
		}
		key := strings.ToLower(username)
		if _, dup := b.userNames[key]; dup {
			b.ps.warn("导出包中用户名 @%s 重复，已忽略后一条", username)
			continue
		}
		b.userNames[key] = username
		display := username
		if dn, derr := auth.ValidateDisplayName(auth.NormalizeDisplayName(eu.DisplayName)); derr == nil {
			display = dn
		}
		avatarKey := ""
		if eu.AvatarKey != "" {
			if validImportAvatarKey(eu.AvatarKey, b.ar.avatarFiles[eu.AvatarKey]) {
				avatarKey = eu.AvatarKey
			} else {
				b.ps.warn("成员 @%s 的头像文件缺失或不完整，已跳过头像恢复", username)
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
		b.addUserTitles(&iu, eu)
		b.addUserBadges(&iu, eu)
		b.plan.Users = append(b.plan.Users, iu)
	}
}

// addUserTitles registers granted titles and the worn title for one member.
func (b *importPlanBuilder) addUserTitles(iu *store.ImportUser, eu exportUser) {
	seen := map[string]bool{}
	add := func(t *exportTitle) {
		if t == nil {
			return
		}
		name := b.addTitle(t.Name, t.Color, t.Icon)
		if name == "" {
			return
		}
		k := strings.ToLower(name)
		if !seen[k] {
			seen[k] = true
			iu.GrantedTitles = append(iu.GrantedTitles, name)
		}
	}
	for i := range eu.GrantedTitles {
		add(&eu.GrantedTitles[i])
	}
	add(eu.CurrentTitle)
	if eu.CurrentTitle != nil {
		if n, verr := auth.ValidateTitleName(eu.CurrentTitle.Name); verr == nil {
			iu.WornTitle = b.titleSeen[strings.ToLower(n)]
		}
	}
}

// addUserBadges registers granted badges and the worn badge for one member.
func (b *importPlanBuilder) addUserBadges(iu *store.ImportUser, eu exportUser) {
	seen := map[string]bool{}
	add := func(badge *exportBadge) {
		if badge == nil {
			return
		}
		name := b.addBadge(badge.Name, badge.Color, badge.Icon, badge.System)
		if name == "" {
			return
		}
		k := strings.ToLower(name)
		if !seen[k] {
			seen[k] = true
			iu.GrantedBadges = append(iu.GrantedBadges, name)
		}
	}
	for i := range eu.GrantedBadges {
		add(&eu.GrantedBadges[i])
	}
	add(eu.CurrentBadge)
	if eu.CurrentBadge != nil {
		if n, verr := auth.ValidateTitleName(eu.CurrentBadge.Name); verr == nil {
			iu.WornBadge = b.badgeSeen[strings.ToLower(n)]
		}
	}
}

func (b *importPlanBuilder) buildNotes(now time.Time) {
	nowStr := db.FormatTime(now)
	for idx, en := range b.ar.notes {
		authorKey := strings.ToLower(strings.TrimSpace(en.Author.Username))
		author, ok := b.userNames[authorKey]
		if !ok {
			b.ps.notesSkipped++
			b.ps.warn("第 %d 条笔记的作者 @%s 不在导出包成员中，已跳过", idx+1, strings.TrimSpace(en.Author.Username))
			continue
		}
		content := strings.TrimSpace(en.Content)
		if content == "" {
			b.ps.notesSkipped++
			b.ps.warn("第 %d 条笔记内容为空，已跳过", idx+1)
			continue
		}
		if len([]rune(content)) > 10000 {
			b.ps.notesSkipped++
			b.ps.warn("第 %d 条笔记超过 10000 个字符，已跳过", idx+1)
			continue
		}
		visibility := strings.TrimSpace(en.Visibility)
		if visibility == "" {
			visibility = "public"
		}
		if visibility != "public" && visibility != "login" && visibility != "private" {
			b.ps.notesSkipped++
			b.ps.warn("第 %d 条笔记的可见范围无效，已跳过", idx+1)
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
			b.addNoteReaction(&in, rx)
		}
		for _, im := range en.Images {
			b.addNoteImage(&in, im, idx)
		}
		b.plan.Notes = append(b.plan.Notes, in)
	}
}

// addNoteReaction keeps only whitelisted emoji with positive counts, capping
// synthetic rows per emoji.
func (b *importPlanBuilder) addNoteReaction(in *store.ImportNote, rx exportReaction) {
	emoji := strings.TrimSpace(rx.Emoji)
	if emoji == "" || !allowedEmoji(emoji) || rx.Count <= 0 {
		return
	}
	count := rx.Count
	if count > maxImportReactionPerEmoji {
		count = maxImportReactionPerEmoji
	}
	in.Reactions = append(in.Reactions, store.ImportReaction{Emoji: emoji, Count: count})
}

// addNoteImage validates one image reference and its archive variants, clamps
// dimensions and enforces the 4-images-per-note limit.
func (b *importPlanBuilder) addNoteImage(in *store.ImportNote, im exportNoteImage, idx int) {
	key := strings.TrimSpace(im.BaseKey)
	mime := strings.TrimSpace(im.Mime)
	variants, ok := importImageVariants(mime)
	if !ok || !media.ValidateKey(key) {
		b.ps.imagesSkipped++
		b.ps.warn("第 %d 条笔记包含无效图片记录，已跳过该图片", idx+1)
		return
	}
	files := b.ar.imageFiles[key]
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
		b.ps.imagesSkipped++
		b.ps.warn("第 %d 条笔记的图片文件不完整，已跳过该图片", idx+1)
		return
	}
	if len(in.Images) >= 4 {
		b.ps.imagesSkipped++
		b.ps.warn("第 %d 条笔记的图片超过 4 张上限，已跳过多余图片", idx+1)
		return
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
