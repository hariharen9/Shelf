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
	colElev   = lipgloss.Color("#171715")
	colBorder = lipgloss.Color("#2a2a26")
	colAccent = lipgloss.Color("#ff6a2c")
	colSelBg  = lipgloss.Color("#2a1710")
	colText   = lipgloss.Color("#eceae4")
	colMuted  = lipgloss.Color("#8d8b82")
	colFaint  = lipgloss.Color("#5a5952")
	colGreen  = lipgloss.Color("#46c07f")
	colRed    = lipgloss.Color("#e5484d")
	colAmber  = lipgloss.Color("#e0a23c")
	colBlue   = lipgloss.Color("#3b82f6")
	colPurple = lipgloss.Color("#a855f7")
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
	spark    [28]int
	peak     int64
	qrLines  string
	showHelp bool
	status   string
	eventsCh chan hub.Event
}

func newTUIModel(cfg tuiConfig) tuiModel {
	qrStr := ""
	if q, err := qrcode.New(cfg.shareURL, qrcode.Medium); err == nil {
		qrStr = strings.TrimRight(q.ToSmallString(cfg.invertQR), "\n")
	}
	return tuiModel{
		cfg:      cfg,
		started:  time.Now(),
		width:    100,
		height:   34,
		items:    cfg.store.List(),
		qrLines:  qrStr,
		eventsCh: cfg.hub.SubscribeEvents(),
	}
}

func (m tuiModel) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(),
		waitEventCmd(m.eventsCh),
	)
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
		copy(m.spark[:], m.spark[1:])
		m.spark[len(m.spark)-1] = 0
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
		m.spark[len(m.spark)-1] += 2
		if ev.Size > m.peak {
			m.peak = ev.Size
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
			state := "off"
			if next {
				state = "on"
			}
			m.cfg.hub.Emit(hub.Event{Type: hub.EventSettings, Message: "guests can add: " + state})
			return m, m.setStatus("Guest upload: " + state)
		case "r":
			next := !m.cfg.auth.GuestDelete()
			m.cfg.auth.SetGuestDelete(next)
			state := "off"
			if next {
				state = "on"
			}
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
	if w < 72 {
		w = 72
	}
	innerW := w - 2

	header := m.renderHeader(innerW)
	leftW := 36
	if w < 90 {
		leftW = 32
	}
	rightW := innerW - leftW - 2
	if rightW < 36 {
		rightW = 36
	}

	leftBox := m.renderConnectBox(leftW)
	rightBox := m.renderShelfBox(rightW, lipgloss.Height(leftBox))
	body := lipgloss.JoinHorizontal(lipgloss.Top, leftBox, "  ", rightBox)

	actBox := m.renderActivityBox(innerW)
	footer := m.renderFooter(innerW)

	out := lipgloss.JoinVertical(lipgloss.Left, header, "", body, "", actBox, "", footer)
	if m.showHelp {
		help := m.renderHelp()
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, help, lipgloss.WithWhitespaceBackground(colBg))
	}
	return lipgloss.NewStyle().Padding(0, 1).Render(out)
}

func (m tuiModel) renderHeader(w int) string {
	left := lipgloss.NewStyle().Foreground(colAccent).Bold(true).Render("▌ ") +
		lipgloss.NewStyle().Foreground(colText).Bold(true).Render("Shelf") +
		lipgloss.NewStyle().Foreground(colMuted).Render("  local-network portal")

	up := time.Since(m.started).Truncate(time.Second)
	upStr := fmt.Sprintf("%02d:%02d:%02d", int(up.Hours()), int(up.Minutes())%60, int(up.Seconds())%60)

	used := m.cfg.store.UsedBytes()
	lim := m.cfg.store.Limits()
	meter := renderMeter(used, lim.MaxStorage)
	sizeStr := netutil.HumanSize(used)
	if lim.MaxStorage > 0 {
		sizeStr += " / " + netutil.HumanSize(lim.MaxStorage)
	}

	right := lipgloss.NewStyle().Foreground(colGreen).Render("● live") +
		lipgloss.NewStyle().Foreground(colMuted).Render("   up ") +
		lipgloss.NewStyle().Foreground(colText).Render(upStr) +
		"   " + meter + " " +
		lipgloss.NewStyle().Foreground(colText).Bold(true).Render(sizeStr)

	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		gap = 2
	}
	return left + strings.Repeat(" ", gap) + right
}

