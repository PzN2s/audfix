package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/reham/audfix/internal/audio"
	"github.com/reham/audfix/internal/detector"
	"github.com/reham/audfix/internal/distro"
	"github.com/reham/audfix/internal/healer"
)

var logsPrefix = []string{"DMesg", "PipeWire", "PulseAudio", "WirePlumber"}

// ── Nord palette ───────────────────────────────────────
var (
	nord0  = lipgloss.Color("#2E3440")
	nord3  = lipgloss.Color("#4C566A")
	nord4  = lipgloss.Color("#D8DEE9")
	nord7  = lipgloss.Color("#8FBCBB")
	nord8  = lipgloss.Color("#88C0D0")
	nord9  = lipgloss.Color("#81A1C1")
	nord11 = lipgloss.Color("#BF616A")
	nord13 = lipgloss.Color("#EBCB8B")
	nord14 = lipgloss.Color("#A3BE8C")
)

// ── Styles ─────────────────────────────────────────────
var (
	sectionSty = lipgloss.NewStyle().Bold(true).Foreground(nord8).PaddingLeft(1)
	contentSty = lipgloss.NewStyle().PaddingLeft(2).PaddingRight(2)
	okSty      = lipgloss.NewStyle().Foreground(nord14).Bold(true)
	failSty    = lipgloss.NewStyle().Foreground(nord11).Bold(true)
	warnSty    = lipgloss.NewStyle().Foreground(nord13).Bold(true)
	dimSty     = lipgloss.NewStyle().Foreground(nord3)
	hintSty    = lipgloss.NewStyle().Foreground(nord9).Italic(true)
	keySty     = lipgloss.NewStyle().Foreground(nord8).Bold(true)
	footerSty  = lipgloss.NewStyle().Foreground(nord3).Align(lipgloss.Center)
)

const boxW = 56

// ── State ──────────────────────────────────────────────
type state int

const (
	stDiagnosing state = iota
	stReady
	stHealing
	stDone
)

// ── Model ──────────────────────────────────────────────
type Model struct {
	det     *detector.Detector
	heal    *healer.Healer
	distro  *distro.Distro
	st      state
	status  *audio.Status
	results []healer.ActionResult
	width   int
	height  int
}

func New(det *detector.Detector, heal *healer.Healer, d *distro.Distro) *Model {
	return &Model{det: det, heal: heal, distro: d, st: stDiagnosing, width: 80, height: 24}
}

func (m Model) Init() tea.Cmd { return m.diag }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch x := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = x.Width
		m.height = x.Height
	case tea.KeyMsg:
		switch x.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "h", "H":
			if m.st == stReady {
				m.st = stHealing
				return m, m.healFn
			}
		case "r", "R":
			if m.st == stDone {
				m.st = stDiagnosing
				return m, m.diag
			}
		}
	case diagMsg:
		s := audio.Status(x)
		m.status = &s
		if m.st != stDone {
			m.st = stReady
		}
	case healMsg:
		m.results = []healer.ActionResult(x)
		m.st = stDone
		return m, m.diag
	}
	return m, nil
}

type diagMsg audio.Status

func (m Model) diag() tea.Msg {
	ch := make(chan *audio.Status, 1)
	go func() {
		ch <- m.det.Diagnose()
	}()
	select {
	case s := <-ch:
		if s != nil {
			return diagMsg(*s)
		}
	case <-time.After(30 * time.Second):
	}
	return diagMsg(audio.Status{Issues: []audio.Issue{{Desc: "diagnosis timed out (30s)", Severity: 2}}})
}

type healMsg []healer.ActionResult

func (m Model) healFn() tea.Msg {
	ch := make(chan []healer.ActionResult, 1)
	go func() {
		ch <- m.heal.Heal(m.status)
	}()
	select {
	case r := <-ch:
		return healMsg(r)
	case <-time.After(30 * time.Second):
		return healMsg([]healer.ActionResult{{Action: "heal", Success: false, Output: "timed out"}})
	}
}

