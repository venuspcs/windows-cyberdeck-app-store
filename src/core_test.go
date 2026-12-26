package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestVersionSingleSource(t *testing.T) {
	root, err := os.ReadFile("../VERSION")
	if err != nil {
		t.Fatal(err)
	}
	src, _ := os.ReadFile("VERSION")
	if strings.TrimSpace(string(root)) != strings.TrimSpace(string(src)) {
		t.Fatalf("src/VERSION %q differs from VERSION %q", src, root)
	}
	if Version() != strings.TrimSpace(string(root)) || Version() != "1.0.0" {
		t.Fatalf("Version() = %q", Version())
	}
}

func TestStaleVersion(t *testing.T) {
	v := Version()
	bad := 0
	filepath.Walk("..", func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && (info.Name() == "dist" || info.Name() == "live" || info.Name() == "shots" || info.Name() == ".linux-web-reference") {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(p) {
		case ".md", ".html", ".txt", ".wxs", ".json", ".go", ".js":
		default:
			if filepath.Base(p) != "VERSION" {
				return nil
			}
		}
		if strings.Contains(p, "release-catalog") || strings.Contains(p, "winget-catalog") {
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, m := range regexp.MustCompile(`(?i)(cyberdeck app store(?: for windows)?|windows cyberdeck app store)[, ]+(?:version )?v?(\d+\.\d+\.\d+)`).FindAllStringSubmatch(string(b), -1) {
			if m[2] != v {
				t.Errorf("stale version %s in %s: %q", m[2], p, m[0])
				bad++
			}
		}
		for _, m := range regexp.MustCompile(`windows-cyberdeck-app-store[-_](\d+\.\d+\.\d+)`).FindAllStringSubmatch(string(b), -1) {
			if m[1] != v {
				t.Errorf("stale version %s in %s: %q", m[1], p, m[0])
				bad++
			}
		}
		return nil
	})
	if bad > 0 {
		t.Fail()
	}
}

func TestBundledFeedSignature(t *testing.T) {
	f, err := VerifyFeed(bundledFeed, bundledFeedSig)
	if err != nil {
		t.Fatal(err)
	}
	if f.Schema != FeedSchema || len(f.Products) != f.Count {
		t.Fatalf("schema %s count %d products %d", f.Schema, f.Count, len(f.Products))
	}
}

func TestTamperedFeedRejected(t *testing.T) {
	bad := append([]byte{}, bundledFeed...)
	bad[len(bad)/2] ^= 0x01
	if _, err := VerifyFeed(bad, bundledFeedSig); err == nil {
		t.Fatal("changed feed passes the signature check")
	}
	if _, err := VerifyFeed(bundledFeed, nil); err == nil {
		t.Fatal("missing signature passes")
	}
	short := bundledFeedSig[:63]
	if _, err := VerifyFeed(bundledFeed, short); err == nil {
		t.Fatal("short signature passes")
	}
	// A feed signed by a different key must fail.
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	other := ed25519.Sign(priv, bundledFeed)
	if _, err := VerifyFeed(bundledFeed, other); err == nil {
		t.Fatal("feed signed by another key passes")
	}
	_ = pem.Encode
}

func TestDownloadedFeedMustBeSigned(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WCAS_HOME", home)
	c := feedCacheDir()
	os.MkdirAll(c, 0o755)
	tampered := append([]byte{}, bundledFeed...)
	tampered = []byte(strings.Replace(string(tampered), `"version": "3.5.0"`, `"version": "9.9.9"`, 1))
	os.WriteFile(filepath.Join(c, "release-catalog.json"), tampered, 0o644)
	os.WriteFile(filepath.Join(c, "release-catalog.json.sig"), bundledFeedSig, 0o644)
	f, err := LoadFeed()
	if err != nil {
		t.Fatal(err)
	}
	if f.Source != "bundled" {
		t.Fatalf("tampered downloaded feed is used: %s", f.Source)
	}
	for _, p := range f.Products {
		if p.Version == "9.9.9" {
			t.Fatal("tampered version shows up")
		}
	}
}

func TestCyberdeckCategoryWindowsOnly(t *testing.T) {
	t.Setenv("WCAS_HOME", t.TempDir())
	f, err := LoadFeed()
	if err != nil {
		t.Fatal(err)
	}
	items := CyberdeckItems(f, "x64")
	seen := map[string]CyberdeckItem{}
	for _, it := range items {
		seen[it.ID] = it
		win := hasPlatform(it.Platforms, "windows") || hasPlatform(it.Platforms, "web") || hasPlatform(it.Platforms, "browser")
		if !win {
			t.Errorf("%s is not a Windows, web or browser release: %v", it.ID, it.Platforms)
		}
		if it.TypeLabel == "" {
			t.Errorf("%s has no type label", it.ID)
		}
		for _, a := range it.Artifacts {
			if a.Platform != "windows" && a.Platform != "browser" {
				t.Errorf("%s offers a non-Windows artifact %s", it.ID, a.Name)
			}
		}
	}
	for _, id := range []string{"cybernas", "linmuse", "cyberdeck-app-store", "the-neighborhood"} {
		if _, ok := seen[id]; ok {
			t.Errorf("Linux/Android-only release %s shows in the Windows Cyberdeck category", id)
		}
	}
	for _, id := range []string{"aime", "rootvault", "cyberdeck-os", "social-media-signature", "bot-homestead-helper", "bot-news-aggregator"} {
		if _, ok := seen[id]; !ok {
			t.Errorf("%s missing from the Cyberdeck category", id)
		}
	}
	if seen["social-media-signature"].TypeLabel != "Browser extension" || seen["bot-homestead-helper"].TypeLabel != "Bot (web)" || seen["aime"].TypeLabel != "Windows software" {
		t.Errorf("labels: %q %q %q", seen["social-media-signature"].TypeLabel, seen["bot-homestead-helper"].TypeLabel, seen["aime"].TypeLabel)
	}
	if a := seen["aime"].Artifacts[0]; a.Format != "msi" || a.Arch != "x64" {
		t.Errorf("AIME picks %s %s, want the x64 MSI", a.Name, a.Format)
	}
	if a := seen["cybershield"].Artifacts[0]; a.Arch != "x64" {
		t.Errorf("CyberShield picks %s", a.Name)
	}
}

func TestWingetCatalog(t *testing.T) {
	c, err := LoadWingetCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Categories) < 8 || len(c.Packages) < 40 {
		t.Fatalf("catalog too small: %d categories, %d packages", len(c.Categories), len(c.Packages))
	}
	cats := map[string]bool{}
	for _, k := range c.Categories {
		cats[k.ID] = true
		if k.ID == "cyberdeck" {
			t.Fatal("winget catalog must not define the Cyberdeck category")
		}
	}
	for _, p := range c.Packages {
		if !cats[p.Category] {
			t.Errorf("%s has unknown category %s", p.ID, p.Category)
		}
		if p.Publisher == "" || p.Summary == "" {
			t.Errorf("%s lacks publisher or summary", p.ID)
		}
	}
}

