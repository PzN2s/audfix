package healer

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/reham/audfix/internal/audio"
	"github.com/reham/audfix/internal/detector"
	"github.com/reham/audfix/internal/distro"
)

type Healer struct {
	distro *distro.Distro
	det    *detector.Detector
}

func New(d *distro.Distro, det *detector.Detector) *Healer {
	return &Healer{distro: d, det: det}
}

type ActionResult struct {
	Action  string
	Success bool
	Output  string
}

func (h *Healer) RestartService(name string) ActionResult {
	cmd := h.buildServiceCmd("restart", name)
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  fmt.Sprintf("restart %s", name),
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) StartService(name string) ActionResult {
	cmd := h.buildServiceCmd("start", name)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return ActionResult{
			Action:  fmt.Sprintf("start %s", name),
			Success: true,
			Output:  strings.TrimSpace(string(out)),
		}
	}
	return ActionResult{
		Action:  fmt.Sprintf("start %s", name),
		Success: false,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) StopService(name string) ActionResult {
	cmd := h.buildServiceCmd("stop", name)
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  fmt.Sprintf("stop %s", name),
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) RestartAudioStack() []ActionResult {
	var r []ActionResult
	r = append(r, h.StopService("wireplumber"))
	r = append(r, h.StopService("pipewire-pulse"))
	r = append(r, h.StopService("pipewire"))
	time.Sleep(1 * time.Second)
	r = append(r, h.StartService("pipewire"))
	r = append(r, h.StartService("pipewire-pulse"))
	r = append(r, h.StartService("wireplumber"))
	time.Sleep(2 * time.Second)
	r = append(r, h.ReprobeAlsa())
	r = append(r, h.ResetAlsaState())
	return r
}

func (h *Healer) EnableService(name string) ActionResult {
	cmd := h.buildServiceCmd("enable", name)
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  fmt.Sprintf("enable %s", name),
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) ReloadModule(mod string) ActionResult {
	exec.Command("modprobe", "-r", mod).Run()
	cmd := exec.Command("modprobe", mod)
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  fmt.Sprintf("reload kernel module %s", mod),
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) UnmuteAlsa(name string) ActionResult {
	cmd := exec.Command("amixer", "set", name, "unmute")
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  fmt.Sprintf("unmute ALSA '%s'", name),
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) SetAlsaVolume(name string, pct int) ActionResult {
	cmd := exec.Command("amixer", "set", name, fmt.Sprintf("%d%%", pct))
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  fmt.Sprintf("set %s to %d%%", name, pct),
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func realUserHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	if (home == "/root" || home == "") && os.Getenv("SUDO_USER") != "" {
		h := filepath.Join("/home", os.Getenv("SUDO_USER"))
		if fi, _ := os.Stat(h); fi != nil && fi.IsDir() {
			return h
		}
	}
	return home
}

func (h *Healer) RemoveStaleConfig() ActionResult {
	home := realUserHomeDir()
	if home == "" {
		return ActionResult{
			Action:  "remove stale audio config",
			Success: false,
			Output:  "could not determine home directory",
		}
	}

	var removed []string
	patterns := []string{
		".pulse_cookie",
		".config/pulse/*.pid",
		".config/pulse/*.lock",
		".config/pulse/*.module",
		".config/pulse/client.conf",
		".config/pulse/default.pa",
		".config/pipewire/media-session.d/*",
		".config/wireplumber/*.lp",
	}

	for _, p := range patterns {
		matches, _ := filepath.Glob(filepath.Join(home, p))
		for _, m := range matches {
			if err := os.Remove(m); err == nil {
				removed = append(removed, filepath.Base(m))
			}
		}
	}

	if len(removed) > 0 {
		return ActionResult{
			Action:  "remove stale audio config files",
			Success: true,
			Output:  "removed: " + strings.Join(removed, ", "),
		}
	}
	return ActionResult{
		Action:  "remove stale audio config files",
		Success: true,
		Output:  "no stale files found",
	}
}

