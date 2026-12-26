// Cyberdeck App Store for Windows - core logic.
// Standard library only. Ed25519 checks use crypto/ed25519, so the Windows build needs no openssl.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed VERSION
var versionFile string

//go:embed data/release-catalog.json
var bundledFeed []byte

//go:embed data/release-catalog.json.sig
var bundledFeedSig []byte

//go:embed data/catalog-signing.pub
var signingPubPEM []byte

//go:embed data/winget-catalog.json
var wingetCatalogRaw []byte

const (
	AppName      = "Cyberdeck App Store for Windows"
	WhyFreeURL   = "https://www.veteranprepper.org/p/why-its-free.html"
	CyberdeckURL = "https://www.veteranprepper.org/p/cyberdeck-os.html"
	MSStoreURL   = "https://apps.microsoft.com/detail/9n83z64j1fp6"
	FeedURL      = "https://github.com/venuspcs/unified-release-system/releases/latest/download/release-catalog.json"
	FeedSigURL   = FeedURL + ".sig"
	FeedSchema   = "unified-release-catalog/1"
	feedMaxBytes = 2 * 1024 * 1024
	maxDownload  = int64(4) * 1024 * 1024 * 1024
)

// Version is the single source of truth: the VERSION file at the project root, copied into src at build time.
func Version() string {
	v := strings.TrimSpace(versionFile)
	if regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(v) {
		return v
	}
	return "0.0.0"
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,80}$`)
var shaRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
var fileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,150}$`)

var downloadHosts = map[string]bool{"github.com": true, "objects.githubusercontent.com": true, "release-assets.githubusercontent.com": true}
var linkHosts = map[string]bool{"github.com": true, "x.ai": true, "grok-bot.directory": true, "www.veteranprepper.org": true,
	"theneighborhood.site": true, "chromewebstore.google.com": true, "addons.mozilla.org": true, "apps.microsoft.com": true}

// ---------- folders ----------

func dataRoot() string {
	if v := os.Getenv("WCAS_HOME"); v != "" {
		return v
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return filepath.Join(v, "CyberdeckAppStoreWindows")
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "CyberdeckAppStoreWindows")
}

func feedCacheDir() string   { return filepath.Join(dataRoot(), "release-feed") }
func downloadDir() string    { return filepath.Join(dataRoot(), "downloads") }
func ledgerPath() string     { return filepath.Join(dataRoot(), "installed.json") }
func settingsPath() string   { return filepath.Join(dataRoot(), "settings.json") }
func firstRunMarker() string { return filepath.Join(dataRoot(), "first-run-done") }

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

type Settings struct {
	Theme string `json:"theme"`
}

func loadSettings() Settings {
	s := Settings{Theme: "system"}
	_ = readJSON(settingsPath(), &s)
	if s.Theme != "system" && s.Theme != "light" && s.Theme != "dark" {
		s.Theme = "system"
	}
	return s
}

func firstRunPending() bool {
	_, err := os.Stat(firstRunMarker())
	return err != nil
}

func markFirstRunDone() {
	_ = os.MkdirAll(dataRoot(), 0o755)
	_ = os.WriteFile(firstRunMarker(), []byte(time.Now().Format(time.RFC3339)+"\n"), 0o644)
}

// ---------- ledger of Cyberdeck apps this store installs ----------

type LedgerEntry struct {
	Version string `json:"version"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	At      string `json:"at"`
}

var ledgerMu sync.Mutex

func loadLedger() map[string]LedgerEntry {
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	m := map[string]LedgerEntry{}
	_ = readJSON(ledgerPath(), &m)
	return m
}

func saveLedgerEntry(id string, e *LedgerEntry) error {
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	m := map[string]LedgerEntry{}
	_ = readJSON(ledgerPath(), &m)
	if e == nil {
		delete(m, id)
	} else {
		m[id] = *e
	}
	return writeJSON(ledgerPath(), m)
}

// ---------- Ed25519 ----------

func publicKey() (ed25519.PublicKey, error) {
	block, _ := pem.Decode(signingPubPEM)
	if block == nil {
		return nil, errors.New("The catalog signing key is not readable.")
	}
	k, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	pk, ok := k.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("The catalog signing key is not an Ed25519 key.")
	}
	return pk, nil
}

func verifySignature(data, sig []byte) bool {
	pk, err := publicKey()
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pk, data, sig)
}

// ---------- Unified Release System feed ----------

type Artifact struct {
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Format   string `json:"format"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
}

