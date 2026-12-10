package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
)

// AssetName is the release file built for this machine, e.g.
// "hearth-linux-arm64" on the Pi. `make release` uploads it with that name.
func AssetName() string { return "hearth-" + runtime.GOOS + "-" + runtime.GOARCH }

// sumsName is the release file listing every asset's SHA-256, in
// `sha256sum` format.
const sumsName = "SHA256SUMS"

// latest is what Hearth needs from GitHub's "latest release".
type latest struct {
	Version  string // the tag, e.g. "v0.3.0"
	NotesURL string // the release's page on GitHub
	binary   string // download URL of AssetName()
	sums     string // download URL of SHA256SUMS
}

// fetchLatest asks GitHub for the repo's newest published release.
// Drafts and pre-releases are never "latest", so they don't reach the wall.
func (m *Module) fetchLatest(ctx context.Context) (latest, error) {
	var body struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	url := m.cfg.API + "/repos/" + m.cfg.Repo + "/releases/latest"
	if err := m.getJSON(ctx, url, &body); err != nil {
		return latest{}, err
	}
	l := latest{Version: body.TagName, NotesURL: body.HTMLURL}
	for _, a := range body.Assets {
		switch a.Name {
		case AssetName():
			l.binary = a.URL
		case sumsName:
			l.sums = a.URL
		}
	}
	if _, ok := parseVersion(l.Version); !ok {
		return latest{}, fmt.Errorf("the latest release's tag %q isn't a version like v1.2.3", l.Version)
	}
	return l, nil
}

func (m *Module) getJSON(ctx context.Context, url string, dst any) error {
	resp, err := m.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst)
}

func (m *Module) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	// GitHub refuses requests without a User-Agent. A generic one: nothing about the family.
	req.Header.Set("User-Agent", "hearth-updater")
	resp, err := m.cfg.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach GitHub: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, errors.New("no releases found (is the repository public, and has `make release` been run?)")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return resp, nil
}

// download saves the release's binary to path and checks it against the
// release's SHA256SUMS. On any problem it removes what it wrote.
func (m *Module) download(ctx context.Context, l latest, path string) (err error) {
	if l.binary == "" || l.sums == "" {
		return fmt.Errorf("release %s has no %s or %s for this machine", l.Version, AssetName(), sumsName)
	}
	want, err := m.expectedSum(ctx, l.sums)
	if err != nil {
		return err
	}

	resp, err := m.get(ctx, l.binary)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path)
		}
	}()
	hash := sha256.New()
	// A Hearth binary is ~15 MB; refuse anything absurd rather than fill the SD card.
	if _, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, 200<<20)); err != nil {
		return fmt.Errorf("download %s: %w", AssetName(), err)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fmt.Errorf("download %s: checksum doesn't match %s (got %s, want %s)", AssetName(), sumsName, got, want)
	}
	return nil
}

// expectedSum finds AssetName()'s line in a SHA256SUMS file.
func (m *Module) expectedSum(ctx context.Context, url string) (string, error) {
	resp, err := m.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	lines := bufio.NewScanner(io.LimitReader(resp.Body, 64<<10))
	for lines.Scan() {
		// "<hex>  <name>", or "<hex> *<name>" for files hashed in binary mode.
		fields := strings.Fields(lines.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == AssetName() {
			return strings.ToLower(fields[0]), nil
		}
	}
	if err := lines.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s doesn't list %s", sumsName, AssetName())
}
