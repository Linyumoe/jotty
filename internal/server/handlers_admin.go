package server

import (
	"fmt"
	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/store"
	"net"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

func (a *App) adminLog(r *http.Request, action, detail string) {
	if u := userFromCtx(r); u != nil {
		if sqlDB := a.DB(); sqlDB != nil {
			_ = store.InsertAdminLog(r.Context(), sqlDB, u.ID, action, detail, a.clientIP(r))
		}
	}
}

// LogRowView is one row on the logs page.
type LogRowView struct {
	TimeText string
	TimeAbs  string
	Username string
	Action   string
	Detail   string
	IP       string
	IsDemo   bool
}

func (a *App) logRows(r *http.Request, now time.Time, limit int) []LogRowView {
	loc := a.loc
	var rows []LogRowView
	seenSignatures := map[string]bool{}
	if sqlDB := a.DB(); sqlDB != nil {
		realLogs, err := store.ListAdminLogs(r.Context(), sqlDB, limit)
		if err == nil {
			for _, l := range realLogs {
				t := parseStoredTime(l.CreatedAt)
				rows = append(rows, LogRowView{
					TimeText: relTime(t, now, loc),
					TimeAbs:  formatAbs(t, loc),
					Username: l.Username,
					Action:   l.Action,
					Detail:   l.Detail,
					IP:       l.IP,
				})
				seenSignatures[l.Action+"|"+l.Detail] = true
			}
		}
	}
	if !a.Installed() {
		for _, d := range a.demo.Logs(now) {
			if seenSignatures[d.Action+"|"+d.Detail] {
				continue
			}
			rows = append(rows, LogRowView{
				TimeText: relTime(d.CreatedAt, now, loc),
				TimeAbs:  formatAbs(d.CreatedAt, loc),
				Username: d.Username,
				Action:   d.Action,
				Detail:   d.Detail,
				IP:       d.IP,
				IsDemo:   true,
			})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		// Rows are already formatted; sort by absolute timestamp descending as a good approximation.
		return rows[i].TimeAbs > rows[j].TimeAbs
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

// --- Dashboard ---

// AdminStat is a metric card.
type AdminStat struct {
	Label string
	Value string
	Hint  string
	Icon  string
}

// AdminBar is one bar in the 7-day activity chart.
type AdminBar struct {
	Label string
	Count int
	Pct   int
	Today bool
}

// VisitRow is one day of the cookie-less PV/UV visit statistics (M5).
type VisitRow struct {
	Label string
	PV    int
	UV    int
	PctPV int
	PctUV int
	Today bool
}

// AdminDashboardPage is the overview page model.
type AdminDashboardPage struct {
	PageBase
	Stats     []AdminStat
	Bars      []AdminBar
	MaxBar    int
	Recent    []NoteView
	Logs      []LogRowView
	SiteTitle string
	UserCount int
	NoteCount int
	// M5: recycle bin + cookie-less visit statistics + login overview.
	TrashCount   int
	VisitRows    []VisitRow
	TodayPV      int
	TodayUV      int
	TotalPV      int
	TotalUV      int
	TotalDays    int
	LoginCount   int
	SessionCount int
}

func (a *App) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	loc := a.loc
	viewer := viewerFromCtx(r)
	notes := a.visibleRealNotes(r.Context(), viewer, now)

	realUsers, _ := store.ListUsers(r.Context(), a.DB())
	userCount := len(realUsers)
	imageCount := 0
	if images, err := store.ListAllImages(r.Context(), a.DB()); err == nil {
		imageCount = len(images)
	}

	// 7-day activity (visible notes per day in site tz).
	today := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)
	todayKey := today.Format("2006-01-02")
	dayCounts := map[string]int{}
	for _, n := range notes {
		dayCounts[n.CreatedAt.In(loc).Format("2006-01-02")]++
	}
	var bars []AdminBar
	maxCount := 1
	for i := 6; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		key := d.Format("2006-01-02")
		c := dayCounts[key]
		if c > maxCount {
			maxCount = c
		}
		bars = append(bars, AdminBar{Label: d.Format("1/2"), Count: c, Today: i == 0})
	}
	for i := range bars {
		bars[i].Pct = bars[i].Count * 100 / maxCount
		if bars[i].Count > 0 && bars[i].Pct < 8 {
			bars[i].Pct = 8
		}
	}

	// M5: recycle bin count (owner scope: own + non-private others).
	trashCount := 0
	if viewer != nil && a.DB() != nil {
		if n, err := store.CountTrash(r.Context(), a.DB(), viewer.ID, true); err == nil {
			trashCount = n
		}
	}

	// M5: cookie-less PV/UV statistics (last 90 days retained; 7 days shown).
	statsByDay := map[string]store.DailyStats{}
	totalPV, totalUV := 0, 0
	since90 := today.AddDate(0, 0, -89).Format("2006-01-02")
	if a.DB() != nil {
		if rows, err := store.ListDailyStats(r.Context(), a.DB(), since90, todayKey); err == nil {
			for _, row := range rows {
				statsByDay[row.Date] = row
				totalPV += row.PV
				totalUV += row.UV
			}
		}
	}
	var visits []VisitRow
	maxPV, maxUV := 1, 1
	for i := 6; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		key := d.Format("2006-01-02")
		s := statsByDay[key]
		if s.PV > maxPV {
			maxPV = s.PV
		}
		if s.UV > maxUV {
			maxUV = s.UV
		}
		visits = append(visits, VisitRow{Label: d.Format("1/2"), PV: s.PV, UV: s.UV, Today: i == 0})
	}
	for i := range visits {
		visits[i].PctPV = visits[i].PV * 100 / maxPV
		visits[i].PctUV = visits[i].UV * 100 / maxUV
	}
	todayStats := statsByDay[todayKey]
	loginCount, sessionCount := 0, 0
	if a.DB() != nil {
		loginCount, _ = store.CountSuccessfulLogins(r.Context(), a.DB())
		sessionCount, _ = store.CountActiveSessions(r.Context(), a.DB(), now)
	}

	recent := notes
	if len(recent) > 5 {
		recent = recent[:5]
	}
	page := &AdminDashboardPage{
		PageBase:  a.newBase(r, "admin_dashboard", "后台概览", "admin"),
		SiteTitle: a.Settings()["site_title"],
		UserCount: userCount,
		NoteCount: len(notes),
		Stats: []AdminStat{
			{Label: "成员", Value: itoa(userCount), Hint: "含站长与全部注册成员", Icon: "group"},
			{Label: "笔记", Value: itoa(len(notes)), Hint: "当前可见范围（不含他人仅自己可见）", Icon: "article"},
			{Label: "图片", Value: itoa(imageCount), Hint: "全部图片（含待发布与回收站内）", Icon: "image"},
			{Label: "回收站", Value: itoa(trashCount), Hint: "7 天内可恢复 / 彻底删除", Icon: "delete"},
			{Label: "今日 PV", Value: itoa(todayStats.PV), Hint: "无 Cookie 页面访问量", Icon: "reaction"},
			{Label: "今日 UV", Value: itoa(todayStats.UV), Hint: "每日盐哈希 IP+UA 去重", Icon: "shield"},
		},
		Bars:         bars,
		MaxBar:       maxCount,
		Recent:       recent,
		Logs:         a.logRows(r, now, 6),
		TrashCount:   trashCount,
		VisitRows:    visits,
		TodayPV:      todayStats.PV,
		TodayUV:      todayStats.UV,
		TotalPV:      totalPV,
		TotalUV:      totalUV,
		TotalDays:    len(statsByDay),
		LoginCount:   loginCount,
		SessionCount: sessionCount,
	}
	page.PageBase.AdminTab = "overview"
	a.render(w, r, "admin_dashboard", http.StatusOK, page)
}

