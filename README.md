# AudFix

A TUI tool that diagnoses and fixes common Linux audio problems. It checks your sound cards, kernel modules, audio services, ALSA mixers, and user permissions, then offers to fix what it finds.

![screenshot](screenshot.png)

## Features

- Detects your distribution automatically and works on any Linux distro
- Shows your distribution logo at the top
- Checks ALSA sound cards and their drivers
- Verifies required kernel modules are loaded
- Checks audio services (PipeWire, PulseAudio, WirePlumber)
- Looks at ALSA mixer state (muted channels, low volume)
- Detects stale config files from PulseAudio and PipeWire
- Checks if you are in the audio group
- Fetches recent logs from dmesg and journalctl
- Detects blacklisted audio kernel modules and firmware errors from dmesg
- Detects missing SOF/ALSA firmware files
- Detects server conflicts (PipeWire and PulseAudio both running)
- Auto-heal restarts the full audio stack in the correct order, reloads modules, unmutes ALSA, resets audio state, installs missing packages, fixes user permissions, and enables services for permanence across reboots
- Runs re-diagnosis automatically after healing

## Prerequisites

### Build dependencies

You need Go to build the binary from source. If you do not have it yet:

- **Debian / Ubuntu / Pop / Mint / Kali**: `sudo apt install golang-go git make`
- **Fedora / RHEL / CentOS**: `sudo dnf install golang git make`
- **Arch / Manjaro / EndeavourOS**: `sudo pacman -S go git make`
- **openSUSE**: `sudo zypper install go git make`
- **Void**: `sudo xbps-install go git make`
- **Alpine**: `sudo apk add go git make`
- **NixOS / Nix**: `nix-env -iA nixos.go nixos.git nixos.gnused`

Or download Go directly from https://go.dev/dl/ and extract it to /usr/local.

### Runtime dependencies

The tool installs audio packages automatically when you run `sudo audfix` and press H. You do not need to install anything manually. It handles PipeWire, WirePlumber, PulseAudio, ALSA utilities, and firmware packages on every supported distribution.

## Installation

```
git clone https://github.com/PzN2s/audfix.git
cd audfix
make build
sudo make install
```

Or build directly:

```
cd audfix
go build -ldflags="-s -w" -o audfix ./cmd/audfix
```

## Usage

Run diagnostics:

```
./audfix
```

Run with full repair capability:

```
sudo ./audfix
```

### Keybindings

| Key | Action |
|-----|--------|
| H   | Run auto-heal to fix detected issues |
| R   | Re-diagnose after healing completes |
| Q   | Quit |

### Command-line flags

```
audfix --help
audfix --version
```

## How it works

The tool has three stages:

1. **Detection** - Reads /etc/os-release to identify the distro and package manager. It falls back to probing for known package manager binaries if the distro is not in its list. Supports apt, dnf, pacman, zypper, xbps, apk, emerge, slackpkg, and guix.

2. **Diagnosis** - Runs a series of checks against the audio subsystem: sound cards from /proc/asound/cards, kernel modules from lsmod, service status through systemctl or the init system's service command, ALSA mixer state via amixer, stale config files in ~/.config/pulse and ~/.config/pipewire, and user group membership.

3. **Healing** - Executes repairs based on the diagnosis. This includes restarting audio services, reloading kernel modules, unmuting ALSA channels, removing stale config, killing stuck audio processes, adding the user to the audio group, and installing missing audio packages through the distribution's package manager.

## Supported package managers

| Package manager | Distributions |
|---|---|
| apt | Debian, Ubuntu, Pop!_OS, Linux Mint, Kali, Deepin, Zorin, Elementary |
| dnf | Fedora, RHEL, CentOS, Rocky, AlmaLinux, Amazon Linux, Oracle Linux |
| pacman | Arch, Manjaro, EndeavourOS, Artix, ArcoLinux, Garuda |
| zypper | openSUSE Tumbleweed, openSUSE Leap |
| xbps | Void Linux |
| apk | Alpine Linux |
| emerge | Gentoo |
| slackpkg | Slackware |
| guix | Guix System |
| eopkg | Solus |

Distributions not in this list are detected by looking for the package manager binary on the system path, so it should work on anything. NixOS is detected but package installation is not yet supported (the tool works on NixOS for diagnostics, service management, and most fixes).

## Building

```
make build      # production binary
make dev        # debug binary (no stripping)
make install    # build and copy to /usr/local/bin
make strip      # build and strip symbols
make clean      # remove build artifacts
```

## License

MIT
