// Package demo provides the built-in, render-only demonstration dataset used in M1
// so every page can be reviewed before real notes are persisted (M2).
package demo

import (
	"embed"
	"fmt"
	"hash/fnv"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/markdown"
)

//go:embed notes/notes.md
var notesFS embed.FS

// ReactionWhitelist is the fixed set of 24 allowed reaction emojis.
var ReactionWhitelist = []string{
	"👍", "❤️", "😂", "😍", "🎉", "🔥", "👏", "😮", "😢", "🤔", "💡", "☕",
	"🌱", "🌅", "🌙", "✨", "😴", "🥰", "🙌", "💯", "🚀", "📚", "🎧", "😌",
}

// AvatarPalette is used for stable-color initial avatars (no custom avatar set).
var AvatarPalette = []string{
	"#6750A4", "#006A6A", "#8E4585", "#B3261E", "#0061A4",
	"#7D5260", "#2E7D32", "#B06000", "#3F51B5", "#00695C",
}

// AvatarColor deterministically picks a palette color for a name.
func AvatarColor(key string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(key)))
	return AvatarPalette[int(h.Sum32())%len(AvatarPalette)]
}

// Title is a decorative title definition.
type Title struct {
	ID    int64
	Name  string
	Color string
}

// Author is a demo user.
type Author struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
	TitleName   string
	TitleColor  string
}

// Image describes a demo illustration served from /assets/demo/.
type Image struct {
	Name   string
	Width  int
	Height int
	Color  string
	Alt    string
}

// Src returns the local asset URL.
func (im Image) Src() string { return "/assets/demo/" + im.Name + ".svg" }

// Note is one demo memo.
type Note struct {
	ID         int64
	AuthorID   int64
	Content    string
	Visibility string // public | login | private
	Pinned     bool
	CreatedAt  time.Time
	Images     []Image
	Reactions  map[string]int
	Tags       []string
}

// Dataset holds the complete demo content.
type Dataset struct {
	Titles       []Title
	Authors      []Author
	Notes        []Note
	authorByID   map[int64]*Author
	authorByName map[string]*Author
	noteByID     map[int64]*Note
}

var demoImages = map[string]Image{
	"dawn":     {Name: "dawn", Width: 1200, Height: 800, Color: "#F4A261", Alt: "海边的日出"},
	"ocean":    {Name: "ocean", Width: 1200, Height: 800, Color: "#2A9D8F", Alt: "海浪与礁石"},
	"forest":   {Name: "forest", Width: 900, Height: 1200, Color: "#2D6A4F", Alt: "山林间的溪水"},
	"mountain": {Name: "mountain", Width: 1200, Height: 800, Color: "#457B9D", Alt: "云雾中的山脊"},
	"coffee":   {Name: "coffee", Width: 1200, Height: 900, Color: "#8D5B3F", Alt: "一杯手冲咖啡"},
	"dusk":     {Name: "dusk", Width: 1200, Height: 800, Color: "#E76F51", Alt: "黄昏的城市江边"},
	"code":     {Name: "code", Width: 1400, Height: 900, Color: "#334155", Alt: "深夜的代码编辑器"},
	"paper":    {Name: "paper", Width: 1200, Height: 800, Color: "#D4A373", Alt: "摊开的笔记本与钢笔"},
	"autumn":   {Name: "autumn", Width: 1200, Height: 800, Color: "#C97B3D", Alt: "秋天的林荫道"},
}

func img(name string) Image { return demoImages[name] }

