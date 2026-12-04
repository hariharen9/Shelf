package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	qrcode "github.com/skip2/go-qrcode"

	"shelf/auth"
	"shelf/hub"
	"shelf/netutil"
	"shelf/store"
)

var (
	colBg     = lipgloss.Color("#0b0b0a")
	colCard   = lipgloss.Color("#121211")
	colElev   = lipgloss.Color("#181816")
	colBorder = lipgloss.Color("#2c2c28")
	colAccent = lipgloss.Color("#ff6a2c")
	colSelBg  = lipgloss.Color("#291811")
	colText   = lipgloss.Color("#eceae4")
	colMuted  = lipgloss.Color("#8d8b82")
	colFaint  = lipgloss.Color("#5a5952")
	colGreen  = lipgloss.Color("#46c07f")
	colRed    = lipgloss.Color("#e5484d")
	colAmber  = lipgloss.Color("#e0a23c")
	colBlue   = lipgloss.Color("#60a5fa")
	colPurple = lipgloss.Color("#c084fc")
)

type tuiConfig struct {
	port     int
	dir      string
	shareURL string
	invertQR bool
	store    *store.Store
	auth     *auth.Manager
	hub      *hub.Hub
	cancel   context.CancelFunc
}

type tickMsg time.Time
type eventMsg hub.Event
type statusClearMsg struct{}

type tuiModel struct {
	cfg      tuiConfig
	started  time.Time
	width    int
	height   int
	items    []store.Item
	cursor   int
	logs     []hub.Event
	qrLines  []string
	qrWidth  int
	showHelp bool
	status   string
	eventsCh chan hub.Event
}

func newTUIModel(cfg tuiConfig) tuiModel {
	var qrLines []string
	qrW := 0
	if q, err := qrcode.New(cfg.shareURL, qrcode.Low); err == nil {
		raw := strings.TrimRight(q.ToSmallString(cfg.invertQR), "\n")
		qrLines = strings.Split(raw, "\n")
		for _, l := range qrLines {
			if w := lipgloss.Width(l); w > qrW {
				qrW = w
			}
		}
	}
	return tuiModel{
		cfg:      cfg,
		started:  time.Now(),
		width:    100,
		height:   32,
		items:    cfg.store.List(),
		qrLines:  qrLines,
		qrWidth:  qrW,
		eventsCh: cfg.hub.SubscribeEvents(),
	}
}

