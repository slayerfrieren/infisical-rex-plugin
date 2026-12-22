package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type wizard struct {
	account                           row
	launch                            request
	duration, reason, problem, target string
	field                             int
	replace                           bool
}

var durationPattern = regexp.MustCompile("^(?:[0-9]+h)?(?:[0-9]+m)?(?:[0-9]+s)?$")

func durationText(seconds int) string {
	if seconds%3600 == 0 {
		return fmt.Sprintf("%dh", seconds/3600)
	}
	if seconds%60 == 0 {
		return fmt.Sprintf("%dm", seconds/60)
	}
	return fmt.Sprintf("%ds", seconds)
}

func (m *model) review(account row, req request) {
	seconds := 3600
	if account.Maximum > 0 {
		seconds = min(seconds, account.Maximum)
	}
	req.Op = "open"
	req.Status, req.Checks, req.Maximum = account.Status, account.Checks, account.Maximum
	m.notice = ""
	if account.Type == "windows-ad" && account.Status != "Approval" {
		req.Fresh = true
	}
	m.form = &wizard{account: account, launch: req, duration: durationText(seconds), field: 1}
}

func (f *wizard) durationError() string {
	d, err := time.ParseDuration(f.duration)
	if err != nil || d <= 0 || len(f.duration) > 32 || !durationPattern.MatchString(f.duration) {
		return "Use a positive duration such as 30m or 1h15m."
	}
	if limit := f.account.Maximum; limit > 0 && d/time.Second > time.Duration(limit) {
		return "Maximum duration is " + durationText(limit) + "."
	}
	return ""
}

func (f *wizard) validate() string {
	if problem := f.durationError(); problem != "" {
		f.field, f.replace = 0, true
		return problem
	}
	if f.account.NeedsReason && strings.TrimSpace(f.reason) == "" {
		f.field = 1
		return "An audit reason is required."
	}
	if utf8.RuneCountInString(f.reason) > 500 {
		f.field = 1
		return "Use at most 500 characters."
	}
	return ""
}

func (f *wizard) edit(text string) {
	f.problem = ""
	if f.field == 0 {
		if f.replace {
			f.duration = ""
			f.replace = false
		}
		if len(f.duration)+len(text) <= 32 {
			f.duration += printable(text)
		} else {
			f.problem = "Duration too long."
		}
	} else if f.field == 3 {
		if len(f.target)+len(text) <= 255 {
			f.target += printable(text)
		}
	} else if f.field == 1 {
		if utf8.RuneCountInString(f.reason+text) > 500 {
			f.problem = "Maximum 500 characters. Paste ignored."
			return
		}
		f.reason += printable(text)
	}
}

func (m *model) formKey(key, text string) tea.Cmd {
	f := m.form
	f.problem = ""
	switch key {
	case "esc", "cancel":
		if m.reviewOnly {
			return tea.Quit
		}
		m.form = nil
	case "ctrl+t":
		if f.account.Type == "windows-ad" && f.account.Status != "Approval" {
			f.field = 3
		}
	case "tab", "down", "shift+tab", "up":
		if f.field == 3 {
			f.field = 1
			return nil
		}
		step := 1
		if key == "up" || key == "shift+tab" {
			step = 2
		}
		f.field = (f.field + step) % 3
		f.replace = f.field == 0
	case "custom":
		f.field = 0
		f.replace = true
	case "15m", "30m", "1h":
		f.duration = key
		f.field = 1
	case "reason":
		f.field = 1
	case "backspace", "ctrl+h", "ctrl+u":
		if f.field == 2 {
			return nil
		}
		v := &f.reason
		if f.field == 0 {
			v = &f.duration
		}
		if f.field == 3 {
			v = &f.target
		}
		if key == "ctrl+u" || (f.field == 0 && f.replace) {
			*v = ""
		} else if len(*v) > 0 {
			_, n := utf8.DecodeLastRuneInString(*v)
			*v = (*v)[:len(*v)-n]
		}
		f.replace = false
	case "enter", "confirm":
		if key == "enter" && f.field == 3 {
			f.field = 1
			return nil
		}
		if key == "enter" && f.field == 0 {
			if f.problem = f.durationError(); f.problem != "" {
				f.replace = true
				return nil
			}
			f.field = 1
			return nil
		}
		f.problem = f.validate()
		if f.problem != "" {
			return nil
		}
		if key == "enter" && f.field != 2 {
			f.field = 2
			return nil
		}
		req := f.launch
		req.Duration = f.duration
		req.Target = strings.TrimSpace(f.target)
		if f.account.Status == "Approval" {
			req.Op = "request"
			d, _ := time.ParseDuration(f.duration)
			req.Seconds = int64(d / time.Second)
		}
		req.Reason = strings.TrimSpace(f.reason)
		m.form = nil
		return m.start(req)
	default:
		f.edit(text)
	}
	return nil
}