// ── View ───────────────────────────────────────────────
func (m Model) View() string {
	var b strings.Builder

	b.WriteString(header(m.distro.Logo(), m.distro.Name))

	// Calculate available lines
	used := strings.Count(b.String(), "\n") + 1 // so far
	avail := m.height - used - 3                // reserve 3 for footer + padding
	if avail < 3 {
		avail = 3
	}

	// Each box section adds ~2 border lines + content
	// Reserve lines per section
	tryAppend := func(s string) string {
		n := strings.Count(s, "\n")
		if n > avail || n <= 0 {
			return ""
		}
		avail -= n
		return s
	}

	switch m.st {
	case stDiagnosing:
		b.WriteString(box("", "Diagnosing audio system..."))
	case stReady:
		b.WriteString(tryAppend(overview(m.status)))
		b.WriteString(tryAppend(sndCards(m.status)))
		b.WriteString(tryAppend(reqPkgs(m.status)))
		b.WriteString(tryAppend(issues(m.status)))
		b.WriteString(tryAppend(logs(m.status)))
	case stHealing:
		b.WriteString(tryAppend(overview(m.status)))
		b.WriteString(tryAppend(issues(m.status)))
		b.WriteString(tryAppend(box("", "Running auto-heal...")))
	case stDone:
		b.WriteString(tryAppend(overview(m.status)))
		b.WriteString(tryAppend(sndCards(m.status)))
		b.WriteString(tryAppend(healResults(m.results)))
		b.WriteString(tryAppend(logs(m.status)))
	}

	// Footer always shown (never truncated)
	switch m.st {
	case stDone:
		b.WriteString(footer(true))
	case stReady, stHealing:
		b.WriteString(footer(false))
	case stDiagnosing:
		b.WriteString(footerSty.Width(boxW).Render(
			"  "+keySty.Render("[Q]")+" Quit") + "\n")
	}

	return centerText(b.String(), m.width)
}

// ── Centering ──────────────────────────────────────────
func centerText(s string, w int) string {
	if w < 1 {
		return s
	}
	lines := strings.Split(s, "\n")
	max := 0
	for _, l := range lines {
		lw := lipgloss.Width(l)
		if lw > max {
			max = lw
		}
	}
	if max >= w {
		return s
	}
	pad := (w - max) / 2
	if pad < 1 {
		return s
	}
	sp := strings.Repeat(" ", pad)
	for i := range lines {
		lines[i] = sp + lines[i]
	}
	return strings.Join(lines, "\n")
}

// ── Render helpers ─────────────────────────────────────
func box(title, body string) string {
	inner := body
	if title != "" {
		inner = sectionSty.Render(title) + "\n" + contentSty.Render(body)
	}
	st := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(nord3).
		Padding(0, 1)
	return st.Width(boxW).Render(inner) + "\n\n"
}

func label(ok bool) string {
	if ok {
		return okSty.Render("OK")
	}
	return failSty.Render("FAIL")
}

func overview(s *audio.Status) string {
	l := []string{
		fmt.Sprintf("  %-14s  %s  %s", "Audio Server:", okSty.Render("●"), s.Server),
		fmt.Sprintf("  %-14s  %s", "ALSA:", label(s.AlsaOk)),
		fmt.Sprintf("  %-14s  %s", "Server:", label(s.ServerOk)),
		fmt.Sprintf("  %-14s  %s", "Kernel Modules:", label(s.KernelOk)),
		fmt.Sprintf("  %-14s  %s", "User Group:", label(s.UserOk)),
		fmt.Sprintf("  %-14s  %s", "Config:", label(s.ConfigOk)),
		fmt.Sprintf("  %-14s  %s", "Audio Sink:", label(s.HasSink)),
		fmt.Sprintf("  %-14s  %s", "Firmware:", label(s.FirmwareOk)),
	}
	if s.ServerConflict != "" {
		l = append(l, "  "+warnSty.Render("!  Server conflict detected"))
	}
	if len(s.BlacklistedModules) > 0 {
		l = append(l, "  "+failSty.Render("✗  Blacklisted: "+strings.Join(s.BlacklistedModules, ",")))
	}
	return box("System Status", strings.Join(l, "\n"))
}

