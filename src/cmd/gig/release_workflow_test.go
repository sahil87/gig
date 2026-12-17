package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestReleaseWorkflow_UploadsChecksums(t *testing.T) {
	wfPath := filepath.Join("..", "..", "..", ".github", "workflows", "release.yml")
	data, err := os.ReadFile(wfPath)
	if err != nil {
		t.Fatalf("reading release.yml: %v", err)
	}

	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string            `yaml:"name"`
				Uses string            `yaml:"uses"`
				Run  string            `yaml:"run"`
				With map[string]string `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatalf("parsing release.yml: %v", err)
	}

	job, ok := wf.Jobs["release"]
	if !ok {
		t.Fatalf("release.yml missing release job")
	}

	checksumIdx := -1
	releaseIdx := -1
	hasBrewTap := false
	var releaseFiles string

	for i, step := range job.Steps {
		if strings.Contains(step.Run, "sha256sum gig-*.tar.gz > checksums.txt") &&
			strings.Contains(step.Run, "LC_ALL=C") {
			checksumIdx = i
		}
		if strings.HasPrefix(step.Uses, "softprops/action-gh-release@") {
			releaseIdx = i
			releaseFiles = step.With["files"]
		}
		if step.Name == "Update Homebrew tap" {
			hasBrewTap = true
		}
	}

	if checksumIdx < 0 {
		t.Errorf("release.yml missing step generating checksums.txt via `LC_ALL=C sha256sum gig-*.tar.gz > checksums.txt`")
	}
	if releaseIdx < 0 {
		t.Fatalf("release.yml missing softprops/action-gh-release step")
	}
	if checksumIdx >= 0 && checksumIdx > releaseIdx {
		t.Errorf("checksums generation step (%d) must run before Create GitHub Release (%d)", checksumIdx, releaseIdx)
	}
	for _, want := range []string{"dist/*.tar.gz", "dist/checksums.txt"} {
		if !strings.Contains(releaseFiles, want) {
			t.Errorf("Create GitHub Release files %q missing %q", releaseFiles, want)
		}
	}
	if hasBrewTap {
		t.Errorf("release.yml must not contain retired Update Homebrew tap step")
	}
	raw := string(data)
	for _, forbidden := range []string{"HOMEBREW_TAP_TOKEN", "render-formula.sh"} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("release.yml must not reference retired %q", forbidden)
		}
	}
}
