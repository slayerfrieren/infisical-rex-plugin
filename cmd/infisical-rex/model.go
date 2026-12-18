package main

import (
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

type page int

const (
	accounts page = iota
	sessions
	requests
	favorites
	quick
)

var views = map[string]page{"--browse": accounts, "--popup": accounts, "--demo": accounts, "--tabs": sessions, "--requests": requests, "--favorites": favorites, "--quick": quick}
var titles = []string{"Accounts", "Sessions", "Requests", "Favorites", "Quick connect"}
var basicModes = []string{"Connect", "Proxy + Shell", "Proxy"}

type model struct {
	mark                                       halftone
	sweep                                      float64
	sweepID, frame                             int
	sweepStart, motionStart                    time.Time
	contexts                                   [quick]*browserState
	scope                                      string
	total                                      int
	form                                       *wizard
	now, nextRefresh                           time.Time
	generation                                 int
	refreshing                                 bool
	service                                    backend
	page                                       page
	popup, overlay, demo, manual, help, motion bool
	width, height, cursor, offset              int
	query, kind, folder, mode, notice, busy    string
	data                                       response
	visible                                    []int
	spinner                                    spinner.Model
}

func newModel(p page, service backend, demo bool) *model {
	m := &model{page: p, overlay: p == quick || p == sessions, service: service, demo: demo,
		now: time.Now(), width: 80, height: 24, motion: os.Getenv("INFISICAL_REX_REDUCED_MOTION") != "1",
		spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	return m
}

func status(state string) string { return "\033]7501;state=" + state + ":app=infisical\033\\" }

func (m *model) start(req request) tea.Cmd {
	m.generation++
	m.busy = req.Op
	service := m.service
	cmds := []tea.Cmd{func() tea.Msg { return result{req, service(req)} }}
	if m.loading() && !m.overlay {
		// Recheck ANSI cyan in case the theme changed between loads.
		cmds = append(cmds, tea.Raw("\x1b]4;6;?\x1b\\"))
	}
	if m.motion {
		m.frame, m.motionStart = 0, time.Now()
		m.spinner.Spinner = spinner.MiniDot
		if m.showLogo() {
			m.spinner.Spinner.FPS = frameInterval
		}
		cmds = append(cmds, m.spinner.Tick)
	}
	if !m.demo {
		cmds = append(cmds, tea.Raw(status("working")))
	}
	return tea.Batch(cmds...)
}

func (m *model) load() tea.Cmd {
	m.data = response{}
	m.visible = nil
	m.total = 0
	m.cursor = 0
	m.mode, m.notice = "", ""
	op := "catalog"
	if m.page == sessions {
		op = "panes"
	}
	return m.start(request{Op: op, Dashboard: m.page == sessions && !m.overlay})
}

func (m *model) Init() tea.Cmd {
	var graphics tea.Cmd
	if !m.overlay {
		graphics = tea.RequestImageSupport
	}
	if m.popup {
		return tea.Batch(m.start(request{Op: "catalog", Restore: true}), tick(), graphics)
	}
	return tea.Batch(m.load(), tick(), graphics)
}

func (m *model) done(r result) tea.Cmd {
	m.notice = r.data.Error
	loading := r.req.Op == "catalog" || r.req.Op == "panes"
	if loading {
		m.setData(r.data)
		m.nextRefresh = time.Now().Add(30 * time.Second)
		switch {
		case r.req.Restore:
			m.restore(r.data.State)
		case !m.overlay && r.data.Error == "":
			m.resumePage()
		default:
			m.filter()
		}
	}
	m.busy = ""
	if m.notice == "" {
		switch r.req.Op {
		case "star":
			for i := range m.data.Rows {
				if m.data.Rows[i].ID == r.req.ID {
					m.data.Rows[i].Star = r.data.Star
				}
			}
		case "reconnect":
			if len(r.data.Rows) != 1 || r.data.Rows[0].Blocked != "" {
				m.notice = "Account unavailable. Refresh Sessions."
				break
			}
			account := r.data.Rows[0]
			mode := "Connect"
			if account.Database {
				mode = "Proxy + Shell"
			}
			m.review(account, request{ID: account.ID, Profile: r.data.Profile, Caption: r.data.Caption, Path: account.Path, Type: account.Type, Mode: mode, Fresh: true})
		case "lookup", "open", "focus":
			if r.req.Op == "lookup" && !r.data.Reused {
				m.review(m.selected(), r.req)
				break
			}
			if m.overlay || m.popup {
				return tea.Quit
			}
			verb := "Opened "
			if r.data.Reused || r.req.Op == "focus" {
				verb = "Focused "
			}
			m.notice = verb + r.req.Path
			if m.demo {
				m.notice = "Demo only · " + r.req.Path + " · no connection made"
			}
		}
	}
	if !loading {
		m.filter()
	}
	if !m.demo {
		return tea.Raw(status("blocked:kind=question"))
	}
	return nil
}

func folderOf(r row) string {
	i := strings.LastIndexByte(r.Path, '/')
	if i < 0 {
		return ""
	}
	return r.Path[:i]
}

func (m *model) included(r row) bool {
	return (m.page != favorites || r.Star) && (m.page != requests || r.Pending)
}

func (m *model) filter() {
	m.visible = m.visible[:0]
	m.total = 0
	terms := strings.Fields(strings.ToLower(m.query))
	for i, r := range m.data.Rows {
		if m.manual || !m.included(r) {
			continue
		}
		m.total++
		if (m.kind != "" && r.Type != m.kind) || (m.folder != "" && folderOf(r) != m.folder) || !r.matches(terms, nil) {
			continue
		}
		m.visible = append(m.visible, i)
	}
	m.cursor = max(0, min(m.cursor, len(m.visible)-1))
	m.scrollToCursor()
}

func (m *model) scrollToCursor() {
	m.offset = max(0, min(m.offset, len(m.visible)-m.capacity(), m.cursor))
	m.offset = max(m.offset, m.cursor-m.capacity()+1)
}

func (m *model) changePage(target page) tea.Cmd {
	if m.overlay || m.manual || m.page == target {
		return nil
	}
	m.generation++
	previous := m.page
	m.contexts[previous] = m.currentState()
	m.page = target
	m.clear()
	m.notice = ""
	if previous == sessions || target == sessions || m.data.Profile == "" {
		return m.transition(m.load())
	}
	m.resumePage()
	return m.transition(nil)
}

// Cycle distinct values in catalog order, including the unfiltered view.
func (m *model) nextFilter(current string, value func(row) string) string {
	seen := map[string]bool{"": true}
	next := current == ""
	for _, r := range m.data.Rows {
		key := value(r)
		if !m.included(r) || seen[key] {
			continue
		}
		if next {
			return key
		}
		seen[key] = true
		next = key == current
	}
	return ""
}

func (m *model) selected() row {
	if len(m.visible) == 0 {
		return row{}
	}
	return m.data.Rows[m.visible[m.cursor]]
}

func (m *model) modes() ([]string, int) {
	r := m.selected()
	modes := r.Modes
	if len(modes) == 0 {
		modes = basicModes
	}
	i := slices.Index(modes, m.mode)
	if i < 0 {
		i = 0
		if m.page == quick && r.Database && len(modes) > 1 {
			i = 1
		}
	}
	return modes, i
}

func (m *model) activate(fresh bool) tea.Cmd {
	r := m.selected()
	if m.page == requests || (!m.manual && (r.ID == "" || r.Blocked != "")) {
		return nil
	}
	if m.page == sessions {
		if fresh {
			return nil
		}
		if r.Remote {
			if r.AccountID == "" {
				m.notice = "No linked account"
				return nil
			}
			return m.start(request{Op: "reconnect", ID: r.AccountID, Profile: m.data.Profile, Caption: m.data.Caption, Path: r.Path})
		}
		return m.start(request{Op: "focus", Session: m.data.Session, ID: r.ID, Path: r.Path})
	}
	if m.manual {
		r.Path = strings.TrimSpace(m.query)
		folder, name, ok := strings.Cut(r.Path, "/")
		if !ok || folder == "" || name == "" || strings.HasPrefix(r.Path, "-") {
			m.notice = "Enter a folder/account path."
			return nil
		}
	}
	choices, i := m.modes()
	req := request{Op: "open", ID: r.ID, Type: r.Type, Profile: m.data.Profile, Caption: m.data.Caption, Path: r.Path, Mode: choices[i], Fresh: fresh}
	if m.page == quick || m.manual {
		return m.start(req)
	}
	if fresh || m.demo {
		m.review(r, req)
		return nil
	}
	req.Op = "lookup"
	return m.start(req)
}

func (m *model) clear() {
	m.query, m.kind, m.folder, m.mode = "", "", "", ""
	m.manual = false
	m.cursor = 0
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
}

func (m *model) loading() bool { return m.busy == "catalog" || m.busy == "panes" }

func (m *model) input(text string) {
	m.query += printable(text)
	m.cursor = 0
	m.filter()
}

func (m *model) key(k tea.KeyPressMsg) tea.Cmd {
	return m.shortcut(k.String(), k.Text)
}

func (m *model) shortcut(key, text string) tea.Cmd {
	if key == "ctrl+c" || (key == "esc" && m.tooSmall()) {
		return tea.Quit
	}
	if m.tooSmall() {
		return nil
	}
	if m.form != nil {
		return m.formKey(key, text)
	}
	if m.help {
		if key == "esc" || key == "?" {
			m.help = false
		}
		return nil
	}
	if m.busy != "" {
		if key == "esc" {
			return tea.Quit
		}
		// Search can start while discovery runs. Never queue a launch.
		if m.loading() {
			switch key {
			case "backspace", "ctrl+h", "ctrl+u":
			default:
				if text != "" {
					m.input(text)
				}
				return nil
			}
		} else {
			return nil
		}
	}
	m.notice = ""
	editable := m.page != sessions && m.page != requests
	switch key {
	case "esc":
		if m.query != "" {
			m.query = ""
		} else if m.manual || m.kind != "" || m.folder != "" {
			m.clear()
		} else {
			return tea.Quit
		}
	case "?":
		if !m.manual {
			m.help = true
			return nil
		}
		m.input("?")
		return nil
	case "left", "right":
		if m.overlay || m.manual {
			return nil
		}
		step := 1
		if key == "left" {
			step = -1
		}
		return m.changePage(page((int(m.page) + step + int(quick)) % int(quick)))
	case "ctrl+r":
		m.clear()
		if !m.overlay {
			m.contexts[m.page] = nil
		}
		return m.load()
	case "ctrl+p":
		if !editable {
			return nil
		}
		manual := !m.manual
		m.clear()
		m.manual = manual
	case "ctrl+f":
		r := m.selected()
		if editable && r.ID != "" {
			return m.start(request{Op: "star", ID: r.ID, Profile: m.data.Profile})
		}
	case "ctrl+t":
		if !m.manual {
			m.kind = m.nextFilter(m.kind, func(r row) string { return r.Type })
		}
	case "ctrl+g":
		if !m.manual && m.page != sessions {
			m.folder = m.nextFilter(m.folder, folderOf)
		}
	case "tab":
		if editable {
			choices, i := m.modes()
			m.mode = choices[(i+1)%len(choices)]
		}
		return nil
	case "up", "down", "pgup", "pgdown", "home", "end":
		jump := max(1, m.capacity())
		switch key {
		case "up":
			m.cursor--
		case "down":
			m.cursor++
		case "pgup":
			m.cursor -= jump
		case "pgdown":
			m.cursor += jump
		case "home":
			m.cursor = 0
		case "end":
			m.cursor = len(m.visible) - 1
		}
		m.cursor = max(0, min(m.cursor, len(m.visible)-1))
		m.scrollToCursor()
		return nil
	case "backspace", "ctrl+h":
		if chars := []rune(m.query); len(chars) > 0 {
			m.query = string(chars[:len(chars)-1])
		}
	case "ctrl+u":
		m.query = ""
	case "enter", "ctrl+n":
		return m.activate(key == "ctrl+n")
	default:
		if text != "" {
			m.input(text)
		}
		return nil
	}
	m.cursor = 0
	m.filter()
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.ImageSupportMsg:
		m.mark.graphics = msg.Protocol == tea.ImageProtocolKitty
	case uv.UnknownOscEvent:
		m.mark.palette(string(msg))
	case sweepTick:
		return m, m.advanceSweep(msg)
	case clockTick:
		return m, m.onTick(time.Time(msg))
	case refreshed:
		m.applyRefresh(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.scrollToCursor()
	case tea.MouseClickMsg:
		return m, m.click(msg)
	case tea.MouseWheelMsg:
		if m.form == nil && m.busy == "" && !m.help && !m.manual && !m.tooSmall() {
			switch msg.Button {
			case tea.MouseWheelUp:
				return m, m.shortcut("up", "")
			case tea.MouseWheelDown:
				return m, m.shortcut("down", "")
			}
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.PasteMsg:
		if m.form != nil {
			m.form.edit(msg.Content)
			return m, nil
		}
		if !m.tooSmall() && (m.busy == "" || m.loading()) && !m.help {
			m.notice = ""
			m.input(msg.Content)
		}
	case result:
		return m, m.done(msg)
	case spinner.TickMsg:
		if m.motion && m.busy != "" {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			if cmd != nil {
				m.frame = max(0, int(msg.Time.Sub(m.motionStart)/frameInterval))
			}
			return m, cmd
		}
	}
	return m, nil
}