// New builds the dataset anchored at now (local time is converted to UTC storage).
func New(now time.Time) *Dataset {
	now = now.UTC()
	d := &Dataset{
		Titles: []Title{
			{ID: 1, Name: "记录者", Color: "primary"},
			{ID: 2, Name: "夜猫子", Color: "violet"},
			{ID: 3, Name: "Early Bird", Color: "amber"},
			{ID: 4, Name: "城市漫游", Color: "sky"},
			{ID: 5, Name: "摄影爱好者", Color: "emerald"},
			{ID: 6, Name: "灵感捕手", Color: "rose"},
			{ID: 7, Name: "咖啡续命", Color: "tertiary"},
			{ID: 8, Name: "慢生活", Color: "secondary"},
		},
		Authors: []Author{
			{ID: 101, Username: "linyu", DisplayName: "林屿", Role: "owner", TitleName: "记录者", TitleColor: "primary"},
			{ID: 102, Username: "morningshu", DisplayName: "晨书", Role: "user", TitleName: "Early Bird", TitleColor: "amber"},
			{ID: 103, Username: "xiaoman", DisplayName: "小满", Role: "user", TitleName: "夜猫子", TitleColor: "violet"},
			{ID: 104, Username: "kevinw", DisplayName: "Kevin Wang", Role: "user", TitleName: "城市漫游", TitleColor: "sky"},
			{ID: 105, Username: "yizhi", DisplayName: "一只鹿", Role: "user", TitleName: "摄影爱好者", TitleColor: "emerald"},
		},
	}
	d.authorByID = map[int64]*Author{}
	d.authorByName = map[string]*Author{}
	for i := range d.Authors {
		a := &d.Authors[i]
		d.authorByID[a.ID] = a
		d.authorByName[strings.ToLower(a.Username)] = a
	}
	contents := mustParseNotesFile()

	type meta struct {
		id     int64
		author int64
		offset time.Duration // negative from now
		months int           // whole years back (for 那年今日)
		vis    string
		pinned bool
		imgs   []string
		react  map[string]int
	}
	metas := []meta{
		{1001, 101, -25 * time.Minute, 0, "public", false, nil, map[string]int{"😍": 6, "👍": 4, "🌱": 2}},
		{1002, 103, -70 * time.Minute, 0, "public", false, nil, map[string]int{"😴": 5, "🤔": 2, "❤️": 3}},
		{1003, 102, -2 * time.Hour, 0, "public", true, nil, map[string]int{"🌅": 8, "👍": 7, "💪": 3}},
		{1004, 105, -200 * time.Minute, 0, "public", false, []string{"dawn", "ocean"}, map[string]int{"😍": 9, "🌅": 4, "❤️": 5}},
		{1005, 104, -5 * time.Hour, 0, "public", false, []string{"dusk"}, map[string]int{"🚀": 4, "😄": 3}},
		{1006, 101, -6*time.Hour - 30*time.Minute, 0, "login", false, nil, map[string]int{"🤔": 2, "👍": 3}},
		{1007, 103, -8 * time.Hour, 0, "public", false, nil, map[string]int{"💬": 4, "❤️": 6, "☕": 2}},
		{1008, 104, -10 * time.Hour, 0, "public", false, []string{"coffee"}, map[string]int{"☕": 6, "😋": 2}},
		{1009, 102, -12 * time.Hour, 0, "public", false, []string{"paper"}, map[string]int{"🌱": 3, "👍": 2}},
		{1010, 105, -26 * time.Hour, 0, "public", false, []string{"forest", "mountain"}, map[string]int{"🏔️": 7, "😍": 4, "🌱": 3}},
		{1011, 101, -27 * time.Hour, 0, "public", false, nil, map[string]int{"👍": 5, "💡": 4}},
		{1012, 103, -30 * time.Hour, 0, "login", false, nil, map[string]int{"🌙": 3, "🤔": 2}},
		{1013, 101, -2 * 24 * time.Hour, 0, "public", false, []string{"code"}, map[string]int{"😍": 5, "💡": 3, "🔥": 2}},
		{1014, 102, -2*24*time.Hour - 5*time.Hour, 0, "public", false, nil, map[string]int{"📚": 6, "👍": 3}},
		{1015, 103, -3 * 24 * time.Hour, 0, "public", false, nil, map[string]int{"✨": 4, "❤️": 3}},
		{1016, 104, -3*24*time.Hour - 6*time.Hour, 0, "public", false, []string{"dusk"}, map[string]int{"😍": 8, "🌅": 4}},
		{1017, 105, -4 * 24 * time.Hour, 0, "public", false, nil, map[string]int{"👍": 5, "😍": 2}},
		{1018, 101, -4*24*time.Hour - 7*time.Hour, 0, "public", false, nil, map[string]int{"✅": 4, "👍": 2}},
		{1019, 102, -5 * 24 * time.Hour, 0, "public", false, []string{"autumn"}, map[string]int{"🌅": 5, "❤️": 2}},
		{1020, 103, -6 * 24 * time.Hour, 0, "public", false, []string{"ocean"}, map[string]int{"☕": 3, "😌": 3}},
		{1021, 104, -7 * 24 * time.Hour, 0, "public", false, nil, map[string]int{"👍": 7, "😂": 4}},
		{1022, 105, -9 * 24 * time.Hour, 0, "public", false, []string{"autumn"}, map[string]int{"😍": 6, "🥰": 3}},
		{1023, 101, -12 * 24 * time.Hour, 0, "public", false, nil, map[string]int{"💬": 4, "💡": 3}},
		{1024, 103, -18 * 24 * time.Hour, 0, "public", false, nil, map[string]int{"🌧️": 5, "🎧": 3}},
		{1025, 102, -21 * 24 * time.Hour, 0, "public", false, nil, map[string]int{"📚": 3, "😂": 2}},
		{1026, 101, -33 * 24 * time.Hour, 0, "public", false, nil, map[string]int{"🎉": 6, "❤️": 4}},
		{1027, 105, -2 * time.Hour, 1, "public", false, []string{"ocean"}, map[string]int{"❤️": 4, "😍": 2}},
		{1028, 103, -5 * time.Hour, 1, "public", false, nil, map[string]int{"☕": 3, "😂": 2}},
		{1029, 101, -40 * 24 * time.Hour, 0, "private", false, nil, map[string]int{"🔒": 1}},
	}
	for _, m := range metas {
		created := now.Add(m.offset)
		if m.months > 0 {
			created = now.AddDate(-m.months, 0, 0).Add(m.offset)
		}
		n := Note{
			ID:         m.id,
			AuthorID:   m.author,
			Content:    contents[m.id],
			Visibility: m.vis,
			Pinned:     m.pinned,
			CreatedAt:  created,
			Reactions:  m.react,
		}
		for _, name := range m.imgs {
			n.Images = append(n.Images, img(name))
		}
		n.Tags = markdown.ExtractTags(n.Content)
		d.Notes = append(d.Notes, n)
	}
	d.noteByID = map[int64]*Note{}
	for i := range d.Notes {
		d.noteByID[d.Notes[i].ID] = &d.Notes[i]
	}
	return d
}

