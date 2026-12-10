package update

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	// EnabledEnv turns updating on. The Pi's systemd unit sets it, because
	// updating means exiting and relying on systemd to start Hearth again:
	// `make dev` or a bare `bin/hearth` would just stop.
	EnabledEnv = "HEARTH_UPDATES"

	// handedOverEnv marks a Hearth started by Handover, so it never hands over again.
	handedOverEnv = "HEARTH_HANDED_OVER"

	// Files in the staging folder (Config.Dir).
	stagedName    = "hearth"   // the downloaded, checked binary
	versionName   = "version"  // its version, e.g. "v0.3.0"
	attemptsName  = "attempts" // starts since it last ran well
	downloadName  = "download" // a download in progress
	maxAttempts   = 3          // then the installed binary stops handing over
	goodAfterSecs = 60         // a handed-over Hearth that runs this long is good
)

// Handover replaces this process with a newer Hearth downloaded into dir,
// if there is one. It's called first thing on start, by the binary that was
// installed (by `make deploy`), which the service may not overwrite: updates
// live in the service's own data folder instead.
//
// If the download keeps failing to start, the installed binary runs itself
// after maxAttempts tries. A binary installed since, that's at least as new,
// wins and the download is discarded.
func Handover(version, dir string) {
	handover(version, dir, syscall.Exec)
}

type execFunc func(argv0 string, argv []string, envv []string) error

func handover(version, dir string, exec execFunc) {
	if os.Getenv(EnabledEnv) != "on" || os.Getenv(handedOverEnv) != "" {
		return
	}
	staged, ok := stagedVersion(dir)
	if !ok {
		return
	}
	if !newer(staged, version) {
		slog.Info("update: the installed Hearth is as new as the download; removing the download", "installed", version, "download", staged)
		removeStaged(dir)
		return
	}
	tries := attempts(dir)
	if tries >= maxAttempts {
		slog.Warn("update: the downloaded Hearth keeps failing to start; running the installed one", "download", staged, "installed", version)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, attemptsName), []byte(strconv.Itoa(tries+1)), 0o644); err != nil {
		// Without the count a broken download could fail forever: don't risk it.
		slog.Error("update: can't count start attempts; running the installed Hearth", "err", err)
		return
	}
	slog.Info("update: starting the downloaded Hearth", "installed", version, "download", staged)
	env := append(os.Environ(), handedOverEnv+"=1")
	if err := exec(filepath.Join(dir, stagedName), os.Args, env); err != nil {
		slog.Error("update: can't start the downloaded Hearth; running the installed one", "err", err)
	}
}

// stagedVersion is the version of the binary waiting in dir, if any.
func stagedVersion(dir string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, versionName))
	if err != nil {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(dir, stagedName)); err != nil {
		return "", false
	}
	return strings.TrimSpace(string(raw)), true
}

// attempts is how many times the staged binary has been started without
// running long enough to be called good.
func attempts(dir string) int {
	raw, err := os.ReadFile(filepath.Join(dir, attemptsName))
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return n
}

func removeStaged(dir string) {
	for _, name := range []string{versionName, stagedName, attemptsName} {
		os.Remove(filepath.Join(dir, name))
	}
}