type Product struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Type          string         `json:"type"`
	Platforms     []string       `json:"platforms"`
	Version       string         `json:"version"`
	Repo          string         `json:"repo"`
	Homepage      string         `json:"homepage"`
	DownloadURL   string         `json:"download_url"`
	InstallMethod string         `json:"install_method"`
	SHA256        string         `json:"sha256"`
	Artifacts     []Artifact     `json:"artifacts"`
	License       string         `json:"license"`
	Summary       string         `json:"summary"`
	ReleaseURL    string         `json:"release_url"`
	UpdateCheck   map[string]any `json:"update_check"`
}

type Feed struct {
	Schema      string    `json:"schema"`
	GeneratedAt string    `json:"generated_at"`
	Publisher   string    `json:"publisher"`
	Count       int       `json:"count"`
	Products    []Product `json:"products"`
	Source      string    `json:"-"`
}

func safeLink(u string) string {
	if u == "" {
		return ""
	}
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || !linkHosts[strings.ToLower(p.Hostname())] {
		return ""
	}
	return u
}

func trustedDownload(u string) bool {
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "https" && downloadHosts[strings.ToLower(p.Hostname())] && p.User == nil
}

// VerifyFeed checks the detached Ed25519 signature over the exact bytes, then the schema and every link.
func VerifyFeed(raw, sig []byte) (*Feed, error) {
	if !verifySignature(raw, sig) {
		return nil, errors.New("The release feed signature does not match. The store ignores an unsigned or changed feed.")
	}
	var f Feed
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, errors.New("The release feed is not readable.")
	}
	if f.Schema != FeedSchema || f.Products == nil {
		return nil, errors.New("The release feed format is not supported.")
	}
	for _, p := range f.Products {
		if !idRe.MatchString(p.ID) {
			return nil, errors.New("A release feed entry has a bad id.")
		}
		for _, u := range []string{p.DownloadURL, p.Homepage, p.Repo, p.ReleaseURL} {
			if u != "" && safeLink(u) == "" {
				return nil, fmt.Errorf("A release feed entry points to an address the store does not trust.")
			}
		}
		for _, a := range p.Artifacts {
			if !trustedDownload(a.URL) || !shaRe.MatchString(a.SHA256) || !fileRe.MatchString(a.Name) {
				return nil, errors.New("A release feed download is not trusted or has no SHA-256.")
			}
		}
	}
	return &f, nil
}

func generatedAt(f *Feed) time.Time {
	t, err := time.Parse(time.RFC3339, f.GeneratedAt)
	if err != nil {
		return time.Time{}
	}
	return t
}

// LoadFeed returns the newest signed feed among the bundled copy and the downloaded copy.
func LoadFeed() (*Feed, error) {
	var best *Feed
	var bundledErr error
	f, err := VerifyFeed(bundledFeed, bundledFeedSig)
	if err != nil {
		bundledErr = err
	} else {
		f.Source = "bundled"
		best = f
	}
	c := feedCacheDir()
	raw, err1 := os.ReadFile(filepath.Join(c, "release-catalog.json"))
	sig, err2 := os.ReadFile(filepath.Join(c, "release-catalog.json.sig"))
	if err1 == nil && err2 == nil {
		if f, err := VerifyFeed(raw, sig); err == nil {
			if best == nil || generatedAt(f).After(generatedAt(best)) {
				f.Source = "downloaded"
				best = f
			}
		}
	}
	if best == nil {
		if bundledErr != nil {
			return nil, bundledErr
		}
		return nil, errors.New("No signed release feed is available.")
	}
	return best, nil
}

// ---------- HTTPS ----------

// TLSContext requires certificate checks and TLS 1.2 or newer. Go 1.24 and newer offer the
// post-quantum hybrid key exchange X25519MLKEM768 by default.
func TLSContext() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12}
}

