package detector

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/reham/audfix/internal/audio"
)

type Detector struct {
	DistroID     string
	firmwareOk   bool
	firmwareOnce sync.Once
}

func New(distroID string) *Detector {
	return &Detector{DistroID: distroID}
}

func (d *Detector) DetectServer() audio.ServerType {
	// Check running services first, then fall back to binary existence.
	// This ensures fixDeadServer targets the actually running server,
	// not merely the installed one.
	if d.CheckService("pipewire").Active || d.CheckService("wireplumber").Active {
		return audio.PipeWire
	}
	if d.CheckService("pulseaudio").Active {
		return audio.PulseAudio
	}
	if cmdExists("pipewire") {
		return audio.PipeWire
	}
	if cmdExists("pulseaudio") {
		return audio.PulseAudio
	}
	if cmdExists("aplay") {
		return audio.ALSAOnly
	}
	return audio.None
}

func (d *Detector) CheckALSA() bool {
	cmd := exec.Command("aplay", "-l")
	return cmd.Run() == nil
}

func (d *Detector) CheckKernelModules() []audio.ModuleInfo {
	out, err := exec.Command("lsmod").Output()
	if err != nil {
		return nil
	}
	lsmod := string(out)

	var modules []audio.ModuleInfo
	for _, mod := range audio.RequiredModules {
		loaded := strings.Contains(lsmod, string(mod))
		modules = append(modules, audio.ModuleInfo{
			Name:   string(mod),
			Loaded: loaded,
		})
	}
	return modules
}

func (d *Detector) CheckService(name string) audio.ServiceInfo {
	if _, err := exec.LookPath("systemctl"); err == nil {
		userServices := map[string]bool{
			"pipewire": true, "pipewire-pulse": true,
			"wireplumber": true, "pulseaudio": true,
		}
		cmd := exec.Command("systemctl", "is-active", name)
		if userServices[name] {
			cmd = exec.Command("sh", "-c", userSystemctlCmd("is-active", name))
		}
		out, _ := cmd.Output()
		status := strings.TrimSpace(string(out))
		return audio.ServiceInfo{
			Name:   name,
			Active: status == "active",
			Status: status,
		}
	}
	cmd := exec.Command("service", name, "status")
	out, _ := cmd.CombinedOutput()
	status := strings.TrimSpace(string(out))
	return audio.ServiceInfo{
		Name:   name,
		Active: strings.Contains(strings.ToLower(status), "running"),
		Status: status,
	}
}

func userSystemctlCmd(action, service string) string {
	if u := os.Getenv("SUDO_USER"); u != "" {
		return fmt.Sprintf("su - '%s' -c 'systemctl --user %s %s'", u, action, service)
	}
	return fmt.Sprintf("systemctl --user %s %s", action, service)
}

func (d *Detector) CheckALSAMixers() []audio.AlsaMixer {
	cmd := exec.Command("amixer")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseAmixer(string(out))
}

func parseAmixer(out string) []audio.AlsaMixer {
	var mixers []audio.AlsaMixer
	lines := strings.Split(out, "\n")
	var current audio.AlsaMixer

	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "Simple mixer control") {
			if current.Name != "" {
				mixers = append(mixers, current)
			}
			parts := strings.SplitN(line, "'", 3)
			if len(parts) >= 2 {
				current = audio.AlsaMixer{Name: parts[1]}
			} else {
				current = audio.AlsaMixer{}
			}
			continue
		}

		if strings.Contains(line, "Mono:") || strings.Contains(line, "Front Left:") {
			current.HasVolume = true
			if strings.Contains(line, "[off]") {
				current.Muted = true
			}
			if strings.Contains(line, "[on]") {
				current.Muted = false
			}
			// Parse volume percentage
			if idx := strings.Index(line, "["); idx != -1 {
				if pctIdx := strings.Index(line[idx:], "%"); pctIdx != -1 {
					pctStr := strings.TrimSpace(line[idx+1 : idx+pctIdx])
					if pct, err := strconv.Atoi(pctStr); err == nil {
						current.VolumePct = pct
					}
				}
			}
		}
	}
	if current.Name != "" {
		mixers = append(mixers, current)
	}
	return mixers
}