func TestWingetCommandBuilder(t *testing.T) {
	a, err := BuildWingetArgs("install", "7zip.7zip")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"install", "--id", "7zip.7zip", "--exact", "--source", "winget"}
	for i, w := range want {
		if a[i] != w {
			t.Fatalf("install args %v", a)
		}
	}
	u, _ := BuildWingetArgs("update", "Git.Git")
	if u[0] != "upgrade" || u[2] != "Git.Git" {
		t.Fatalf("update args %v", u)
	}
	r, _ := BuildWingetArgs("uninstall", "Mozilla.Firefox")
	if r[0] != "uninstall" || r[2] != "Mozilla.Firefox" {
		t.Fatalf("uninstall args %v", r)
	}
	for _, bad := range []string{"", "-e", "--id", "a & calc", "a|b", "a;b", "a b", `a"b`, "a'b", "$(calc)", "a>b", "a\nb", "../x", "a..b", "%PATH%", "a^b", strings.Repeat("a", 129), "ü.pkg"} {
		for _, act := range []string{"install", "update", "uninstall"} {
			if got, err := BuildWingetArgs(act, bad); err == nil {
				t.Errorf("%s accepts bad id %q: %v", act, bad, got)
			}
		}
	}
	if _, err := BuildWingetArgs("format-c", "7zip.7zip"); err == nil {
		t.Error("unknown action accepted")
	}
}