func httpClient(allowed map[string]bool) *http.Client {
	return &http.Client{
		Timeout:   60 * time.Second,
		Transport: &http.Transport{TLSClientConfig: TLSContext(), Proxy: http.ProxyFromEnvironment},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("Too many redirects.")
			}
			if req.URL.Scheme != "https" || !allowed[strings.ToLower(req.URL.Hostname())] {
				return errors.New("The download redirects to an address the store does not trust.")
			}
			return nil
		},
	}
}

func fetchSmall(u string, limit int64) ([]byte, error) {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || !downloadHosts[strings.ToLower(p.Hostname())] {
		return nil, errors.New("The release feed address is not trusted.")
	}
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", "CyberdeckAppStoreWindows/"+Version())
	resp, err := httpClient(downloadHosts).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("The server answers %d.", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("The release feed is larger than expected.")
	}
	return b, nil
}

// RefreshFeed downloads the newest signed feed. It keeps the download only when the signature verifies
// and the feed is not older than the one in use. Returns a short status.
func RefreshFeed() string {
	if os.Getenv("WCAS_NO_FEED_REFRESH") == "1" {
		return "off"
	}
	raw, err := fetchSmall(FeedURL, feedMaxBytes)
	if err != nil {
		return "error"
	}
	sig, err := fetchSmall(FeedSigURL, 1024)
	if err != nil {
		return "error"
	}
	f, err := VerifyFeed(raw, sig)
	if err != nil {
		return "bad-signature"
	}
	if cur, err := LoadFeed(); err == nil && generatedAt(f).Before(generatedAt(cur)) {
		return "older"
	}
	c := feedCacheDir()
	if os.MkdirAll(c, 0o755) != nil {
		return "error"
	}
	for name, data := range map[string][]byte{"release-catalog.json": raw, "release-catalog.json.sig": sig} {
		tmp := filepath.Join(c, name+".tmp")
		if os.WriteFile(tmp, data, 0o644) != nil || os.Rename(tmp, filepath.Join(c, name)) != nil {
			return "error"
		}
	}
	return "ok"
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type progressFn func(done, total int64)

// DownloadVerified downloads a signed-feed artifact over HTTPS and keeps it only when its SHA-256 matches.
func DownloadVerified(a Artifact, progress progressFn) (string, error) {
	if !trustedDownload(a.URL) {
		return "", errors.New("The download address is not trusted.")
	}
	if !shaRe.MatchString(a.SHA256) || !fileRe.MatchString(a.Name) {
		return "", errors.New("The download has no valid SHA-256 or file name.")
	}
	dl := downloadDir()
	if err := os.MkdirAll(dl, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dl, a.Name)
	if sum, err := sha256File(dest); err == nil && sum == a.SHA256 {
		return dest, nil
	}
	req, _ := http.NewRequest("GET", a.URL, nil)
	req.Header.Set("User-Agent", "CyberdeckAppStoreWindows/"+Version())
	resp, err := httpClient(downloadHosts).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("The download server answers %d.", resp.StatusCode)
	}
	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var total int64
	buf := make([]byte, 256*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > maxDownload || (a.Size > 0 && total > a.Size) {
				out.Close()
				os.Remove(tmp)
				return "", errors.New("The download is larger than the catalog says, so the store stops it.")
			}
			h.Write(buf[:n])
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				os.Remove(tmp)
				return "", err
			}
			if progress != nil {
				progress(total, a.Size)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			os.Remove(tmp)
			return "", rerr
		}
	}
	out.Close()
	if hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
		os.Remove(tmp)
		return "", errors.New("The SHA-256 check fails, so the store deletes the download and installs nothing.")
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// ---------- versions ----------

var numRe = regexp.MustCompile(`\d+`)

func vkey(v string) []int {
	parts := numRe.FindAllString(v, -1)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, ch := range p {
			n = n*10 + int(ch-'0')
			if n > 1_000_000_000 {
				break
			}
		}
		out = append(out, n)
	}
	return out
}

// CompareVersions returns >0 when a is newer than b.
func CompareVersions(a, b string) int {
	ka, kb := vkey(a), vkey(b)
	for i := 0; i < len(ka) || i < len(kb); i++ {
		x, y := 0, 0
		if i < len(ka) {
			x = ka[i]
		}
		if i < len(kb) {
			y = kb[i]
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}
