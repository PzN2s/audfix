package distro

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
)

type Distro struct {
	ID         string
	Name       string
	VersionID  string
	Version    string
	InitSystem string
	pm         string
}

func Detect() (*Distro, error) {
	d := &Distro{ID: "unknown", Name: "Linux", InitSystem: detectInitSystem()}

	f, err := os.Open("/etc/os-release")
	if err == nil {
		defer f.Close()
		var idLike string
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "ID=") {
				d.ID = strings.Trim(strings.TrimPrefix(line, "ID="), "\"")
			}
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				d.Name = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
			}
			if strings.HasPrefix(line, "VERSION_ID=") {
				d.VersionID = strings.Trim(strings.TrimPrefix(line, "VERSION_ID="), "\"")
			}
			if strings.HasPrefix(line, "VERSION=") {
				d.Version = strings.Trim(strings.TrimPrefix(line, "VERSION="), "\"")
			}
			if strings.HasPrefix(line, "ID_LIKE=") {
				idLike = strings.Trim(strings.TrimPrefix(line, "ID_LIKE="), "\"")
			}
		}
		if d.Name == "" {
			d.Name = d.ID
		}
		d.pm = pmFromID(d.ID)
		if d.pm == "unknown" && idLike != "" {
			d.pm = pmFromIDLike(idLike)
		}
		if d.pm == "unknown" {
			d.pm = probePM()
		}
	} else {
		d.pm = probePM()
	}

	return d, nil
}

func pmFromID(id string) string {
	switch id {
	case "ubuntu", "debian", "pop", "linuxmint", "kali", "deepin", "zorin", "elementary":
		return "apt"
	case "fedora", "rhel", "centos", "rocky", "almalinux", "amzn", "oracle":
		return "dnf"
	case "arch", "manjaro", "endeavouros", "artix", "arcolinux", "garuda":
		return "pacman"
	case "opensuse", "suse", "opensuse-tumbleweed", "opensuse-leap":
		return "zypper"
	case "solus":
		return "eopkg"
	case "nixos":
		return "nix"
	case "void":
		return "xbps"
	case "alpine":
		return "apk"
	case "gentoo":
		return "emerge"
	case "slackware":
		return "slackpkg"
	case "guix":
		return "guix"
	default:
		return "unknown"
	}
}

func pmFromIDLike(s string) string {
	// ID_LIKE can be space-separated: "debian ubuntu"
	fields := strings.Fields(s)
	for _, v := range fields {
		v = strings.Trim(v, "\"")
		if pm := pmFromID(v); pm != "unknown" {
			return pm
		}
	}
	if len(fields) > 0 {
		return pmFromID(strings.Trim(fields[0], "\""))
	}
	return "unknown"
}

// probePM finds the package manager by looking for its binary on PATH.
func probePM() string {
	checks := []struct {
		bin string
		pm  string
	}{
		{"apt", "apt"},
		{"nala", "apt"},
		{"dnf", "dnf"},
		{"yum", "dnf"},
		{"pacman", "pacman"},
		{"zypper", "zypper"},
		{"xbps-install", "xbps"},
		{"apk", "apk"},
		{"nix-env", "nix"},
		{"emerge", "emerge"},
		{"slackpkg", "slackpkg"},
		{"guix", "guix"},
		{"eopkg", "eopkg"},
	}
	for _, c := range checks {
		if _, err := exec.LookPath(c.bin); err == nil {
			return c.pm
		}
	}
	return "unknown"
}

func detectInitSystem() string {
	if _, err := os.Stat("/run/systemd/system"); err == nil {
		return "systemd"
	}
	if _, err := os.Stat("/sbin/openrc"); err == nil {
		return "openrc"
	}
	if _, err := os.Stat("/sbin/runit"); err == nil {
		return "runit"
	}
	if _, err := exec.LookPath("s6-sv"); err == nil {
		return "s6"
	}
	return "unknown"
}

func (d *Distro) PackageManager() string {
	if d.pm == "" || d.pm == "unknown" {
		d.pm = probePM()
	}
	return d.pm
}

func (d *Distro) ServiceCmd() string {
	switch d.InitSystem {
	case "systemd":
		return "systemctl"
	case "openrc":
		return "rc-service"
	case "runit":
		return "sv"
	case "s6":
		return "s6-svc"
	default:
		// probe for any service command
		for _, cmd := range []string{"systemctl", "service", "rc-service", "sv"} {
			if _, err := exec.LookPath(cmd); err == nil {
				return cmd
			}
		}
		return "service"
	}
}