// --- Site settings ---

// AdminLogsPage is the admin log model.
type AdminLogsPage struct {
	PageBase
	Rows []LogRowView
}

func (a *App) handleAdminLogs(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	page := &AdminLogsPage{
		PageBase: a.newBase(r, "admin_logs", "操作日志", "admin"),
		Rows:     a.logRows(r, now, 60),
	}
	page.AdminTab = "logs"
	a.render(w, r, "admin_logs", http.StatusOK, page)
}

// --- System ---

// AdminSystemPage is the system/services model.
type AdminSystemPage struct {
	PageBase
	Version       string
	DataDir       string
	ConfigPath    string
	ListenAddr    string
	ActiveListen  string
	Uptime        string
	StartText     string
	GoVersion     string
	OSArch        string
	DBSize        string
	ListenError   string
	JustChanged   bool
	NewAddr       string
	NewAccessHint string
	AppURL        string
}

func (a *App) uptimeText() string {
	d := time.Since(a.startTime).Truncate(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%d 小时 %d 分 %d 秒", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%d 分 %d 秒", m, s)
	}
	return fmt.Sprintf("%d 秒", s)
}

func (a *App) dbSizeText() string {
	total := int64(0)
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if fi, err := os.Stat(db.FilePath(a.dataDir) + suffix); err == nil {
			total += fi.Size()
		}
	}
	return humanBytes(total)
}

