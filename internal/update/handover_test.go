package update

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// stage puts a downloaded "Hearth" of version v in a new staging folder.
func stage(t *testing.T, v string, tries int) string {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, stagedName), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(dir, versionName), []byte(v+"\n"), 0o644)
	if tries > 0 {
		os.WriteFile(filepath.Join(dir, attemptsName), []byte(strconv.Itoa(tries)), 0o644)
	}
	return dir
}

// runs records what Handover would have run in Hearth's place.
func runs(t *testing.T, version, dir string) (ran string, env []string) {
	t.Helper()
	handover(version, dir, func(argv0 string, _ []string, envv []string) error {
		ran, env = argv0, envv
		return nil
	})
	return ran, env
}

func TestHandoverRunsANewerDownload(t *testing.T) {
	t.Setenv(EnabledEnv, "on")
	dir := stage(t, "v0.3.0", 0)

	ran, env := runs(t, "v0.2.0", dir)
	if ran != filepath.Join(dir, stagedName) {
		t.Fatalf("ran %q", ran)
	}
	if !strings.Contains(strings.Join(env, "\n"), handedOverEnv+"=1") {
		t.Fatal("the new Hearth isn't told it was handed over, so it would hand over again")
	}
	if attempts(dir) != 1 {
		t.Fatalf("attempts = %d, want 1", attempts(dir))
	}
}

func TestHandoverGivesUpOnADownloadThatKeepsFailing(t *testing.T) {
	t.Setenv(EnabledEnv, "on")
	dir := stage(t, "v0.3.0", maxAttempts)
	if ran, _ := runs(t, "v0.2.0", dir); ran != "" {
		t.Fatalf("ran %q after %d failed starts", ran, maxAttempts)
	}
	if v, _ := stagedVersion(dir); v != "v0.3.0" {
		t.Fatal("the failing download should stay, so Settings can say what went wrong")
	}
}

func TestHandoverDiscardsADownloadNoNewerThanTheInstalledHearth(t *testing.T) {
	t.Setenv(EnabledEnv, "on")
	dir := stage(t, "v0.3.0", 0)
	// `make deploy` installed a build made after v0.3.0.
	if ran, _ := runs(t, "v0.3.0-4-gabc1234", dir); ran != "" {
		t.Fatalf("ran the older download %q", ran)
	}
	if _, ok := stagedVersion(dir); ok {
		t.Fatal("the stale download was kept")
	}
}

func TestHandoverOnlyWhenEnabledAndOnlyOnce(t *testing.T) {
	dir := stage(t, "v0.3.0", 0)

	t.Setenv(EnabledEnv, "")
	if ran, _ := runs(t, "v0.2.0", dir); ran != "" {
		t.Fatal("handed over without HEARTH_UPDATES=on")
	}

	t.Setenv(EnabledEnv, "on")
	t.Setenv(handedOverEnv, "1")
	if ran, _ := runs(t, "v0.2.0", dir); ran != "" {
		t.Fatal("a handed-over Hearth handed over again")
	}
}