func (m tuiModel) Init() tea.Cmd {
	return tea.Batch(tickCmd(), waitEventCmd(m.eventsCh))
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func waitEventCmd(ch chan hub.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return eventMsg(ev)
	}
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		m.items = m.cfg.store.List()
		if m.cursor >= len(m.items) && len(m.items) > 0 {
			m.cursor = len(m.items) - 1
		}
		return m, tickCmd()

	case eventMsg:
		ev := hub.Event(msg)
		m.logs = append([]hub.Event{ev}, m.logs...)
		if len(m.logs) > 30 {
			m.logs = m.logs[:30]
		}
		m.items = m.cfg.store.List()
		if m.cursor >= len(m.items) && len(m.items) > 0 {
			m.cursor = len(m.items) - 1
		}
		return m, waitEventCmd(m.eventsCh)

	case statusClearMsg:
		m.status = ""
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			m.cfg.cancel()
			return m, tea.Quit
		case "?":
			m.showHelp = !m.showHelp
			return m, nil
		case "esc":
			m.showHelp = false
			return m, nil
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			}
			return m, nil
		case "c":
			copyToClipboard(m.cfg.shareURL)
			return m, m.setStatus("Copied URL to clipboard")
		case "o":
			openBrowser(fmt.Sprintf("http://localhost:%d", m.cfg.port))
			return m, m.setStatus("Opened in browser")
		case "a":
			next := !m.cfg.auth.GuestUpload()
			m.cfg.auth.SetGuestUpload(next)
			state := onOffWord(next)
			m.cfg.hub.Emit(hub.Event{Type: hub.EventSettings, Message: "guests can add: " + state})
			return m, m.setStatus("Guest upload: " + state)
		case "r":
			next := !m.cfg.auth.GuestDelete()
			m.cfg.auth.SetGuestDelete(next)
			state := onOffWord(next)
			m.cfg.hub.Emit(hub.Event{Type: hub.EventSettings, Message: "guests can remove: " + state})
			return m, m.setStatus("Guest delete: " + state)
		case "p":
			if m.cfg.auth.PIN() == "" {
				b := make([]byte, 2)
				_, _ = rand.Read(b)
				pin := fmt.Sprintf("%04d", (int(b[0])<<8|int(b[1]))%10000)
				m.cfg.auth.SetPIN(pin)
				m.cfg.hub.Emit(hub.Event{Type: hub.EventSettings, Message: "PIN enabled: " + pin})
				return m, m.setStatus("PIN set: " + pin)
			}
			m.cfg.auth.SetPIN("")
			m.cfg.hub.Emit(hub.Event{Type: hub.EventSettings, Message: "PIN disabled"})
			return m, m.setStatus("PIN disabled")
		case "d", "backspace", "delete":
			if len(m.items) > 0 && m.cursor < len(m.items) {
				target := m.items[m.cursor]
				if it, ok := m.cfg.store.Remove(target.ID); ok {
					m.cfg.hub.Emit(hub.Event{Type: hub.EventDelete, ItemName: it.Label()})
					return m, m.setStatus("Removed " + it.Label())
				}
			}
			return m, nil
		case "x":
			n := m.cfg.store.Clear()
			m.cursor = 0
			m.cfg.hub.Emit(hub.Event{Type: hub.EventClear, Count: n})
			return m, m.setStatus(fmt.Sprintf("Cleared %d items", n))
		}
	}
	return m, nil
}

func (m *tuiModel) setStatus(s string) tea.Cmd {
	m.status = s
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return statusClearMsg{} })
}

func (m tuiModel) View() string {
	w := m.width
	h := m.height
	if w < 76 {
		w = 76
	}
	if h < 20 {
		h = 20
	}
	if m.showHelp {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.renderHelp(), lipgloss.WithWhitespaceBackground(colBg))
	}

	innerW := w - 2 // 1 char padding left & right

	// Fixed vertical budget so nothing ever overflows off-screen:
	// header (1) + gap (1) + body (bodyH) + gap (1) + activity (actH) + footer (1) = h
	actRows := 4
	if h < 26 {
		actRows = 2
	}
	actH := actRows + 2 // top & bottom border
	bodyH := h - (1 + 1 + 1 + actH + 1)
	if bodyH < 10 {
		bodyH = 10
	}

	// Left box must be wide enough to NEVER wrap the QR code or truncate URLs.
	leftW := maxInt(40, m.qrWidth+6)
	if leftW > innerW-38 {
		leftW = maxInt(32, innerW/2-1)
	}
	rightW := innerW - leftW - 2

	header := m.renderHeader(innerW)
	leftBox := m.renderConnectBox(leftW, bodyH)
	rightBox := m.renderShelfBox(rightW, bodyH)
	body := lipgloss.JoinHorizontal(lipgloss.Top, leftBox, "  ", rightBox)
	actBox := m.renderActivityBox(innerW, actRows)
	footer := m.renderFooter(innerW)

	ui := lipgloss.JoinVertical(lipgloss.Left, header, "", body, "", actBox, footer)
	return lipgloss.NewStyle().Padding(0, 1).MaxHeight(h).Render(ui)
}