func (h *Healer) AddUserToAudioGroup() ActionResult {
	username := os.Getenv("SUDO_USER")
	if username == "" {
		u, err := user.Current()
		if err != nil {
			return ActionResult{
				Action:  "add user to audio group",
				Success: false,
				Output:  err.Error(),
			}
		}
		username = u.Username
	}
	cmd := exec.Command("usermod", "-aG", "audio", username)
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  "add user to 'audio' group",
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) ReprobeAlsa() ActionResult {
	err := exec.Command("udevadm", "trigger", "-s", "sound").Run()
	if err == nil {
		return ActionResult{
			Action:  "re-probe ALSA devices",
			Success: true,
			Output:  "udevadm trigger run for sound subsystem",
		}
	}
	out, err2 := exec.Command("sh", "-c",
		"for d in /sys/bus/pci/drivers/snd_hda_intel/*/reprobe 2>/dev/null; do echo 1 > $d 2>/dev/null; done").CombinedOutput()
	if err2 == nil {
		return ActionResult{
			Action:  "re-probe ALSA devices",
			Success: true,
			Output:  strings.TrimSpace(string(out)),
		}
	}
	return ActionResult{
		Action:  "re-probe ALSA devices",
		Success: false,
		Output:  "no reprobe method available",
	}
}

func (h *Healer) ResetAlsaState() ActionResult {
	cmd := exec.Command("alsactl", "init")
	out, err := cmd.CombinedOutput()
	return ActionResult{
		Action:  "reset ALSA state (alsactl init)",
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func (h *Healer) Heal(s *audio.Status) []ActionResult {
	var r []ActionResult

	for _, issue := range s.Issues {
		for _, rule := range Rules {
			if rule.IssueType == issue.Type {
				actions := rule.Fix(h, s)
				r = append(r, actions...)
				break
			}
		}
	}

	return r
}

func (h *Healer) InstallPackages(packages []string) ActionResult {
	if len(packages) == 0 {
		return ActionResult{Action: "install audio packages", Success: true, Output: "nothing to install"}
	}

	label := strings.Join(packages, " ")
	cmdName, args := pkgInstallCmd(h.distro.PackageManager(), packages)
	if cmdName == "" {
		return ActionResult{
			Action:  "install audio packages",
			Success: false,
			Output:  "unsupported package manager. install manually: " + label,
		}
	}

	out, err := exec.Command(cmdName, args...).CombinedOutput()
	return ActionResult{
		Action:  fmt.Sprintf("install audio packages: %s", label),
		Success: err == nil,
		Output:  strings.TrimSpace(string(out)),
	}
}

func pkgInstallCmd(pm string, pkgs []string) (string, []string) {
	switch pm {
	case "apt":
		return "apt", append([]string{"install", "-y"}, pkgs...)
	case "dnf":
		return "dnf", append([]string{"install", "-y"}, pkgs...)
	case "pacman":
		return "pacman", append([]string{"-S", "--noconfirm"}, pkgs...)
	case "zypper":
		return "zypper", append([]string{"install", "-y"}, pkgs...)
	case "xbps":
		return "xbps-install", append([]string{"-S", "-y"}, pkgs...)
	case "apk":
		return "apk", append([]string{"add"}, pkgs...)
	case "emerge":
		return "emerge", append([]string{"--ask=n"}, pkgs...)
	case "slackpkg":
		return "slackpkg", append([]string{"install"}, pkgs...)
	case "guix":
		return "guix", append([]string{"install"}, pkgs...)
	case "eopkg":
		return "eopkg", append([]string{"install", "-y"}, pkgs...)
	case "nix":
		return "nix-env", append([]string{"-iA"}, mapToNixPkgs(pkgs)...)
	default:
		return "", nil
	}
}

var nixPkgMap = map[string]string{
	"alsa-utils":   "alsa-utils",
	"pipewire":     "pipewire",
	"pipewire-pulse": "pipewire-pulse",
	"wireplumber":  "wireplumber",
	"pulseaudio":   "pulseaudio",
	"sof-firmware": "sof-firmware",
	"alsa-firmware": "alsa-firmware",
	"alsa-tools":   "alsa-tools",
}

func mapToNixPkgs(pkgs []string) []string {
	mapped := make([]string, len(pkgs))
	for i, p := range pkgs {
		if n, ok := nixPkgMap[p]; ok {
			mapped[i] = "nixos." + n
		} else {
			mapped[i] = "nixos." + p
		}
	}
	return mapped
}

func (h *Healer) buildServiceCmd(action, service string) *exec.Cmd {
	switch h.distro.InitSystem {
	case "systemd":
		if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
			return exec.Command("su", "-", sudoUser, "-c",
				fmt.Sprintf("systemctl --user %s %s", action, service))
		}
		return exec.Command("systemctl", "--user", action, service)
	case "openrc":
		return exec.Command("rc-service", service, action)
	case "runit":
		// runit: sv start/stop/restart service
		return exec.Command("sv", action, service)
	case "s6":
		// s6: s6-svc [action] service
		switch action {
		case "restart":
			return exec.Command("s6-svc", "-r", service)
		case "start":
			return exec.Command("s6-svc", "-u", service)
		case "stop":
			return exec.Command("s6-svc", "-d", service)
		case "enable":
			return exec.Command("s6-svc", "-u", service)
		default:
			return exec.Command("s6-svc", "-u", service)
		}
	default:
		return exec.Command("service", service, action)
	}
}

func (h *Healer) FixModuleBlacklist(modules []string) ActionResult {
	dirs := []string{"/etc/modprobe.d", "/lib/modprobe.d"}
	var fixed []string
	for _, mod := range modules {
		pattern := regexp.MustCompile(`^\s*blacklist\s+` + regexp.QuoteMeta(mod))
		for _, dir := range dirs {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".conf") {
					continue
				}
				fp := filepath.Join(dir, e.Name())
				data, err := os.ReadFile(fp)
				if err != nil {
					continue
				}
				lines := strings.Split(string(data), "\n")
				changed := false
				for i, line := range lines {
					if pattern.MatchString(line) {
						lines[i] = "# " + line + " # removed by AudFix"
						changed = true
					}
				}
				if changed {
					os.WriteFile(fp, []byte(strings.Join(lines, "\n")), 0644)
					fixed = append(fixed, mod)
				}
			}
		}
	}
	if len(fixed) > 0 {
		for _, mod := range fixed {
			exec.Command("modprobe", mod).Run()
		}
		return ActionResult{
			Action:  "fix blacklisted audio modules: " + strings.Join(unique(fixed), ", "),
			Success: true,
			Output:  "blacklist entries removed, modules loaded",
		}
	}
	return ActionResult{
		Action:  "fix blacklisted audio modules",
		Success: true,
		Output:  "no blacklist entries to fix",
	}
}

