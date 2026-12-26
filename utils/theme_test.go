package utils

import (
	"errors"
	"image/color"
	"testing"

	"charm.land/glamour/v2/styles"
)

func TestStyleConfigForAuto(t *testing.T) {
	mdLight, err := styleConfigFor("auto", false, false)
	if err != nil {
		t.Fatalf("unexpected error for light markdown: %v", err)
	}
	if got, want := *mdLight.Document.Color, *styles.LightStyleConfig.Document.Color; got != want {
		t.Fatalf("markdown auto light color = %q, want %q", got, want)
	}

	mdDark, err := styleConfigFor("auto", false, true)
	if err != nil {
		t.Fatalf("unexpected error for dark markdown: %v", err)
	}
	if got, want := *mdDark.Document.Color, *styles.DarkStyleConfig.Document.Color; got != want {
		t.Fatalf("markdown auto dark color = %q, want %q", got, want)
	}

	codeLight, err := styleConfigFor("auto", true, false)
	if err != nil {
		t.Fatalf("unexpected error for light code: %v", err)
	}
	if codeLight.CodeBlock.Margin == nil || *codeLight.CodeBlock.Margin != 0 {
		t.Fatalf("expected code block margin 0, got %v", codeLight.CodeBlock.Margin)
	}
	if got, want := *codeLight.Document.Color, *styles.LightStyleConfig.Document.Color; got != want {
		t.Fatalf("code auto light color = %q, want %q", got, want)
	}
}

func TestIsDarkColor(t *testing.T) {
	if isDarkColor(color.RGBA{R: 250, G: 250, B: 250, A: 255}) {
		t.Error("expected near-white to be light")
	}
	if !isDarkColor(color.RGBA{R: 24, G: 24, B: 37, A: 255}) {
		t.Error("expected near-black to be dark")
	}
}

func TestDetectFallbackDarkBackground(t *testing.T) {
	origGetenv := getenvFn
	origRun := runCommandFn
	t.Cleanup(func() {
		getenvFn = origGetenv
		runCommandFn = origRun
	})

	// 1. COLORFGBG takes precedence over portal & gsettings.
	getenvFn = func(k string) string {
		if k == "COLORFGBG" {
			return "0;15"
		}
		return ""
	}
	runCommandFn = func(string, ...string) (string, error) {
		return "prefer-dark", nil
	}
	if dark, ok := DetectFallbackDarkBackground(); !ok || dark {
		t.Fatalf("COLORFGBG=0;15 got (dark=%v, ok=%v), want (false, true)", dark, ok)
	}

	getenvFn = func(string) string { return "" }

	// 2. Portal color-scheme=2 (prefer light) overrides gsettings.
	runCommandFn = func(name string, _ ...string) (string, error) {
		if name == "gdbus" {
			return "(<uint32 2>,)\n", nil
		}
		return "'prefer-dark'\n", nil
	}
	if dark, ok := DetectFallbackDarkBackground(); !ok || dark {
		t.Fatalf("portal uint32 2 got (dark=%v, ok=%v), want (false, true)", dark, ok)
	}

	// 3. Portal returns 0 (no preference), falls back to gsettings.
	runCommandFn = func(name string, _ ...string) (string, error) {
		if name == "gdbus" {
			return "(<uint32 0>,)\n", nil
		}
		return "'prefer-dark'\n", nil
	}
	if dark, ok := DetectFallbackDarkBackground(); !ok || !dark {
		t.Fatalf("gsettings prefer-dark got (dark=%v, ok=%v), want (true, true)", dark, ok)
	}

	// 4. Both portal (0) and gsettings ('default') unset -> ok=false.
	runCommandFn = func(name string, _ ...string) (string, error) {
		if name == "gdbus" {
			return "(<uint32 0>,)\n", nil
		}
		if name == "gsettings" {
			return "'default'\n", nil
		}
		return "", errors.New("unexpected command")
	}
	if dark, ok := DetectFallbackDarkBackground(); ok {
		t.Fatalf("expected ok=false when both portal and gsettings are default, got (dark=%v, ok=%v)", dark, ok)
	}
}