func (d *Detector) CheckUserInAudioGroup() bool {
	username := os.Getenv("SUDO_USER")
	if username == "" {
		u, err := user.Current()
		if err != nil {
			return false
		}
		username = u.Username
	}
	cmd := exec.Command("groups", username)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "audio")
}

func (d *Detector) CheckActiveSink() bool {
	if cmdExists("pactl") {
		cmd := exec.Command("pactl", "info")
		out, _ := cmd.Output()
		return strings.Contains(string(out), "Default Sink:")
	}
	if cmdExists("pacmd") {
		cmd := exec.Command("pacmd", "list-sinks")
		out, _ := cmd.Output()
		lines := strings.Split(string(out), "\n")
		for _, line := range lines {
			if strings.Contains(line, "state: RUNNING") || strings.Contains(line, "state: IDLE") {
				return true
			}
		}
		return len(lines) > 5
	}
	// ALSA-only check
	return d.CheckALSA()
}

func realUserHome() string {
	if home := os.Getenv("HOME"); home != "" && home != "/root" {
		return home
	}
	if u := os.Getenv("SUDO_USER"); u != "" {
		h := filepath.Join("/home", u)
		if fi, _ := os.Stat(h); fi != nil && fi.IsDir() {
			return h
		}
	}
	h, _ := os.UserHomeDir()
	return h
}

func (d *Detector) CheckStaleConfig() bool {
	home := realUserHome()
	if home == "" {
		return false
	}
	stale := []string{
		".pulse_cookie",
		".config/pulse/*.pid",
		".config/pulse/*.lock",
		".config/pulse/*.module",
	}
	for _, s := range stale {
		matches, err := filepath.Glob(filepath.Join(home, s))
		if err == nil && len(matches) > 0 {
			return true
		}
	}
	return false
}

func (d *Detector) CheckAlsaCards() bool {
	cmd := exec.Command("cat", "/proc/asound/cards")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "[")
}

func (d *Detector) CheckSoundCards() []audio.SoundCard {
	out, err := exec.Command("cat", "/proc/asound/cards").Output()
	if err != nil {
		return nil
	}
	return parseSoundCards(string(out))
}

func parseSoundCards(out string) []audio.SoundCard {
	var cards []audio.SoundCard
	lines := strings.Split(out, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Example: 0 [PCH]: HDA-Intel - HDA Intel PCH
		if !strings.Contains(line, "[") || !strings.Contains(line, "]:") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		id, _ := strconv.Atoi(strings.TrimRight(parts[0], " "))
		card := audio.SoundCard{ID: id}

		// Card name between [ and ]
		if si := strings.Index(line, "["); si != -1 {
			if ei := strings.Index(line[si:], "]"); ei != -1 {
				card.Name = strings.TrimSpace(line[si+1 : si+ei])
			}
		}

		// Driver is after "]: " and before " - "
		if di := strings.Index(line, "]: "); di != -1 {
			rest := line[di+3:]
			if sep := strings.Index(rest, " - "); sep != -1 {
				card.Driver = strings.TrimSpace(rest[:sep])
				card.Chip = strings.TrimSpace(rest[sep+3:])
			} else {
				card.Driver = strings.TrimSpace(rest)
			}
		}

		cards = append(cards, card)
	}
	return cards
}