func unique(s []string) []string {
	seen := map[string]bool{}
	r := s[:0]
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			r = append(r, v)
		}
	}
	return r
}

func (h *Healer) StopConflictingServer(s *audio.Status) ActionResult {
	srv := h.det.DetectServer()
	switch srv {
	case audio.PipeWire:
		h.buildServiceCmd("stop", "pulseaudio").Run()
		return ActionResult{
			Action:  "stop conflicting PulseAudio (PipeWire is active)",
			Success: true,
			Output:  "pulseaudio stopped",
		}
	case audio.PulseAudio:
		h.buildServiceCmd("stop", "pipewire").Run()
		h.buildServiceCmd("stop", "pipewire-pulse").Run()
		h.buildServiceCmd("stop", "wireplumber").Run()
		return ActionResult{
			Action:  "stop conflicting PipeWire (PulseAudio is active)",
			Success: true,
			Output:  "pipewire/wireplumber stopped",
		}
	}
	return ActionResult{
		Action:  "stop conflicting audio server",
		Success: true,
		Output:  "no conflict detected",
	}
}

func (h *Healer) InstallFirmware() ActionResult {
	// Determine what firmware packages are appropriate
	pm := h.distro.PackageManager()
	var pkgs []string
	switch pm {
	case "apt":
		pkgs = []string{"sof-firmware", "alsa-firmware", "alsa-tools"}
	case "dnf":
		pkgs = []string{"sof-firmware", "alsa-firmware"}
	case "pacman":
		pkgs = []string{"sof-firmware"}
	case "zypper":
		pkgs = []string{"sof-firmware"}
	case "xbps":
		pkgs = []string{"sof-firmware"}
	case "apk":
		pkgs = []string{"sof-firmware"}
	case "emerge":
		pkgs = []string{"sys-firmware/sof-firmware"}
	default:
		// Try generic package names
		pkgs = []string{"sof-firmware"}
	}

	// Try to install each package individually
	var installed []string
	for _, pkg := range pkgs {
		res := h.InstallPackages([]string{pkg})
		if res.Success {
			installed = append(installed, pkg)
		}
	}

	if len(installed) > 0 {
		return ActionResult{
			Action:  "install audio firmware",
			Success: true,
			Output:  "installed: " + strings.Join(installed, ", "),
		}
	}
	return ActionResult{
		Action:  "install audio firmware",
		Success: false,
		Output:  "could not install firmware packages. try: sudo " + pm + " install sof-firmware",
	}
}
