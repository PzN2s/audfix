package distro

import (
	"bufio"
	"os"
	"strings"
)

var logos = map[string]string{
	"nixos":                  "",
	"ubuntu":                 "",
	"linuxmint":              "",
	"pop":                    "",
	"debian":                 "",
	"raspbian":               "",
	"fedora":                 "",
	"centos":                 "",
	"rocky":                  "",
	"almalinux":              "",
	"arch":                   "",
	"archarm":                "",
	"manjaro":                "",
	"endeavouros":            "",
	"cachyos":                "",
	"opensuse":               "",
	"opensuse-leap":          "",
	"opensuse-tumbleweed":    "",
	"suse":                   "",
	"void":                   "",
	"gentoo":                 "",
	"alpine":                 "",
	"elementary":             "",
	"solus":                  "",
	"deepin":                 "",
}

var defaultLogo = ""

func (d *Distro) Logo() string {
	if logo, ok := logos[d.ID]; ok {
		return logo
	}
	for _, like := range readIDLike() {
		if logo, ok := logos[like]; ok {
			return logo
		}
	}
	return defaultLogo
}

func readIDLike() []string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return nil
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "ID_LIKE=") {
			val := strings.Trim(strings.TrimPrefix(line, "ID_LIKE="), "\"")
			return strings.Fields(val)
		}
	}
	return nil
}
