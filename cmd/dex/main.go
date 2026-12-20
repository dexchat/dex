package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dexchat/dex/internal/config"
	"github.com/dexchat/dex/internal/irc"
	"github.com/dexchat/dex/internal/notify"
	"github.com/dexchat/dex/internal/ui"
)

// version is set by release builds with -ldflags "-X main.version=...".
var version string

func main() {
	showVersion := flag.Bool("version", false, "print the dex version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(versionString())
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	tui := ui.New(cfg)
	p := tea.NewProgram(tui)

	ircClientManager := irc.NewClientManager(cfg.Servers)
	defer func() {
		reason := tui.QuitReason()
		if reason == "" {
			reason = quitMessage()
		}
		ircClientManager.DisconnectAll(reason)
	}()

	tui.SetManager(ircClientManager)

	// With desktop notifications off, dex never touches D-Bus.
	if cfg.Notifications.Desktop != config.DesktopOff {
		notifier := notify.NewDBus()
		defer notifier.Close()
		tui.SetNotifier(notifier)
	}

	_, err = p.Run()
	// Turn off the light/dark reports that a light/dark theme enabled, or
	// the shell would receive them after dex exits.
	if cfg.UI.SystemTheme != nil {
		_, _ = fmt.Fprint(os.Stdout, ansi.ResetModeLightDark)
	}
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error running app: %v\n", err)
		os.Exit(1)
	}
}

// quitMessage is the reason sent with QUIT when dex exits, as other clients
// do, e.g. "dexchat 1.1.0 - https://dexchat.org".
func quitMessage() string {
	if v := buildVersion(); v != "" {
		return "dexchat " + v + " - https://dexchat.org"
	}
	return "dexchat - https://dexchat.org"
}

// versionString is the output of --version, e.g. "dex 1.1.0", or
// "dex (devel)" for builds without version information.
func versionString() string {
	if v := buildVersion(); v != "" {
		return "dex " + v
	}
	return "dex (devel)"
}

// buildVersion returns the version set at link time, or the module version
// recorded by the Go toolchain, without build metadata such as "+dirty". It
// is empty for builds without either.
func buildVersion() string {
	v := version
	if v == "" {
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
	}
	v, _, _ = strings.Cut(v, "+")
	return strings.TrimPrefix(v, "v")
}
