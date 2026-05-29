package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/reham/audfix/internal/detector"
	"github.com/reham/audfix/internal/distro"
	"github.com/reham/audfix/internal/healer"
	"github.com/reham/audfix/internal/tui"
)

var version = "1.0.0"

func main() {
	showHelp := flag.Bool("help", false, "show help")
	showVersion := flag.Bool("version", false, "show version")
	flag.Parse()

	if *showHelp {
		printHelp()
		return
	}
	if *showVersion {
		fmt.Println("AudFix v" + version)
		return
	}

	if os.Geteuid() != 0 {
		fmt.Println("AudFix v" + version)
		fmt.Println()
		fmt.Println("Some operations need root. Run with sudo for full repair:")
		fmt.Println("  sudo", os.Args[0])
		fmt.Println()
	}

	d, err := distro.Detect()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to detect distribution: %v\n", err)
		os.Exit(1)
	}

	det := detector.New(d.ID)
	heal := healer.New(d, det)

	model := tui.New(det, heal, d)

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Println("AudFix v" + version)
	fmt.Println()
	fmt.Println("Diagnoses and fixes common Linux audio issues.")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  audfix [flags]")
	fmt.Println()
	fmt.Println("Flags:")
	fmt.Println("  --help       Show this help")
	fmt.Println("  --version    Show version")
	fmt.Println()
	fmt.Println("Keybindings (inside the TUI):")
	fmt.Println("  H            Run auto-heal (fix detected issues)")
	fmt.Println("  R            Re-diagnose after healing")
	fmt.Println("  Q / Ctrl+C   Quit")
	fmt.Println()
	fmt.Println("Run with sudo for full repair capabilities:")
	fmt.Println("  sudo audfix")
}