func (f *wizard) buttons(y, x int) (string, string) {
	switch y {
	case 5:
		return controls([]control{{"[15m]", "15m"}, {"[30m]", "30m"}, {"[1h]", "1h"}, {"[Edit]", "custom"}}, x)
	case 11:
		confirm := "[Connect]"
		if f.account.Status == "Approval" {
			confirm = "[Request access]"
		}
		if f.field == 2 {
			confirm = accent.Render(confirm)
		}
		return controls([]control{{"[Cancel]", "cancel"}, {confirm, "confirm"}}, x)
	}
	return "", ""
}

func (m *model) formClick(x, y int) tea.Cmd {
	switch y {
	case 3:
		return m.formKey("ctrl+t", "")
	case 4:
		return m.formKey("custom", "")
	case 7, 8:
		return m.formKey("reason", "")
	default:
		_, key := m.form.buttons(y, x)
		if key != "" {
			return m.formKey(key, "")
		}
	}
	return nil
}

func (m *model) formView(width int, icons *iconList) []string {
	f := m.form
	r := f.account
	heading := "REVIEW ACCESS"
	if m.demo {
		heading += " · DEMO"
	}
	lines := make([]string, 13)
	lines[0] = accent.Render(heading) + strings.Repeat(" ", max(0, width-ansi.StringWidth(heading)-3)) + text.Render("[x]")
	lines[1] = emphasis.Render(printable(f.launch.Path))
	lines[2] = printable(f.launch.Mode + "  ·  " + r.Status + "  " + r.Checks)
	limit := ""
	if r.Maximum > 0 {
		limit = "  (max " + durationText(r.Maximum) + ")"
	}
	lines[4] = "Duration   " + f.duration + limit
	if f.field == 0 {
		lines[4] = accent.Render("Duration   " + f.duration + "▏" + limit)
	}
	lines[5], _ = f.buttons(5, -1)
	lines[7] = "Audit reason (optional)"
	if r.NeedsReason {
		lines[7] = "Audit reason (required)"
	}
	input := f.reason
	if n := ansi.StringWidth(input) - width + 2; n > 0 {
		input = ansi.TruncateLeft(input, n, "…")
	}
	lines[8] = input
	if f.field == 1 {
		lines[8] = accent.Render(input + "▏")
	}
	lines[9] = text.Render("Recorded by Infisical · avoid secrets")
	if m.demo {
		lines[9] = text.Render("Simulation · no access request sent")
	}
	if f.problem != "" {
		if f.field == 0 {
			lines[6] = danger.Render(f.problem)
		} else {
			lines[9] = danger.Render(f.problem)
		}
	} else if f.field == 2 {
		reason := strings.TrimSpace(f.reason)
		if reason == "" {
			reason = "No reason supplied"
		}
		lines[10] = emphasis.Render("Review  ·  " + f.duration + "  ·  " + reason)
	}
	lines[11], _ = f.buttons(11, -1)
	lines[12] = text.Render("Tab Move   Enter Next   Esc Back")
	if f.field == 2 {
		lines[12] = accent.Render("Enter Submit   Esc Back")
	}
	scope := f.launch.Caption
	if scope == "" {
		scope = f.launch.Profile
	}
	lines[3] = text.Render("Profile    " + printable(scope))
	if f.account.Type == "windows-ad" && f.account.Status != "Approval" {
		lines[3] = "Ctrl+T Target  " + f.target
		if f.field == 3 {
			lines[3] = highlight.Render(lines[3] + "▏")
		}
	}
	if f.problem == "" && f.account.Status != "Approval" && (f.account.Type == "windows" || f.account.Type == "windows-ad") {
		lines[9] = "Open the .rdp file shown by the CLI"
		if f.launch.Mode == "Proxy + RDP" {
			lines[9] = "Opens your default RDP app via the local proxy"
		}
	}
	if m.height >= 17 {
		label := icons.label(r.Type, leftMargin, len(lines)+2)
		lines = append(lines, "", m.divider(width), resource.Render(label+"  "+printable(r.Template)))
		if r.Expiry != "" {
			lines = append(lines, "Grant expires  "+localStamp(r.Expiry))
		}
	}
	return lines
}