func renderMeter(used, max int64) string {
	const slots = 8
	filled := 1
	if used == 0 {
		filled = 0
	} else if max > 0 {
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
	on := lipgloss.NewStyle().Foreground(colAccent).Render(strings.Repeat("■", filled))
	off := lipgloss.NewStyle().Foreground(colFaint).Render(strings.Repeat("□", slots-filled))
	return on + off
}

func titledBox(title, content string, width, minHeight int) string {
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Width(width - 2).
		Padding(0, 1)
	if minHeight > 0 {
		boxStyle = boxStyle.Height(minHeight - 2)
	}
	rendered := boxStyle.Render(content)
	lines := strings.Split(rendered, "\n")
	if len(lines) > 0 {
		t := lipgloss.NewStyle().Foreground(colMuted).Render(" " + title + " ")
		if width > lipgloss.Width(t)+6 {
			prefix := lipgloss.NewStyle().Foreground(colBorder).Render("╭─")
			restCount := width - 2 - lipgloss.Width(t) - 1
			if restCount < 1 {
				restCount = 1
			}
			suffix := lipgloss.NewStyle().Foreground(colBorder).Render(strings.Repeat("─", restCount) + "╮")
			lines[0] = prefix + t + suffix
		}
	}
	return strings.Join(lines, "\n")
}

func (m tuiModel) renderConnectBox(w int) string {
	var b strings.Builder

	if m.qrLines != "" {
		qrBox := lipgloss.NewStyle().
			Align(lipgloss.Center).
			Width(w - 6).
			Render(m.qrLines)
		b.WriteString(qrBox)
		b.WriteString("\n\n")
	}

	kv := func(k, v string, style lipgloss.Style) {
		key := lipgloss.NewStyle().Foreground(colMuted).Width(9).Render(k)
		b.WriteString(key + style.Render(v) + "\n")
	}
	urlStyle := lipgloss.NewStyle().Foreground(colAccent).Underline(true)
	kv("phone", strings.TrimPrefix(m.cfg.shareURL, "http://"), urlStyle)
	kv("this pc", fmt.Sprintf("localhost:%d", m.cfg.port), urlStyle)
	kv("data", m.cfg.dir, lipgloss.NewStyle().Foreground(colText))

	gu := lipgloss.NewStyle().Foreground(colGreen).Render("● on")
	if !m.cfg.auth.GuestUpload() {
		gu = lipgloss.NewStyle().Foreground(colRed).Render("○ off")
	}
	gd := lipgloss.NewStyle().Foreground(colGreen).Render("● on")
	if !m.cfg.auth.GuestDelete() {
		gd = lipgloss.NewStyle().Foreground(colRed).Render("○ off")
	}
	gLine := lipgloss.NewStyle().Foreground(colMuted).Render("add ") + gu +
		lipgloss.NewStyle().Foreground(colMuted).Render(" · rm ") + gd
	b.WriteString(lipgloss.NewStyle().Foreground(colMuted).Width(9).Render("guests") + gLine + "\n")

	pin := m.cfg.auth.PIN()
	if pin == "" {
		kv("pin", "none", lipgloss.NewStyle().Foreground(colAmber))
		warn := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colAmber).
			Foreground(colAmber).
			Padding(0, 1).
			Width(w - 6).
			Render("▲ No PIN set. Anyone on your Wi-Fi can open this.")
		b.WriteString("\n" + warn)
	} else {
		kv("pin", pin, lipgloss.NewStyle().Foreground(colGreen).Bold(true))
	}

	return titledBox("CONNECT", b.String(), w, 0)
}