// mustParseNotesFile parses the embedded notes asset. It panics only
// when the build-time embedded data is unreadable (a Must-style invariant).
func mustParseNotesFile() map[int64]string {
	b, err := notesFS.ReadFile("notes/notes.md")
	if err != nil {
		panic(err)
	}
	re := regexp.MustCompile(`(?m)^===(\d+)===\s*$`)
	locs := re.FindAllStringSubmatchIndex(string(b), -1)
	out := map[int64]string{}
	for i, loc := range locs {
		id, _ := strconv.ParseInt(string(b[loc[2]:loc[3]]), 10, 64)
		start := loc[1]
		end := len(b)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		out[id] = strings.TrimSpace(string(b[start:end]))
	}
	return out
}

// Author returns the demo author by ID (nil if not found).
func (d *Dataset) Author(id int64) *Author {
	if a, ok := d.authorByID[id]; ok {
		return a
	}
	return nil
}

// AuthorByUsername looks up a demo author case-insensitively.
func (d *Dataset) AuthorByUsername(username string) *Author {
	if a, ok := d.authorByName[strings.ToLower(username)]; ok {
		return a
	}
	return nil
}

// NoteByID looks up a demo note.
func (d *Dataset) NoteByID(id int64) *Note {
	if n, ok := d.noteByID[id]; ok {
		return n
	}
	return nil
}

// TitleGranted reports whether a demo title name maps to a color.
func (d *Dataset) TitleColor(name string) (string, bool) {
	for _, t := range d.Titles {
		if strings.EqualFold(t.Name, name) {
			return t.Color, true
		}
	}
	return "", false
}

// HeatmapCount returns the deterministic demo post count for a user on a local date
// (YYYY-MM-DD in Asia/Shanghai). Active days follow a stable hash so every render matches.
func (d *Dataset) HeatmapCount(username, date string) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.ToLower(username) + "|" + date))
	v := h.Sum64()
	bucket := v % 100
	if bucket >= 54 {
		return 0
	}
	sub := (v / 100) % 10
	switch {
	case sub < 4:
		return 1 + int((v/1000)%2) // 1–2
	case sub < 7:
		return 3 + int((v/1000)%2) // 3–4
	case sub < 9:
		return 5 + int((v/1000)%3) // 5–7
	default:
		return 8 + int((v/1000)%5) // 8–12
	}
}

// LogEntry is a demo admin log row.
type LogEntry struct {
	Username  string
	Action    string
	Detail    string
	IP        string
	CreatedAt time.Time
}

// Logs returns sample audit entries for the admin log page preview.
func (d *Dataset) Logs(now time.Time) []LogEntry {
	now = now.UTC()
	return []LogEntry{
		{Username: "林屿", Action: "site.settings", Detail: "更新站点设置：站点名称、页脚说明", IP: "127.0.0.1", CreatedAt: now.Add(-3 * time.Hour)},
		{Username: "林屿", Action: "titles.grant", Detail: "授予头衔「摄影爱好者」给 @yizhi", IP: "127.0.0.1", CreatedAt: now.Add(-26 * time.Hour)},
		{Username: "林屿", Action: "titles.grant", Detail: "授予头衔「Early Bird」给 @morningshu", IP: "127.0.0.1", CreatedAt: now.Add(-50 * time.Hour)},
		{Username: "林屿", Action: "appearance.save", Detail: "更新默认外观：跟随系统 · #6750A4", IP: "127.0.0.1", CreatedAt: now.Add(-3 * 24 * time.Hour)},
		{Username: "林屿", Action: "member.quota", Detail: "将 @xiaoman 的配额设置为 300 MB", IP: "127.0.0.1", CreatedAt: now.Add(-5 * 24 * time.Hour)},
		{Username: "林屿", Action: "system.listen", Detail: "监听地址更新为 0.0.0.0:20000", IP: "127.0.0.1", CreatedAt: now.Add(-6 * 24 * time.Hour)},
	}
}

// DemoGrants returns demo title grants per username (used by admin members/titles pages).
func (d *Dataset) DemoGrants() map[int64][]int64 {
	// author ID -> granted title IDs
	return map[int64][]int64{
		101: {1, 6, 8},
		102: {2, 3},
		103: {2, 7},
		104: {4, 7},
		105: {5, 6},
	}
}

// TitleByID finds a demo title.
func (d *Dataset) TitleByID(id int64) *Title {
	for i := range d.Titles {
		if d.Titles[i].ID == id {
			return &d.Titles[i]
		}
	}
	return nil
}

// Summary returns a short description of the dataset for logs/tests.
func (d *Dataset) Summary() string {
	return fmt.Sprintf("%d authors, %d notes, %d titles", len(d.Authors), len(d.Notes), len(d.Titles))
}