func (m tuiModel) renderHeader(w int) string {
	left := lipgloss.NewStyle().Foreground(colAccent).Bold(true).Render("▌ ") +
		lipgloss.NewStyle().Foreground(colText).Bold(true).Render("Shelf") +
		lipgloss.NewStyle().Foreground(colMuted).Render("  local-network portal")

	up := time.Since(m.started).Truncate(time.Second)
	upStr := fmt.Sprintf("%02d:%02d:%02d", int(up.Hours()), int(up.Minutes())%60, int(up.Seconds())%60)

	used := m.cfg.store.UsedBytes()
	lim := m.cfg.store.Limits()
	sizeStr := netutil.HumanSize(used)
	if lim.MaxStorage > 0 {
		sizeStr += " / " + netutil.HumanSize(lim.MaxStorage)
	}

	right := lipgloss.NewStyle().Foreground(colGreen).Render("● live") +
		lipgloss.NewStyle().Foreground(colMuted).Render("   up ") +
		lipgloss.NewStyle().Foreground(colText).Render(upStr) +
		"   " + renderMeter(used, lim.MaxStorage) + " " +
		lipgloss.NewStyle().Foreground(colText).Bold(true).Render(sizeStr)

	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		gap = 2
	}
	return left + strings.Repeat(" ", gap) + right
}

func renderMeter(used, max int64) string {
	const slots = 8
	filled := 0
	if used > 0 {
		if max > 0 {
			filled = int(float64(used) / float64(max) * slots)
			if filled < 1 {
				filled = 1
			}
			if filled > slots {
				filled = slots
			}
		} else {
			filled = 2
		}
	}
	return lipgloss.NewStyle().Foreground(colAccent).Render(strings.Repeat("■", filled)) +
		lipgloss.NewStyle().Foreground(colFaint).Render(strings.Repeat("□", slots-filled))
}

func boxPanel(title, content string, width, height int) string {
	innerW := width - 2
	innerH := height - 2
	if innerH < 1 {
		innerH = 1
	}
	rendered := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Width(innerW).
		Height(innerH).
		Padding(0, 1).
		Render(content)

	lines := strings.Split(rendered, "\n")
	if len(lines) > 0 && title != "" {
		t := lipgloss.NewStyle().Foreground(colMuted).Bold(true).Render(" " + title + " ")
		tw := lipgloss.Width(t)
		if innerW > tw+2 {
			prefix := lipgloss.NewStyle().Foreground(colBorder).Render("╭─")
			suffix := lipgloss.NewStyle().Foreground(colBorder).Render(strings.Repeat("─", innerW-tw-1) + "╮")
			lines[0] = prefix + t + suffix
		}
	}
	return strings.Join(lines, "\n")
}

func (m tuiModel) renderConnectBox(w, h int) string {
	cw := w - 4 // inside border + padding
	var rows []string

	// Only render QR if there is enough vertical room for QR + info rows.
	infoLines := 7
	if m.cfg.auth.PIN() == "" {
		infoLines = 9
	}
	if len(m.qrLines) > 0 && m.qrWidth <= cw && len(m.qrLines)+infoLines+2 <= h-2 {
		for _, l := range m.qrLines {
			pad := (cw - lipgloss.Width(l)) / 2
			if pad < 0 {
				pad = 0
			}
			rows = append(rows, strings.Repeat(" ", pad)+l)
		}
		rows = append(rows, "")
	}

	kv := func(k, v string, st lipgloss.Style) string {
		kl := lipgloss.NewStyle().Foreground(colMuted).Width(9).Render(k)
		return kl + st.Render(trunc(v, cw-9))
	}
	urlStyle := lipgloss.NewStyle().Foreground(colAccent).Underline(true)
	rows = append(rows,
		kv("phone", m.cfg.shareURL, urlStyle),
		kv("this pc", fmt.Sprintf("http://localhost:%d", m.cfg.port), urlStyle),
		kv("data", m.cfg.dir, lipgloss.NewStyle().Foreground(colText)),
	)

	gu := lipgloss.NewStyle().Foreground(colGreen).Render("● on")
	if !m.cfg.auth.GuestUpload() {
		gu = lipgloss.NewStyle().Foreground(colRed).Render("○ off")
	}
	gd := lipgloss.NewStyle().Foreground(colGreen).Render("● on")
	if !m.cfg.auth.GuestDelete() {
		gd = lipgloss.NewStyle().Foreground(colRed).Render("○ off")
	}
	gVal := lipgloss.NewStyle().Foreground(colMuted).Render("add ") + gu +
		lipgloss.NewStyle().Foreground(colMuted).Render(" · rm ") + gd
	rows = append(rows, lipgloss.NewStyle().Foreground(colMuted).Width(9).Render("guests")+gVal)

	pin := m.cfg.auth.PIN()
	if pin == "" {
		rows = append(rows, kv("pin", "none", lipgloss.NewStyle().Foreground(colAmber)))
		if len(rows)+3 <= h-2 {
			rows = append(rows, "", lipgloss.NewStyle().Foreground(colAmber).Render("▲ No PIN set (LAN open)"))
		}
	} else {
		rows = append(rows, kv("pin", pin, lipgloss.NewStyle().Foreground(colGreen).Bold(true)))
	}

	return boxPanel("CONNECT", strings.Join(rows, "\n"), w, h)
}