func (m tuiModel) renderShelfBox(w, targetHeight int) string {
	innerW := w - 6
	if innerW < 30 {
		innerW = 30
	}

	title := fmt.Sprintf("SHELF · %d ITEMS", len(m.items))
	var b strings.Builder

	hdr := fmt.Sprintf("  %-6s %-*s %8s  %-11s %4s",
		"TYPE", maxInt(10, innerW-36), "NAME", "SIZE", "FROM", "AGE")
	b.WriteString(lipgloss.NewStyle().Foreground(colMuted).Render(hdr) + "\n")

	maxRows := 7
	if len(m.items) == 0 {
		b.WriteString("\n" + lipgloss.NewStyle().Foreground(colMuted).Render("  Nothing on the shelf yet. Drop a file or scan the QR code.") + "\n")
	} else {
		start := 0
		if m.cursor >= maxRows {
			start = m.cursor - maxRows + 1
		}
		end := start + maxRows
		if end > len(m.items) {
			end = len(m.items)
		}
		nameW := maxInt(10, innerW-36)
		for i := start; i < end; i++ {
			b.WriteString(m.renderItemRow(m.items[i], nameW, i == m.cursor) + "\n")
		}
	}

	b.WriteString("\n")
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
			trunc(sel.Label(), 24), kindLbl, netutil.HumanSize(sel.Size), sel.From, expStr)
		b.WriteString(lipgloss.NewStyle().Background(colElev).Foreground(colText).Width(innerW).Render(trunc(det, innerW)))
	} else {
		b.WriteString(lipgloss.NewStyle().Background(colElev).Foreground(colMuted).Width(innerW).Render(" No item selected"))
	}

	b.WriteString("\n\n")
	bars := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	var sp strings.Builder
	for _, v := range m.spark {
		idx := v
		if idx >= len(bars) {
			idx = len(bars) - 1
		}
		sp.WriteRune(bars[idx])
	}
	peakStr := "idle"
	if m.peak > 0 {
		peakStr = "largest " + netutil.HumanSize(m.peak)
	}
	leftSp := lipgloss.NewStyle().Foreground(colAccent).Render("↑ ") +
		lipgloss.NewStyle().Foreground(colText).Bold(true).Render(peakStr)
	rightSp := lipgloss.NewStyle().Foreground(colAccent).Render(sp.String())
	spGap := innerW - lipgloss.Width(leftSp) - lipgloss.Width(rightSp)
	if spGap < 1 {
		spGap = 1
	}
	b.WriteString(leftSp + strings.Repeat(" ", spGap) + rightSp)

	return titledBox(title, b.String(), w, targetHeight)
}

func (m tuiModel) renderItemRow(it store.Item, nameW int, selected bool) string {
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
	pill := lipgloss.NewStyle().
		Background(pillBg).
		Foreground(colText).
		Bold(true).
		Width(6).
		Align(lipgloss.Center).
		Render(ext)

	name := it.Label()
	if it.Kind == store.KindNote {
		name = strings.ReplaceAll(strings.TrimSpace(it.Text), "\n", " ")
	}
	badge := ""
	if it.MaxHits > 0 {
		badge = " " + lipgloss.NewStyle().Foreground(colAccent).Render("[burn]")
	} else if it.Expires > 0 {
		if rem := time.Until(time.UnixMilli(it.Expires)); rem > 0 {
			badge = " " + lipgloss.NewStyle().Foreground(colMuted).Render("["+shortDur(rem)+"]")
		}
	}
	availName := nameW - lipgloss.Width(badge)
	if availName < 6 {
		availName = 6
	}
	nameCell := lipgloss.NewStyle().Width(nameW).Render(trunc(name, availName) + badge)

	sizeStr := "-"
	if it.Kind != store.KindNote {
		sizeStr = netutil.HumanSize(it.Size)
	}
	fromStr := trunc(it.From, 11)
	ageStr := shortAge(time.Since(time.UnixMilli(it.Time)))

	prefix := "  "
	if selected {
		prefix = lipgloss.NewStyle().Foreground(colAccent).Render("▸ ")
	}
	line := fmt.Sprintf("%s%s %s %8s  %-11s %4s",
		prefix, pill, nameCell, sizeStr, fromStr, ageStr)

	if selected {
		return lipgloss.NewStyle().Background(colSelBg).Foreground(colText).Render(line)
	}
	return lipgloss.NewStyle().Foreground(colText).Render(line)
}

func (m tuiModel) renderActivityBox(w int) string {
	var b strings.Builder
	if len(m.logs) == 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(colMuted).Render("  Waiting for activity…"))
	} else {
		limit := 5
		if len(m.logs) < limit {
			limit = len(m.logs)
		}
		for i := 0; i < limit; i++ {
			ev := m.logs[i]
			ts := lipgloss.NewStyle().Foreground(colMuted).Render(ev.Time.Format("15:04:05"))
			icon, col, desc := formatEventLine(ev)
			b.WriteString(fmt.Sprintf("%s  %s  %s\n", ts, lipgloss.NewStyle().Foreground(col).Render(icon), desc))
		}
	}
	return titledBox("ACTIVITY", strings.TrimRight(b.String(), "\n"), w, 0)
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
	bar := k("↑↓", "select") + k("c", "copy URL") + k("o", "open") +
		k("a", "add") + k("r", "remove") + k("d", "delete") +
		k("p", "pin") + k("x", "clear") + k("?", "help") + k("q", "quit")

	if m.status != "" {
		return bar + lipgloss.NewStyle().Foreground(colGreen).Bold(true).Render("  "+m.status)
	}
	return bar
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

func trunc(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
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