func sndCards(s *audio.Status) string {
	if len(s.SoundCards) == 0 {
		return box("Sound Cards", dimSty.Render("none detected"))
	}
	var l []string
	for _, c := range s.SoundCards {
		l = append(l, fmt.Sprintf("  %s  %s  %s", okSty.Render("●"), c.Name, dimSty.Render("["+c.Driver+"]")))
	}
	return box(fmt.Sprintf("Sound Cards (%d)", len(s.SoundCards)), strings.Join(l, "\n"))
}

func reqPkgs(s *audio.Status) string {
	if len(s.MissingPackages) == 0 {
		return ""
	}
	var l []string
	for _, p := range s.MissingPackages {
		l = append(l, "  "+warnSty.Render("!")+"  "+p)
	}
	l = append(l, "  "+hintSty.Render("press H to auto-install"))
	return box("Required Packages", strings.Join(l, "\n"))
}

func issues(s *audio.Status) string {
	if len(s.Issues) == 0 {
		return box("Issues", okSty.Render("No issues detected"))
	}
	var l []string
	for _, v := range s.Issues {
		ic := dimSty.Render("i")
		switch v.Severity {
		case 2:
			ic = failSty.Render("✗")
		case 1:
			ic = warnSty.Render("!")
		}
		l = append(l, fmt.Sprintf("  %s  %s", ic, v.Desc))
	}
	return box(fmt.Sprintf("Issues (%d)", len(s.Issues)), strings.Join(l, "\n"))
}

func logs(s *audio.Status) string {
	if len(s.Logs) == 0 {
		return ""
	}
	var l []string
	for i, lg := range s.Logs {
		if i < len(logsPrefix) {
			l = append(l, "  "+dimSty.Render(logsPrefix[i]+":"))
		}
		ll := strings.Split(lg, "\n")
		for j, e := range ll {
			if j >= 3 {
				l = append(l, "  "+dimSty.Render("  ..."))
				break
			}
			if len(e) > 46 {
				e = e[:46] + "..."
			}
			l = append(l, "  "+dimSty.Render("  "+e))
		}
	}
	if len(l) == 0 {
		return ""
	}
	inner := sectionSty.Render("Recent Logs") + "\n" +
		lipgloss.NewStyle().PaddingLeft(1).Render(strings.Join(l, "\n"))
	st := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(nord3).Padding(0, 1)
	return st.Width(boxW).Render(inner) + "\n\n"
}

func healResults(r []healer.ActionResult) string {
	var okL, noL []string
	for _, v := range r {
		if v.Success {
			okL = append(okL, "  "+okSty.Render("✓")+"  "+v.Action)
		} else {
			noL = append(noL, "  "+failSty.Render("✗")+"  "+v.Action)
		}
	}
	all := append(okL, noL...)
	sum := ""
	if len(noL) == 0 {
		sum = "\n" + contentSty.Render(okSty.Render("All systems healed successfully."))
	} else {
		sum = "\n" + contentSty.Render(warnSty.Render("Some actions failed. Try with sudo."))
	}
	return box("Healing Results", strings.Join(all, "\n")+sum)
}

func header(icon, name string) string {
	iconLine := lipgloss.NewStyle().
		Foreground(nord7).
		Bold(true).
		Render(icon)
	nameLine := lipgloss.NewStyle().
		Foreground(nord4).
		Bold(true).
		Render(name)
	inner := strings.Join([]string{
		iconLine + " " + nameLine,
		"AudFix",
		"DEV:Reham",
	}, "\n")
	st := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(nord8).
		Padding(0, 4).
		Width(boxW).
		Align(lipgloss.Center)
	return st.Render(inner) + "\n\n"
}

func footer(done bool) string {
	if done {
		return footerSty.Width(boxW).Render(
			"  "+keySty.Render("[R]")+" Re-diagnose  "+keySty.Render("[Q]")+" Quit") + "\n"
	}
	return footerSty.Width(boxW).Render(
		"  "+keySty.Render("[H]")+" Auto-heal  "+keySty.Render("[Q]")+" Quit") + "\n"
}
