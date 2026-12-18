package server

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// M5 recycle bin (SPEC §3.16 / §4.1 / §9 #26): soft-deleted notes stay 7 days.
// Authors can restore/purge their own notes from /recycle and via /recycle/action;
// the owner sees every non-private note in /admin/recycle and uses the same
// action endpoint with the admin scope. Another user's private note is never
// listed, restored or purged — even by the owner.

// RecycleItemView is one card row on the recycle pages.
type RecycleItemView struct {
	ID              int64
	Excerpt         string
	Author          string
	AuthorHandle    string
	Visibility      string
	VisibilityLabel string
	VisibilityIcon  string
	DeletedText     string
	DeletedAbs      string
	DaysLeft        int
	Expiring        bool
	ImageCount      int
	IsOwn           bool
}

// recycleItems converts trashed memos into view rows.
func (a *App) recycleItems(ctx context.Context, items []store.TrashItem, viewer *ViewerView, now time.Time) []RecycleItemView {
	loc := a.loc
	sqlDB := a.DB()
	out := make([]RecycleItemView, 0, len(items))
	for i := range items {
		it := &items[i]
		plain := markdown.PlainText(a.md.Render(it.Content))
		plain = strings.Join(strings.Fields(plain), " ")
		excerpt := truncateRunes(plain, 140)
		if excerpt == "" {
			excerpt = truncateRunes(strings.TrimSpace(it.Content), 140)
		}
		label, icon := visibilityMeta(it.Visibility)
		display := it.DisplayName
		if display == "" {
			display = it.Username
		}
		deleted := parseStoredTime(it.DeletedAt)
		expires := deleted.Add(time.Duration(store.TrashRetentionDays) * 24 * time.Hour)
		daysLeft := int(math.Ceil(expires.Sub(now).Hours() / 24))
		if daysLeft < 0 {
			daysLeft = 0
		}
		if daysLeft > store.TrashRetentionDays {
			daysLeft = store.TrashRetentionDays
		}
		imgCount := 0
		if sqlDB != nil {
			if rows, err := store.ListImagesByMemo(ctx, sqlDB, it.ID); err == nil {
				imgCount = len(rows)
			}
		}
		out = append(out, RecycleItemView{
			ID:              it.ID,
			Excerpt:         excerpt,
			Author:          display,
			AuthorHandle:    it.Username,
			Visibility:      it.Visibility,
			VisibilityLabel: label,
			VisibilityIcon:  icon,
			DeletedText:     relTime(deleted, now, loc),
			DeletedAbs:      formatAbs(deleted, loc),
			DaysLeft:        daysLeft,
			Expiring:        daysLeft <= 1,
			ImageCount:      imgCount,
			IsOwn:           viewer != nil && viewer.ID == it.UserID,
		})
	}
	return out
}

// RecyclePage is the signed-in user's own recycle bin (/recycle, front shell).
type RecyclePage struct {
	PageBase
	Items []RecycleItemView
	Total int
}

// AdminRecyclePage is the owner-only recycle bin of all visible deleted notes.
type AdminRecyclePage struct {
	PageBase
	Items []RecycleItemView
	Total int
}

func (a *App) handleRecycle(w http.ResponseWriter, r *http.Request) {
	viewer := viewerFromCtx(r)
	if viewer == nil {
		http.Redirect(w, r, "/login?next=/recycle", http.StatusFound)
		return
	}
	now := time.Now()
	sqlDB := a.DB()
	var rows []store.TrashItem
	if sqlDB != nil {
		rows, _ = store.ListTrash(r.Context(), sqlDB, viewer.ID, false, 200)
	}
	b := a.newBase(r, "recycle", "回收站", "")
	b.Flash = flashFor(r.URL.Query().Get("ok"))
	page := &RecyclePage{PageBase: b, Items: a.recycleItems(r.Context(), rows, viewer, now), Total: len(rows)}
	a.render(w, r, "recycle", http.StatusOK, page)
}

func (a *App) handleAdminRecycle(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	sqlDB := a.DB()
	var rows []store.TrashItem
	if sqlDB != nil && viewer != nil {
		rows, _ = store.ListTrash(r.Context(), sqlDB, viewer.ID, true, 200)
	}
	b := a.newBase(r, "admin_recycle", "回收站", "admin")
	b.Flash = flashFor(r.URL.Query().Get("ok"))
	b.AdminTab = "recycle"
	page := &AdminRecyclePage{PageBase: b, Items: a.recycleItems(r.Context(), rows, viewer, now), Total: len(rows)}
	a.render(w, r, "admin_recycle", http.StatusOK, page)
}

// handleRecycleAction handles POST /recycle/action (own notes) and
// POST /admin/recycle/action (owner scope: any non-private deleted note).
func (a *App) handleRecycleAction(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	adminScope := strings.HasPrefix(r.URL.Path, "/admin/")
	back := "/recycle"
	if adminScope {
		back = "/admin/recycle"
	}
	redirect := func(code string) {
		http.Redirect(w, r, back+"?ok="+code, http.StatusSeeOther)
	}
	viewer := viewerFromCtx(r)
	sqlDB := a.DB()
	if viewer == nil || sqlDB == nil {
		http.Redirect(w, r, "/login?next="+back, http.StatusFound)
		return
	}
	if adminScope && !viewer.IsOwner {
		a.renderError(w, r, http.StatusForbidden)
		return
	}
	action := strings.TrimSpace(r.PostFormValue("action"))
	id, _ := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("note_id")), 10, 64)
	if id <= 0 {
		redirect("note_trash_missing")
		return
	}
	// Author name for the audit detail; MemoAuthorByID includes trashed rows
	// (the store mutation re-checks deletion state and permissions).
	author, _ := store.MemoAuthorByID(r.Context(), sqlDB, id)
	switch action {
	case "restore":
		if err := store.RestoreTrashedMemo(r.Context(), sqlDB, id, viewer.ID, adminScope); err != nil {
			redirect("note_trash_missing")
			return
		}
		detail := fmt.Sprintf("从回收站恢复笔记 #%d", id)
		if author != "" {
			detail += "（作者 @" + author + "）"
		}
		a.adminLog(r, "note.restore", detail)
		redirect("note_restored")

	case "purge":
		refs, err := store.PurgeTrashedMemo(r.Context(), sqlDB, id, viewer.ID, adminScope)
		if err != nil {
			redirect("note_trash_missing")
			return
		}
		for _, ref := range refs {
			_ = media.RemoveDir(a.DataDir(), ref.Scope, ref.Key)
		}
		detail := fmt.Sprintf("彻底删除回收站笔记 #%d", id)
		if author != "" {
			detail += "（作者 @" + author + "）"
		}
		detail += fmt.Sprintf("，清理 %d 张图片文件", len(refs))
		a.adminLog(r, "note.purge", detail)
		redirect("note_purged")

	default:
		redirect("note_trash_missing")
	}
}