func TestWindowsQuoting(t *testing.T) {
	cases := map[string]string{
		"7zip.7zip":     "7zip.7zip",
		"a b":           `"a b"`,
		`a"b`:           `"a\"b"`,
		"c:\\\\dir\\\\": "c:\\\\dir\\\\",
	}
	for in, want := range cases {
		if got := QuoteArgWindows(in); got != want {
			t.Errorf("QuoteArgWindows(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestNoShellInWingetCalls(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		s := string(b)
		for _, bad := range []string{`"cmd"`, "cmd.exe", "powershell", `"sh", "-c"`, "SysProcAttr{CmdLine"} {
			if strings.Contains(strings.ToLower(s), strings.ToLower(bad)) {
				t.Errorf("%s uses %s", f, bad)
			}
		}
	}
	b, _ := os.ReadFile("winget.go")
	if !strings.Contains(string(b), "exec.CommandContext(ctx, exe, args...)") {
		t.Error("winget is not started with an argument array")
	}
}

// Live winget 1.30 on Windows 11 26100 writes CRLF line ends when its output is redirected.
func TestWingetTableParserCRLF(t *testing.T) {
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	rows := ParseWingetTable(crlf(mockList))
	if len(rows) != 5 || rows[0].ID != "7zip.7zip" || rows[2].Available != "1.97.1" {
		t.Fatalf("CRLF list rows %d: %+v", len(rows), rows)
	}
	ups := ParseWingetTable(crlf(mockUpgrade))
	if len(ups) != 2 || ups[0].ID != "Microsoft.VisualStudioCode" || ups[0].Available != "1.97.1" {
		t.Fatalf("CRLF upgrade rows %+v", ups)
	}
	live := crlf("Name                Id                        Version      Available            Source\n" +
		"--------------------------------------------------------------------------------------\n" +
		"Microsoft Teams     Microsoft.Teams           1.0.0.0      26334.1708.5530.6563 winget\n" +
		"Outlook for Windows Microsoft.Outlook         1.0.0.0      1.2026.1201.200      winget\n" +
		"Windows Terminal    Microsoft.WindowsTerminal 1.18.10301.0 1.25.3551.0          winget\n" +
		"3 upgrades available.\n")
	got := ParseWingetTable(live)
	if len(got) != 3 || got[2].ID != "Microsoft.WindowsTerminal" || got[2].Version != "1.18.10301.0" || got[2].Available != "1.25.3551.0" || got[2].Source != "winget" {
		t.Fatalf("live CRLF upgrade rows %+v", got)
	}
}

func TestWingetTableParser(t *testing.T) {
	rows := ParseWingetTable(mockList)
	if len(rows) != 5 {
		t.Fatalf("list rows %d: %+v", len(rows), rows)
	}
	if rows[0].ID != "7zip.7zip" || rows[0].Version != "24.08" || rows[0].Source != "winget" {
		t.Errorf("row0 %+v", rows[0])
	}
	ups := ParseWingetTable(mockUpgrade)
	if len(ups) != 2 || ups[0].Available != "1.97.1" || ups[1].ID != "Git.Git" {
		t.Fatalf("upgrade rows %+v", ups)
	}
	if ParseWingetTable("No installed package found matching input criteria.") != nil {
		t.Error("non-table text parses as rows")
	}
}

func TestUpdatesDiff(t *testing.T) {
	t.Setenv("WCAS_HOME", t.TempDir())
	t.Setenv("WCAS_MOCK_WINGET", "1")
	f, _ := LoadFeed()
	saveLedgerEntry("aime", &LedgerEntry{Version: "3.4.0"})
	saveLedgerEntry("rootvault", &LedgerEntry{Version: "2.2.1"})
	items := CyberdeckItems(f, "x64")
	wc, _ := LoadWingetCatalog()
	ws := RefreshWinget(wc)
	rows := DiffUpdates(items, ws)
	got := map[string]UpdateRow{}
	for _, r := range rows {
		got[r.source()+r.ID] = r
	}
	if r := got["cyberdeckaime"]; r.Status != "update" || r.Action != "update" {
		t.Errorf("AIME 3.4.0 -> 3.5.0 not an update: %+v", r)
	}
	if r := got["cyberdeckrootvault"]; r.Status != "current" {
		t.Errorf("RootVault 2.2.1 should be current: %+v", r)
	}
	if r := got["wingetMicrosoft.VisualStudioCode"]; r.Status != "update" || r.Latest != "1.97.1" {
		t.Errorf("VS Code winget update missing: %+v", r)
	}
	if rows[0].Status != "update" {
		t.Errorf("updates are not listed first: %+v", rows[0])
	}
	n := 0
	for _, r := range rows {
		if r.Status == "update" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("want 3 updates (AIME + 2 winget), got %d", n)
	}
}

func (r UpdateRow) source() string { return r.Source }

func TestCompareVersions(t *testing.T) {
	if CompareVersions("3.5.0", "3.4.9") <= 0 || CompareVersions("1.0", "1.0.0") != 0 || CompareVersions("0.9.3", "0.10.0") >= 0 {
		t.Fatal("version comparison is wrong")
	}
}

func testServer(t *testing.T) (*App, *httptest.Server) {
	a := &App{token: newToken(), jobs: map[string]*Job{}, arch: "x64", port: 0}
	wc, err := LoadWingetCatalog()
	if err != nil {
		t.Fatal(err)
	}
	a.wcat = wc
	a.startView = "browse"
	if firstRunPending() {
		a.startView = "about"
		markFirstRunDone()
	}
	a.reloadFeed()
	a.refreshWinget()
	srv := httptest.NewUnstartedServer(nil)
	a.port = srv.Listener.Addr().(*net.TCPAddr).Port
	srv.Config.Handler = a
	srv.Start()
	t.Cleanup(srv.Close)
	return a, srv
}

// hostOK compares against a.port, so tests set Host through a wrapper.
func TestFirstRunAboutThenBrowse(t *testing.T) {
	t.Setenv("WCAS_HOME", t.TempDir())
	if !firstRunPending() {
		t.Fatal("fresh profile is not a first run")
	}
	start := "browse"
	if firstRunPending() {
		start = "about"
		markFirstRunDone()
	}
	if start != "about" {
		t.Fatal("first run does not open About")
	}
	if firstRunPending() {
		t.Fatal("first run marker is not written")
	}
	start = "browse"
	if firstRunPending() {
		start = "about"
	}
	if start != "browse" {
		t.Fatal("second run does not open Browse")
	}
}

func TestTLSSettings(t *testing.T) {
	c := TLSContext()
	if c.InsecureSkipVerify {
		t.Fatal("certificate checks are off")
	}
	if c.MinVersion < tls.VersionTLS12 {
		t.Fatal("TLS below 1.2 allowed")
	}
	if trustedDownload("http://github.com/x") || trustedDownload("https://evil.example/x") || !trustedDownload("https://github.com/venuspcs/x") {
		t.Fatal("download host allow-list is wrong")
	}
	if safeLink("https://evil.example/") != "" || safeLink("javascript:alert(1)") != "" || safeLink(WhyFreeURL) == "" {
		t.Fatal("link allow-list is wrong")
	}
}

func TestDownloadSHA256(t *testing.T) {
	t.Setenv("WCAS_HOME", t.TempDir())
	sum := sha256.Sum256([]byte("hello"))
	if hex.EncodeToString(sum[:]) == "" {
		t.Fatal()
	}
	_, err := DownloadVerified(Artifact{Name: "x.zip", URL: "https://evil.example/x.zip", SHA256: hex.EncodeToString(sum[:])}, nil)
	if err == nil {
		t.Fatal("untrusted download host accepted")
	}
}

func webText(t *testing.T) map[string]string {
	out := map[string]string{}
	fs.WalkDir(webFS, "web", func(p string, d fs.DirEntry, err error) error {
		if !d.IsDir() {
			b, _ := webFS.ReadFile(p)
			out[p] = string(b)
		}
		return nil
	})
	return out
}

func TestWhyItsFreeCompliance(t *testing.T) {
	all := webText(t)
	for _, f := range []string{"../README.md"} {
		if b, err := os.ReadFile(f); err == nil {
			all[f] = string(b)
		}
	}
	for p, s := range all {
		low := strings.ToLower(s)
		for _, bad := range []string{"donate", "donation", "contribute", "contribution", "payhip", "pickax", "off-grid", "off grid", "offgrid", "#veteran"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s contains %q", p, bad)
			}
		}
	}
	html := all["web/index.html"]
	if !strings.Contains(html, "Why it's free") {
		t.Error("bottom-right Why it's free button missing")
	}
	if !strings.Contains(all["web/app.js"], WhyFreeURL) {
		t.Error("Why It's Free! link missing")
	}
	if !strings.Contains(html, "Switch to") || !strings.Contains(html, `id="switch-card"`) {
		t.Error("Switch to Cyberdeck OS sidebar card missing")
	}
	if !strings.Contains(all["web/app.js"], "os-banner") {
		t.Error("Switch to Cyberdeck OS banner missing")
	}
}

func TestPresentTenseAndBrand(t *testing.T) {
	past := regexp.MustCompile(`(?i)\b(built|created|made|added|released|updated|installed|downloaded|was|were|did|had)\b`)
	lit := regexp.MustCompile("\"([^\"\\n]*)\"|'([^'\\n]*)'|>([^<>\\n]+)<")
	for p, s := range webText(t) {
		if strings.HasSuffix(p, ".css") || strings.HasSuffix(p, ".svg") {
			continue
		}
		var texts []string
		for _, m := range lit.FindAllStringSubmatch(s, -1) {
			for _, x := range m[1:] {
				if x != "installed" && x != "update" && x != "available" && x != "current" {
					texts = append(texts, x)
				}
			}
		}
		for _, m := range past.FindAllString(strings.Join(texts, "\n"), -1) {
			t.Errorf("%s uses past tense %q", p, m)
		}
	}
}

func TestAPISecurity(t *testing.T) {
	t.Setenv("WCAS_HOME", t.TempDir())
	t.Setenv("WCAS_MOCK_WINGET", "1")
	t.Setenv("WCAS_DRY_RUN", "1")
	a, srv := testServer(t)
	_ = a
	client := srv.Client()
	get := func(path, token, host string) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if token != "" {
			req.Header.Set("X-WCAS-Token", token)
		}
		if host != "" {
			req.Host = host
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := get("/api/bootstrap", "", ""); c != 403 {
		t.Errorf("API without token: %d", c)
	}
	if c := get("/api/bootstrap", "wrong", ""); c != 403 {
		t.Errorf("API with wrong token: %d", c)
	}
	if c := get("/api/bootstrap", a.token, "evil.example"); c != 403 {
		t.Errorf("DNS rebinding host accepted: %d", c)
	}
	if c := get("/", "", ""); c != 200 {
		t.Errorf("index: %d", c)
	}
	if c := get("/static/../main.go", "", ""); c == 200 {
		t.Errorf("path traversal served")
	}
	post := func(payload string, origin string) (int, map[string]any) {
		req, _ := http.NewRequest("POST", srv.URL+"/api/action", strings.NewReader(payload))
		req.Header.Set("X-WCAS-Token", a.token)
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		m := map[string]any{}
		json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	if c, _ := post(`{"source":"winget","action":"install","id":"7zip.7zip & calc"}`, ""); c != 400 {
		t.Errorf("injection id accepted: %d", c)
	}
	if c, _ := post(`{"source":"winget","action":"install","id":"7zip.7zip"}`, "http://evil.example"); c != 403 {
		t.Errorf("cross-origin POST accepted: %d", c)
	}
	c, m := post(`{"source":"winget","action":"install","id":"7zip.7zip"}`, "")
	if c != 200 {
		t.Fatalf("dry-run install: %d %v", c, m)
	}
	jid, _ := m["job"].(string)
	var job Job
	for i := 0; i < 40; i++ {
		req, _ := http.NewRequest("GET", srv.URL+"/api/job?id="+jid, nil)
		req.Header.Set("X-WCAS-Token", a.token)
		resp, _ := client.Do(req)
		json.NewDecoder(resp.Body).Decode(&job)
		resp.Body.Close()
		if job.State != "running" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if job.State != "done" || !job.DryRun || !strings.HasPrefix(job.Command, "winget install --id 7zip.7zip") {
		t.Errorf("dry-run job: %+v", job)
	}
}