func (d *Detector) CheckMissingPackages(distroID string) []string {
	type pkgInfo struct {
		cmd  string
		pkgs []string
	}
	var targets []pkgInfo

	switch distroID {
	case "ubuntu", "debian", "pop", "linuxmint", "kali", "deepin", "zorin", "elementary":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse", "wireplumber"}},
			{"pulseaudio", []string{"pulseaudio", "pulseaudio-utils"}},
			{"pactl", []string{"pulseaudio-utils"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware", "alsa-firmware"}})
		}
	case "fedora", "rhel", "centos", "rocky", "almalinux", "amzn", "oracle":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse", "wireplumber"}},
			{"pulseaudio", []string{"pulseaudio", "pulseaudio-utils"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
		if h := d.detectHwFirmware(); h != "" {
			targets = append(targets, pkgInfo{"", []string{h}})
		}
	case "arch", "manjaro", "endeavouros", "artix", "arcolinux", "garuda":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse", "wireplumber"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
	case "opensuse", "suse", "opensuse-tumbleweed", "opensuse-leap":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse", "wireplumber"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
	case "nixos":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse", "wireplumber"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
	case "alpine":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
	case "gentoo":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"media-video/wireplumber", "media-sound/pipewire"}},
			{"pulseaudio", []string{"media-sound/pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sys-firmware/sof-firmware"}})
		}
	case "slackware":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
	case "void":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse", "wireplumber"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
	case "solus":
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"amixer", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire", "pipewire-pulse", "wireplumber"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
	default:
		targets = []pkgInfo{
			{"aplay", []string{"alsa-utils"}},
			{"pipewire", []string{"pipewire"}},
			{"pulseaudio", []string{"pulseaudio"}},
		}
		if !d.CheckFirmware() {
			targets = append(targets, pkgInfo{"", []string{"sof-firmware"}})
		}
	}

	// If PipeWire is already installed, skip PulseAudio-only targets
	hasPW := cmdExists("pipewire")
	var filtered []pkgInfo
	for _, t := range targets {
		if hasPW && t.cmd == "pulseaudio" {
			continue
		}
		filtered = append(filtered, t)
	}

	var missing []string
	seen := map[string]bool{}
	for _, t := range filtered {
		if t.cmd != "" && !cmdExists(t.cmd) {
			for _, p := range t.pkgs {
				if !seen[p] {
					missing = append(missing, p)
					seen[p] = true
				}
			}
		} else if t.cmd == "" {
			for _, p := range t.pkgs {
				if !seen[p] {
					missing = append(missing, p)
					seen[p] = true
				}
			}
		}
	}
	return missing
}

func (d *Detector) detectHwFirmware() string {
	cards := d.CheckSoundCards()
	for _, c := range cards {
		switch {
		case strings.Contains(c.Driver, "hda_intel"):
			if !cmdExists("hda-verb") {
				return "alsa-tools"
			}
		case strings.Contains(c.Driver, "usb_audio"):
			return ""
		case strings.Contains(c.Driver, "soc_sst") || strings.Contains(c.Driver, "soc_skl"):
			return "sof-firmware"
		case strings.Contains(c.Name, "NVIDIA") || strings.Contains(c.Name, "nvidia"):
			return "nvidia-driver"
		}
	}
	return ""
}

func (d *Detector) FetchLogs() []string {
	var logs []string
	cmds := []string{
		"dmesg | grep -iE 'snd|audio|sound|alsa|pipewire|pulse' | tail -10",
		"journalctl -u pipewire -n 5 --no-pager 2>/dev/null | tail -5",
		"journalctl -u pulseaudio -n 5 --no-pager 2>/dev/null | tail -5",
		"journalctl -u wireplumber -n 5 --no-pager 2>/dev/null | tail -5",
	}
	for _, c := range cmds {
		cmd := exec.Command("sh", "-c", c)
		out, err := cmd.Output()
		if err == nil && strings.TrimSpace(string(out)) != "" {
			logs = append(logs, strings.TrimSpace(string(out)))
		}
	}
	return logs
}