func (m tuiModel) renderShelfBox(w, h int) string {
	cw := w - 4
	title := fmt.Sprintf("SHELF · %d ITEMS", len(m.items))

	// Column widths: prefix(2) + type(6) + sp(1) + name + sp(1) + size(9) + sp(1) + from(11) + sp(1) + age(4) = 36 + nameW
	nameW := cw - 36
	if nameW < 10 {
		nameW = 10
	}

	hdr := lipgloss.JoinHorizontal(lipgloss.Left,
		lipgloss.NewStyle().Width(2).Render(""),
		lipgloss.NewStyle().Foreground(colMuted).Width(6).Render("TYPE"),
		" ",
		lipgloss.NewStyle().Foreground(colMuted).Width(nameW).Render("NAME"),
		" ",
		lipgloss.NewStyle().Foreground(colMuted).Width(9).Align(lipgloss.Right).Render("SIZE"),
		" ",
		lipgloss.NewStyle().Foreground(colMuted).Width(11).Render("FROM"),
		" ",
		lipgloss.NewStyle().Foreground(colMuted).Width(4).Align(lipgloss.Right).Render("AGE"),
	)

	var lines []string
	lines = append(lines, hdr)

	// Reserve 1 line for header + 2 lines for bottom detail bar inside innerH (h-2).
	maxRows := (h - 2) - 3
	if maxRows < 1 {
		maxRows = 1
	}

	if len(m.items) == 0 {
		lines = append(lines, "", lipgloss.NewStyle().Foreground(colMuted).Render("  Nothing on the shelf yet. Drop a file or scan the QR code."))
	} else {
		start := 0
		if m.cursor >= maxRows {
			start = m.cursor - maxRows + 1
		}
		end := start + maxRows
		if end > len(m.items) {
			end = len(m.items)
		}
		for i := start; i < end; i++ {
			lines = append(lines, m.renderItemRow(m.items[i], nameW, cw, i == m.cursor))
		}
	}

	// Pad to push detail bar cleanly to the bottom of the Shelf box.
	for len(lines) < (h-2)-2 {
		lines = append(lines, "")
	}
	lines = append(lines, "")

	if len(m.items) > 0 && m.cursor < len(m.items) {
		sel := m.items[m.cursor]
		kindLbl := strings.ToUpper(strings.TrimPrefix(filepath.Ext(sel.Name), "."))
		if sel.Kind == store.KindNote {
			kindLbl = "NOTE"
		} else if sel.Kind == store.KindBundle {
			kindLbl = fmt.Sprintf("BUNDLE (%d files)", len(sel.Files))
		} else if kindLbl == "" {
			kindLbl = "FILE"
		}
		expStr := "kept until removed"
		if sel.Expires > 0 {
			if rem := time.Until(time.UnixMilli(sel.Expires)).Truncate(time.Second); rem > 0 {
				expStr = "expires in " + shortDur(rem)
			}
		}
		if sel.MaxHits > 0 {
			expStr = fmt.Sprintf("burn after %d pull", sel.MaxHits)
		}
		det := fmt.Sprintf(" %s · %s · %s · from %s · %s",
			trunc(sel.Label(), 26), kindLbl, netutil.HumanSize(sel.Size), sel.From, expStr)
		lines = append(lines, lipgloss.NewStyle().Background(colElev).Foreground(colText).Width(cw).Render(trunc(det, cw)))
	} else {
		lines = append(lines, lipgloss.NewStyle().Background(colElev).Foreground(colMuted).Width(cw).Render(" No item selected"))
	}

	return boxPanel(title, strings.Join(lines, "\n"), w, h)
}

