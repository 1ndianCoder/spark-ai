//go:build darwin

package localtools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TimetableFile is the Edval sync the Übersicht widget keeps up to date.
func TimetableFile() string {
	return filepath.Join(home(), "Library", "Application Support", "Übersicht", "edval-timetable.json")
}

var subjectShort = map[string]string{"Mathematics": "Maths", "Technology Mandatory": "Technology", "Chapel/Tutorial 1": "Chapel/Tutorial"}

func hhmm(m int) string {
	h := (m/60+11)%12 + 1
	ap := "am"
	if m >= 720 {
		ap = "pm"
	}
	return fmt.Sprintf("%d:%02d%s", h, m%60, ap)
}

// Timetable is the next few school days, for the model to answer "what do I have tomorrow?".
func Timetable(now time.Time) string {
	raw, err := os.ReadFile(TimetableFile())
	if err != nil {
		return ""
	}
	var data struct {
		Days map[string]struct {
			Classes [][]any `json:"classes"`
		} `json:"days"`
	}
	if json.Unmarshal(raw, &data) != nil || len(data.Days) == 0 {
		return ""
	}
	var lines []string
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	shown := 0
	for i := 0; i < 14 && shown < 5; i, d = i+1, d.AddDate(0, 0, 1) {
		day, ok := data.Days[d.Format("2006-01-02")]
		if !ok || len(day.Classes) == 0 {
			continue
		}
		shown++
		label := d.Format("Monday 2 January")
		switch i {
		case 0:
			label += " (today)"
		case 1:
			label += " (tomorrow)"
		}
		lines = append(lines, label+":")
		for _, c := range day.Classes {
			if len(c) < 8 {
				continue
			}
			start, end := int(num(c[0])), int(num(c[1]))
			subject, teacher, room, oldRoom := fmt.Sprint(c[2]), fmt.Sprint(c[3]), fmt.Sprint(c[5]), fmt.Sprint(c[6])
			if s, ok := subjectShort[subject]; ok {
				subject = s
			}
			line := fmt.Sprintf("  %s–%s %s", hhmm(start), hhmm(end), subject)
			if teacher != "" {
				line += ", " + teacher
			}
			switch {
			case room != "":
				line += ", " + room
			case oldRoom != "":
				line += ", room changed from " + oldRoom
			default:
				line += ", room not set"
			}
			if num(c[7]) != 0 {
				line += " (cancelled)"
			}
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return fmt.Sprintf("The user's school timetable (today is %s):\n%s", now.Format("Monday 2 January"), strings.Join(lines, "\n"))
}