func (d *Detector) Diagnose() *audio.Status {
	srv := d.DetectServer()
	modules := d.CheckKernelModules()
	services := d.checkServices(srv)
	mixers := d.CheckALSAMixers()
	logs := d.FetchLogs()
	soundCards := d.CheckSoundCards()

	alsaOK := d.CheckALSA()
	serverOK := d.checkServerHealth(srv)
	kernelOK := d.areModulesLoaded(modules)
	userOK := d.CheckUserInAudioGroup()
	configOK := !d.CheckStaleConfig()
	alsaCardsOK := d.CheckAlsaCards()
	hasSink := d.CheckActiveSink()
	firmwareOK := d.CheckFirmware()
	blacklisted := d.CheckModuleBlacklist()
	serverConflict := d.CheckServerConflict()
	firmwareErrors := d.CheckFirmwareErrors()
	missingPkgs := d.CheckMissingPackages(d.DistroID)

	s := &audio.Status{
		Server:             srv,
		ServerOk:           serverOK,
		KernelOk:           kernelOK,
		UserOk:             userOK,
		ConfigOk:           configOK,
		AlsaOk:             alsaOK && alsaCardsOK,
		HasSink:            hasSink,
		FirmwareOk:         firmwareOK,
		Modules:            modules,
		Services:           services,
		Mixers:             mixers,
		Logs:               logs,
		SoundCards:         soundCards,
		MissingPackages:    missingPkgs,
		BlacklistedModules: blacklisted,
		ServerConflict:     serverConflict,
		FirmwareErrors:     firmwareErrors,
	}

	s.Issues = d.findIssues(s)
	return s
}

func (d *Detector) CheckFirmware() bool {
	d.firmwareOnce.Do(func() {
		d.firmwareOk = d.checkFirmwareImpl()
	})
	return d.firmwareOk
}

func (d *Detector) checkFirmwareImpl() bool {
	firmwarePaths := []string{
		"/lib/firmware/intel/sof",
		"/lib/firmware/intel/sof-ipc",
		"/lib/firmware/ess",
		"/lib/firmware/asihpi",
	}
	for _, p := range firmwarePaths {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			// Check if directory has files
			f, _ := os.Open(p)
			if f != nil {
				names, _ := f.Readdirnames(2)
				f.Close()
				if len(names) > 0 {
					return true
				}
			}
		}
	}
	// Also check for package-level firmware files
	if _, err := os.Stat("/lib/firmware/sof-v2.0.elf"); err == nil {
		return true
	}
	return false
}

func (d *Detector) CheckModuleBlacklist() []string {
	confDir := "/etc/modprobe.d"
	f, err := os.Open(confDir)
	if err != nil {
		return nil
	}
	defer f.Close()

	entries, _ := f.Readdirnames(0)
	var blacklisted []string

	for _, name := range entries {
		data, err := os.ReadFile(confDir + "/" + name)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "blacklist") {
				mod := strings.TrimSpace(strings.TrimPrefix(line, "blacklist"))
				if strings.HasPrefix(mod, "snd") {
					blacklisted = append(blacklisted, mod)
				}
			}
		}
	}
	return blacklisted
}

func (d *Detector) CheckServerConflict() string {
	hasPW := cmdExists("pipewire")
	hasPA := cmdExists("pulseaudio")

	if hasPW && hasPA {
		// Check if both are actually running
		pwOK := d.CheckService("pipewire").Active || d.CheckService("pipewire-pulse").Active
		paOK := d.CheckService("pulseaudio").Active
		if pwOK && paOK {
			return "both PipeWire and PulseAudio appear to be active"
		}
	}
	return ""
}

func (d *Detector) CheckFirmwareErrors() []string {
	cmd := exec.Command("sh", "-c",
		"dmesg 2>/dev/null | grep -iE 'sof.*(error|fail|warn)|firmware.*(error|fail)|snd.*firmware.*(fail|error)' | tail -10")
	out, _ := cmd.Output()
	if len(out) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 3 {
		lines = lines[:3]
	}
	return lines
}