func (m tuiModel) renderItemRow(it store.Item, nameW, totalW int, selected bool) string {
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(it.Name), "."))
	if it.Kind == store.KindNote {
		ext = "TXT"
	} else if it.Kind == store.KindBundle {
		ext = "ZIP"
	} else if ext == "" {
		ext = "FILE"
	}
	if len(ext) > 4 {
		ext = ext[:4]
	}

	pillBg := colElev
	switch ext {
	case "PNG", "JPG", "JPEG", "WEBP", "GIF":
		pillBg = lipgloss.Color("#4a2511")
	case "PDF":
		pillBg = lipgloss.Color("#4c1d1d")
	case "MP4", "MKV", "MOV", "WEBM":
		pillBg = lipgloss.Color("#143b2c")
	case "ZIP", "RAR", "7Z":
		pillBg = lipgloss.Color("#422a11")
	}

	var rowBg lipgloss.TerminalColor = lipgloss.NoColor{}
	if selected {
		rowBg = colSelBg
	}

	prefix := lipgloss.NewStyle().Width(2).Background(rowBg).Render("  ")
	if selected {
		prefix = lipgloss.NewStyle().Width(2).Background(rowBg).Foreground(colAccent).Bold(true).Render("▸ ")
	}
	pill := lipgloss.NewStyle().Background(pillBg).Foreground(colText).Bold(true).Width(6).Align(lipgloss.Center).Render(ext)

	name := it.Label()
	if it.Kind == store.KindNote {
		name = strings.ReplaceAll(strings.TrimSpace(it.Text), "\n", " ")
	}
	tag := ""
	if it.MaxHits > 0 {
		tag = " [burn]"
	} else if it.Expires > 0 {
		if rem := time.Until(time.UnixMilli(it.Expires)); rem > 0 {
			tag = " [" + shortDur(rem) + "]"
		}
	}
	avail := nameW - len([]rune(tag))
	if avail < 6 {
		avail = 6
	}
	nameText := trunc(name, avail)
	if tag != "" {
		nameText += tag
	}
	nameCell := lipgloss.NewStyle().Width(nameW).Background(rowBg).Foreground(colText).Render(nameText)

	sizeStr := "-"
	if it.Kind != store.KindNote {
		sizeStr = netutil.HumanSize(it.Size)
	}
	sizeCell := lipgloss.NewStyle().Width(9).Align(lipgloss.Right).Background(rowBg).Foreground(colMuted).Render(sizeStr)
	fromCell := lipgloss.NewStyle().Width(11).Background(rowBg).Foreground(colMuted).Render(trunc(it.From, 11))
	ageCell := lipgloss.NewStyle().Width(4).Align(lipgloss.Right).Background(rowBg).Foreground(colMuted).Render(shortAge(time.Since(time.UnixMilli(it.Time))))
	sp := lipgloss.NewStyle().Background(rowBg).Render(" ")

	row := lipgloss.JoinHorizontal(lipgloss.Left, prefix, pill, sp, nameCell, sp, sizeCell, sp, fromCell, sp, ageCell)
	return lipgloss.NewStyle().Width(totalW).Background(rowBg).Render(row)
}

func (m tuiModel) renderActivityBox(w, maxLines int) string {
	cw := w - 4
	var rows []string
	if len(m.logs) == 0 {
		rows = append(rows, lipgloss.NewStyle().Foreground(colMuted).Render("  Waiting for activity…"))
	} else {
		limit := maxLines
		if len(m.logs) < limit {
			limit = len(m.logs)
		}
		for i := 0; i < limit; i++ {
			ev := m.logs[i]
			ts := lipgloss.NewStyle().Foreground(colMuted).Render(ev.Time.Format("15:04:05"))
			icon, col, desc := formatEventLine(ev)
			line := fmt.Sprintf("%s  %s  %s", ts, lipgloss.NewStyle().Foreground(col).Render(icon), trunc(desc, cw-13))
			rows = append(rows, line)
		}
	}
	return boxPanel("ACTIVITY", strings.Join(rows, "\n"), w, maxLines+2)
}