func (a *App) buildAdminSystem(r *http.Request, ok string) *AdminSystemPage {
	cfg := a.Config()
	listen := ""
	if cfg != nil {
		listen = cfg.ListenAddr
	}
	page := &AdminSystemPage{
		PageBase:     a.newBase(r, "admin_system", "系统", "admin"),
		Version:      a.version,
		DataDir:      a.dataDir,
		ConfigPath:   config.Path(a.dataDir),
		ListenAddr:   listen,
		ActiveListen: a.ActiveListen(),
		Uptime:       a.uptimeText(),
		StartText:    formatAbsSec(a.startTime, a.loc),
		GoVersion:    runtime.Version(),
		OSArch:       runtime.GOOS + "/" + runtime.GOARCH,
		DBSize:       a.dbSizeText(),
		AppURL:       a.appURL(),
	}
	page.AdminTab = "system"
	page.setFlash(ok)
	return page
}

func (a *App) handleAdminSystem(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_system", http.StatusOK, a.buildAdminSystem(r, r.URL.Query().Get("ok")))
}

func (a *App) newAccessHint(r *http.Request, newAddr string) string {
	host, port, err := net.SplitHostPort(newAddr)
	if err != nil {
		return ""
	}
	scheme := "http"
	if c := a.Config(); c != nil && strings.HasPrefix(c.AppURL, "https://") {
		scheme = "https"
	}
	if host == "0.0.0.0" || host == "::" || host == "" {
		reqHost := r.Host
		if h, _, err := net.SplitHostPort(reqHost); err == nil {
			reqHost = h
		}
		host = reqHost
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}

func (a *App) handleAdminSystemListen(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	newAddr := strings.TrimSpace(r.PostFormValue("listen_addr"))
	page := a.buildAdminSystem(r, "")
	page.ListenAddr = newAddr // keep user's attempted value in the input
	if err := config.ValidateListen(newAddr); err != nil {
		page.ListenError = err.Error()
		page.Flash = ""
		a.render(w, r, "admin_system", http.StatusBadRequest, page)
		return
	}
	oldAddr := ""
	if c := a.Config(); c != nil {
		oldAddr = c.ListenAddr
	}
	if err := a.Rebind(newAddr); err != nil {
		page.ListenError = err.Error()
		page.Flash = ""
		a.render(w, r, "admin_system", http.StatusBadRequest, page)
		return
	}
	a.adminLog(r, "system.listen", fmt.Sprintf("监听地址由 %s 更新为 %s", oldAddr, newAddr))
	fresh := a.buildAdminSystem(r, "port")
	fresh.JustChanged = true
	fresh.NewAddr = newAddr
	fresh.NewAccessHint = a.newAccessHint(r, newAddr)
	a.render(w, r, "admin_system", http.StatusOK, fresh)
}

var _ = auth.HashToken
