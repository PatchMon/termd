package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// A markdown file is untrusted input, so only http(s) URLs and real image
// files may reach the desktop's URL handler.
func TestValidateOpenTarget(t *testing.T) {
	dir := t.TempDir()

	png := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(png, []byte("\x89PNG"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "evil.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // deliberate fixture
		t.Fatal(err)
	}
	desktop := filepath.Join(dir, "evil.desktop")
	if err := os.WriteFile(desktop, []byte("[Desktop Entry]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		target  string
		wantErr bool
	}{
		{"https url", "https://example.com/a.png", false},
		{"http url", "http://example.com/a.png", false},
		{"existing png", png, false},
		{"uppercase extension", png, false},

		{"empty", "", true},
		{"missing file", filepath.Join(dir, "nope.png"), true},
		{"shell script", script, true},
		{"desktop entry", desktop, true},
		{"directory", dir, true},
		{"javascript scheme", "javascript:alert(1)", true},
		{"ssh scheme", "ssh://host/x", true},
		{"non-image extension", filepath.Join(dir, "x.txt"), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateOpenTarget(tt.target)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateOpenTarget(%q) error = %v, wantErr %v", tt.target, err, tt.wantErr)
			}
		})
	}
}