func (d *Detector) findIssues(s *audio.Status) []audio.Issue {
	var issues []audio.Issue

	if !s.ServerOk {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueServerDead,
			Desc:     s.Server.String() + " is not running",
			Severity: 2,
		})
	}

	if !s.KernelOk {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueModuleMissing,
			Desc:     "required kernel audio modules not loaded",
			Severity: 2,
		})
	}

	if !s.AlsaOk {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueAlsaNoCard,
			Desc:     "no ALSA sound card detected",
			Severity: 2,
		})
	}

	for _, m := range s.Mixers {
		if m.Muted {
			issues = append(issues, audio.Issue{
				Type:     audio.IssueAlsaMuted,
				Desc:     m.Name + " is muted",
				Severity: 1,
			})
		}
	}

	if !s.UserOk {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueUserNotInGroup,
			Desc:     "user not in 'audio' group",
			Severity: 1,
		})
	}

	if !s.ConfigOk {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueStaleConfig,
			Desc:     "stale PulseAudio/PipeWire config files detected",
			Severity: 0,
		})
	}

	if !s.HasSink {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueNoSink,
			Desc:     "no active audio output device",
			Severity: 1,
		})
	}

	if !s.FirmwareOk {
		needsFW := len(s.SoundCards) == 0 // no cards at all
		fwType := "audio firmware"
		for _, c := range s.SoundCards {
			switch {
			case strings.Contains(c.Driver, "soc_sst") || strings.Contains(c.Driver, "soc_skl") ||
				strings.Contains(c.Driver, "soc_hda") || strings.Contains(c.Driver, "sof"):
				needsFW = true
				fwType = "SOF (Sound Open Firmware) for Intel/AMD"
			}
		}
		if needsFW && (s.Server == audio.PipeWire || s.Server == audio.PulseAudio) {
			issues = append(issues, audio.Issue{
				Type:     audio.IssueFirmwareMissing,
				Desc:     "missing " + fwType + " (no sound output possible)",
				Severity: 2,
			})
		}
	}

	if len(s.BlacklistedModules) > 0 {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueModuleBlacklisted,
			Desc:     "audio modules blacklisted in /etc/modprobe.d/: " + strings.Join(s.BlacklistedModules, ", "),
			Severity: 2,
		})
	}

	if s.ServerConflict != "" {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueServerConflict,
			Desc:     s.ServerConflict + " (may cause audio issues)",
			Severity: 1,
		})
	}

	if len(s.FirmwareErrors) > 0 {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueFirmwareError,
			Desc:     "firmware reported errors: " + s.FirmwareErrors[0],
			Severity: 1,
		})
	}

	if len(s.MissingPackages) > 0 {
		issues = append(issues, audio.Issue{
			Type:     audio.IssueMissingPackages,
			Desc:     "missing audio packages: " + strings.Join(s.MissingPackages, ", "),
			Severity: 2,
		})
	}

	return issues
}

func (d *Detector) checkServerHealth(srv audio.ServerType) bool {
	switch srv {
	case audio.PipeWire:
		return d.CheckService("pipewire").Active ||
			d.CheckService("pipewire-pulse").Active
	case audio.PulseAudio:
		return d.CheckService("pulseaudio").Active
	case audio.ALSAOnly:
		return true
	}
	return false
}

func (d *Detector) areModulesLoaded(modules []audio.ModuleInfo) bool {
	for _, m := range modules {
		if !m.Loaded {
			return false
		}
	}
	return true
}

func (d *Detector) checkServices(srv audio.ServerType) []audio.ServiceInfo {
	services := []string{"alsa-restore", "alsa-state"}
	switch srv {
	case audio.PipeWire:
		services = append(services, "pipewire", "pipewire-pulse", "wireplumber")
	case audio.PulseAudio:
		services = append(services, "pulseaudio")
	}
	var infos []audio.ServiceInfo
	for _, s := range services {
		infos = append(infos, d.CheckService(s))
	}
	return infos
}

func cmdExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
