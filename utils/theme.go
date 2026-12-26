package utils

import (
	"context"
	"image/color"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
)

const themeCmdTimeout = 300 * time.Millisecond

// Test hooks overridable within package utils.
var (
	getenvFn       = os.Getenv
	runCommandFn   = runCommandWithTimeout
	queryTTYBgFn   = queryTerminalBackgroundColor
)

func runCommandWithTimeout(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), themeCmdTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func isDarkColor(c color.Color) bool {
	if c == nil {
		return true
	}
	r, g, b, _ := c.RGBA()
	// RGBA returns alpha-premultiplied 16-bit values in [0, 0xffff].
	lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 65535.0
	return lum < 0.5
}

func queryTerminalBackgroundColor() (dark bool, ok bool) {
	if term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()) {
		if bg, err := lipgloss.BackgroundColor(os.Stdin, os.Stdout); err == nil && bg != nil {
			return isDarkColor(bg), true
		}
	}

	// Skip opening /dev/tty inside fzf preview subprocesses where fzf owns the
	// controlling terminal input stream.
	if runtime.GOOS == "windows" || getenvFn("FZF_PREVIEW_COLUMNS") != "" {
		return false, false
	}

	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, false
	}
	defer func() { _ = tty.Close() }()

	if !term.IsTerminal(tty.Fd()) {
		return false, false
	}
	if bg, err := lipgloss.BackgroundColor(tty, tty); err == nil && bg != nil {
		return isDarkColor(bg), true
	}
	return false, false
}

// DetectAutoDarkBackground resolves whether the terminal or desktop environment
// prefers a dark background, querying the terminal at most once per process.
var DetectAutoDarkBackground = sync.OnceValue(func() bool {
	if dark, ok := queryTTYBgFn(); ok {
		return dark
	}
	if dark, ok := DetectFallbackDarkBackground(); ok {
		return dark
	}
	return true
})

// DetectFallbackDarkBackground performs non-TTY-invasive detection using
// COLORFGBG, XDG Desktop Portal, and GNOME gsettings.
func DetectFallbackDarkBackground() (dark bool, ok bool) {
	if dark, ok := detectColorFGBG(); ok {
		return dark, true
	}
	if dark, ok := detectPortalColorScheme(); ok {
		return dark, true
	}
	if dark, ok := detectGSettingsColorScheme(); ok {
		return dark, true
	}
	return false, false
}

func detectColorFGBG() (dark bool, ok bool) {
	raw := strings.TrimSpace(getenvFn("COLORFGBG"))
	if raw == "" {
		return false, false
	}
	idx := strings.LastIndex(raw, ";")
	if idx < 0 || idx+1 >= len(raw) {
		return false, false
	}
	bg, err := strconv.Atoi(strings.TrimSpace(raw[idx+1:]))
	if err != nil {
		return false, false
	}
	// Standard ANSI palette: 7 (light gray) and >=8 (bright colors / 256-color light)
	// indicate a light background; 0..6 indicate a dark background.
	return !(bg == 7 || bg >= 8), true
}

func detectPortalColorScheme() (dark bool, ok bool) {
	out, err := runCommandFn(
		"gdbus", "call", "--session",
		"--dest", "org.freedesktop.portal.Desktop",
		"--object-path", "/org/freedesktop/portal/desktop",
		"--method", "org.freedesktop.portal.Settings.ReadOne",
		"org.freedesktop.appearance", "color-scheme",
	)
	if err != nil {
		return false, false
	}
	return parsePortalColorScheme(out)
}

func parsePortalColorScheme(out string) (dark bool, ok bool) {
	// freedesktop appearance spec: 0 = no preference, 1 = prefer dark, 2 = prefer light.
	s := strings.ToLower(strings.TrimSpace(out))
	switch {
	case strings.Contains(s, "uint32 1"):
		return true, true
	case strings.Contains(s, "uint32 2"):
		return false, true
	default:
		return false, false
	}
}

func detectGSettingsColorScheme() (dark bool, ok bool) {
	out, err := runCommandFn(
		"gsettings", "get", "org.gnome.desktop.interface", "color-scheme",
	)
	if err != nil {
		return false, false
	}
	return parseGSettingsColorScheme(out)
}

func parseGSettingsColorScheme(out string) (dark bool, ok bool) {
	val := strings.Trim(strings.TrimSpace(out), "'\"")
	switch strings.ToLower(val) {
	case "prefer-dark":
		return true, true
	case "prefer-light":
		return false, true
	default:
		return false, false
	}
}
