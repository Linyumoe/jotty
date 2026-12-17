package server

import (
	"fmt"
	"time"
)

// HeatCell is one day square in the 53×7 heatmap.
type HeatCell struct {
	Date    string
	Count   int
	Level   int
	Future  bool
	Col     int
	Row     int
	Tooltip string
}

// HeatMonth marks a month label at a week column.
type HeatMonth struct {
	Col   int
	Label string
}

// HeatmapView is the server-rendered heatmap for a profile page.
type HeatmapView struct {
	Cells   []HeatCell
	Months  []HeatMonth
	Total   int
	Longest int
	Current int
	Weeks   int
	Start   string
	End     string
}

func heatLevel(count int) int {
	switch {
	case count <= 0:
		return 0
	case count <= 2:
		return 1
	case count <= 4:
		return 2
	case count <= 7:
		return 3
	default:
		return 4
	}
}

// buildHeatmap computes the last 12 months (53 weeks × 7 days, Monday first) in the
// site timezone. For demo authors it uses deterministic demo counts; for real users it
// aggregates the visible notes that were passed in (already filtered by visibleTo).
func (a *App) buildHeatmap(username string, notes []NoteView, now time.Time, demoCounts bool) HeatmapView {
	loc := a.loc
	nowL := now.In(loc)
	today := time.Date(nowL.Year(), nowL.Month(), nowL.Day(), 0, 0, 0, 0, loc)
	weekdayMon0 := (int(today.Weekday()) + 6) % 7
	monday := today.AddDate(0, 0, -weekdayMon0)
	start := monday.AddDate(0, 0, -52*7)

	counts := map[string]int{}
	if !demoCounts {
		for _, n := range notes {
			key := n.CreatedAt.In(loc).Format("2006-01-02")
			counts[key]++
		}
	}

	hv := HeatmapView{Weeks: 53, Start: start.Format("2006-01-02"), End: today.Format("2006-01-02")}
	var lastMonth int
	for col := 0; col < 53; col++ {
		colFirst := start.AddDate(0, 0, col*7)
		if col == 0 || int(colFirst.Month()) != lastMonth {
			hv.Months = append(hv.Months, HeatMonth{Col: col, Label: fmt.Sprintf("%d月", int(colFirst.Month()))})
			lastMonth = int(colFirst.Month())
		}
		for row := 0; row < 7; row++ {
			d := colFirst.AddDate(0, 0, row)
			ds := d.Format("2006-01-02")
			cell := HeatCell{Date: ds, Col: col, Row: row}
			if d.After(today) {
				cell.Future = true
				hv.Cells = append(hv.Cells, cell)
				continue
			}
			var c int
			if demoCounts {
				c = a.demo.HeatmapCount(username, ds)
			} else {
				c = counts[ds]
			}
			cell.Count = c
			cell.Level = heatLevel(c)
			cell.Tooltip = fmt.Sprintf("%s · %d 条笔记", ds, c)
			hv.Total += c
			hv.Cells = append(hv.Cells, cell)
		}
	}

	// Longest streak across the window.
	run := 0
	for _, c := range hv.Cells {
		if c.Future {
			continue
		}
		if c.Count > 0 {
			run++
			if run > hv.Longest {
				hv.Longest = run
			}
		} else {
			run = 0
		}
	}
	// Current streak: consecutive active days ending today, or yesterday if today has no notes yet.
	byDate := map[string]int{}
	for _, c := range hv.Cells {
		if !c.Future {
			byDate[c.Date] = c.Count
		}
	}
	cursor := today
	if byDate[cursor.Format("2006-01-02")] == 0 {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for {
		if byDate[cursor.Format("2006-01-02")] > 0 {
			hv.Current++
			cursor = cursor.AddDate(0, 0, -1)
		} else {
			break
		}
	}
	return hv
}

// parseDateParam validates ?date=YYYY-MM-DD and ensures it falls within the last 12 months.
func (a *App) parseDateParam(raw string, now time.Time) (string, bool) {
	if raw == "" {
		return "", false
	}
	t, err := time.ParseInLocation("2006-01-02", raw, a.loc)
	if err != nil {
		return "", false
	}
	nowL := now.In(a.loc)
	today := time.Date(nowL.Year(), nowL.Month(), nowL.Day(), 0, 0, 0, 0, a.loc)
	if t.After(today) {
		return "", false
	}
	if t.Before(today.AddDate(0, 0, -370)) {
		return "", false
	}
	return t.Format("2006-01-02"), true
}