func formatEventLine(ev hub.Event) (string, lipgloss.Color, string) {
	switch ev.Type {
	case hub.EventUpload:
		return "↑", colGreen, fmt.Sprintf("%s %s from %s", ev.ItemName, netutil.HumanSize(ev.Size), ev.Actor)
	case hub.EventNote:
		return "✎", colPurple, fmt.Sprintf("note (%d chars) from %s", ev.Count, ev.Actor)
	case hub.EventDownload:
		return "↓", colBlue, fmt.Sprintf("%s pulled by %s", ev.ItemName, ev.Actor)
	case hub.EventZip:
		return "↓", colBlue, fmt.Sprintf("everything as zip (%d files) to %s", ev.Count, ev.Actor)
	case hub.EventDelete:
		return "✕", colRed, fmt.Sprintf("removed %s", ev.ItemName)
	case hub.EventBurn:
		return "⚑", colAmber, fmt.Sprintf("%s burned after pull", ev.ItemName)
	case hub.EventClear:
		return "✕", colAmber, fmt.Sprintf("shelf cleared (%d items)", ev.Count)
	case hub.EventExpire:
		return "⏳", colAmber, fmt.Sprintf("expired %s", ev.ItemName)
	case hub.EventSettings:
		return "⚙", colAmber, ev.Message
	default:
		return "•", colMuted, ev.Message
	}
}

func (m tuiModel) renderFooter(w int) string {
	k := func(key, label string) string {
		return lipgloss.NewStyle().Background(colElev).Foreground(colText).Padding(0, 1).Render(key) +
			lipgloss.NewStyle().Foreground(colMuted).Render(" "+label+"  ")
	}
	items := []string{
		k("↑↓", "select"), k("c", "copy"), k("o", "open"),
		k("a", "add"), k("r", "remove"), k("d", "delete"),
		k("p", "pin"), k("x", "clear"), k("?", "help"), k("q", "quit"),
	}
	var statusStr string
	statusW := 0
	if m.status != "" {
		statusStr = lipgloss.NewStyle().Foreground(colGreen).Bold(true).Render("  " + m.status)
		statusW = lipgloss.Width(statusStr)
	}
	var out strings.Builder
	curW := 0
	for _, it := range items {
		iw := lipgloss.Width(it)
		if curW+iw+statusW > w {
			break
		}
		out.WriteString(it)
		curW += iw
	}
	return out.String() + statusStr
}

func (m tuiModel) renderHelp() string {
	lines := []string{
		lipgloss.NewStyle().Foreground(colAccent).Bold(true).Render("Shelf Keyboard Shortcuts"),
		"",
		"  ↑ / ↓ or j / k    Select item",
		"  c                 Copy share URL to clipboard",
		"  o                 Open localhost UI in browser",
		"  a                 Toggle guest uploads",
		"  r                 Toggle guest deletes",
		"  p                 Generate / clear 4-digit PIN",
		"  d / Delete        Remove selected item",
		"  x                 Clear all items",
		"  q / Ctrl+C        Stop Shelf and exit",
		"",
		lipgloss.NewStyle().Foreground(colMuted).Render("  Press ? or Esc to close"),
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colAccent).
		Background(colCard).
		Padding(1, 3).
		Render(strings.Join(lines, "\n"))
}

func onOffWord(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func trunc(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func shortAge(d time.Duration) string {
	if d < 10*time.Second {
		return "now"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func shortDur(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh", int(d.Hours()))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func copyToClipboard(text string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("powershell", "-NoProfile", "-Command", "Set-Clipboard -Value $args[0]", text)
	case "darwin":
		cmd = exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
	default:
		cmd = exec.Command("xclip", "-selection", "clipboard")
		cmd.Stdin = strings.NewReader(text)
	}
	_ = cmd.Start()
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
