// Local web server, background jobs with progress, and the command line.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var webFS embed.FS

type Job struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	Name    string   `json:"name"`
	State   string   `json:"state"`
	Percent int      `json:"percent"`
	Message string   `json:"message"`
	Command string   `json:"command,omitempty"`
	DryRun  bool     `json:"dry_run"`
	Log     []string `json:"log"`
	File    string   `json:"file,omitempty"`
	Started string   `json:"started"`
}

type App struct {
	mu        sync.Mutex
	token     string
	port      int
	startView string
	feed      *Feed
	feedErr   string
	wcat      *WingetCatalog
	winget    WingetState
	jobs      map[string]*Job
	jobOrder  []string
	arch      string
}

func newToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func archName() string {
	switch runtime.GOARCH {
	case "arm64":
		return "arm64"
	}
	return "x64"
}

func (a *App) reloadFeed() {
	f, err := LoadFeed()
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.feedErr = err.Error()
		return
	}
	a.feed, a.feedErr = f, ""
}

func (a *App) refreshWinget() {
	st := RefreshWinget(a.wcat)
	a.mu.Lock()
	a.winget = st
	a.mu.Unlock()
}

func (a *App) items() []CyberdeckItem {
	a.mu.Lock()
	f := a.feed
	a.mu.Unlock()
	if f == nil {
		return []CyberdeckItem{}
	}
	return CyberdeckItems(f, a.arch)
}

// ---------- jobs ----------

func (a *App) newJob(kind, target, name string) *Job {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := &Job{ID: newToken()[:12], Kind: kind, Target: target, Name: name, State: "running", Message: "Starting…",
		DryRun: DryRun(), Log: []string{}, Started: time.Now().Format(time.RFC3339)}
	a.jobs[j.ID] = j
	a.jobOrder = append(a.jobOrder, j.ID)
	if len(a.jobOrder) > 50 {
		delete(a.jobs, a.jobOrder[0])
		a.jobOrder = a.jobOrder[1:]
	}
	return j
}

func (a *App) jobUpdate(j *Job, fn func()) {
	a.mu.Lock()
	fn()
	a.mu.Unlock()
}

func (a *App) jobLog(j *Job, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	a.jobUpdate(j, func() {
		j.Log = append(j.Log, line)
		if len(j.Log) > 200 {
			j.Log = j.Log[len(j.Log)-200:]
		}
	})
}

func (a *App) jobFail(j *Job, msg string) {
	a.jobUpdate(j, func() { j.State = "failed"; j.Message = msg })
}

func (a *App) jobDone(j *Job, msg string) {
	a.jobUpdate(j, func() { j.State = "done"; j.Percent = 100; j.Message = msg })
}

func (a *App) runWingetJob(j *Job, action, id string) {
	args, err := BuildWingetArgs(action, id)
	if err != nil {
		a.jobFail(j, err.Error())
		return
	}
	cmdline := CommandLine("winget", args)
	a.jobUpdate(j, func() { j.Command = cmdline; j.Percent = 10 })
	if DryRun() {
		a.jobLog(j, "Dry run: "+cmdline)
		a.jobDone(j, "Dry run: the store checks the command and changes nothing.")
		return
	}
	verbs := map[string]string{"install": "Installing", "update": "Updating", "uninstall": "Uninstalling"}
	a.jobUpdate(j, func() { j.Message = verbs[action] + " " + j.Name + " with winget…"; j.Percent = 30 })
	out, err := RunWinget(args, 30*time.Minute, func(l string) { a.jobLog(j, l) })
	_ = out
	if err != nil {
		a.jobFail(j, "winget does not finish the "+action+". The log shows what winget reports.")
		return
	}
	a.refreshWinget()
	done := map[string]string{"install": " installs.", "update": " updates.", "uninstall": " is removed."}
	a.jobDone(j, j.Name+done[action])
}

func (a *App) runCyberdeckJob(j *Job, action, id string) {
	items := a.items()
	it := findCyberdeck(items, id)
	if it == nil || !it.Installable {
		a.jobFail(j, "This release has no Windows download that the store can install.")
		return
	}
	if action == "uninstall" {
		if DryRun() {
			a.jobUpdate(j, func() { j.Command = "remove ledger entry and downloaded file for " + id })
			a.jobDone(j, "Dry run: the store checks the command and changes nothing.")
			return
		}
		ledger := loadLedger()
		if e, ok := ledger[id]; ok && e.File != "" && fileRe.MatchString(e.File) {
			_ = os.Remove(filepath.Join(downloadDir(), e.File))
		}
		_ = saveLedgerEntry(id, nil)
		a.jobDone(j, it.Name+" is removed from this store's list. If it has its own uninstaller in Windows Settings, use that to remove the app itself.")
		return
	}
	art := it.Artifacts[0]
	a.jobUpdate(j, func() {
		j.Command = "download " + art.URL + " and check SHA-256 " + art.SHA256
		j.Message = "Downloading " + art.Name + "…"
		j.Percent = 5
	})
	if DryRun() {
		a.jobLog(j, "Dry run: download "+art.URL)
		a.jobLog(j, "Dry run: SHA-256 "+art.SHA256)
		a.jobDone(j, "Dry run: the store checks the download plan and changes nothing.")
		return
	}
	path, err := DownloadVerified(art, func(done, total int64) {
		if total > 0 {
			a.jobUpdate(j, func() { j.Percent = 5 + int(done*80/total) })
		}
	})
	if err != nil {
		a.jobFail(j, err.Error())
		return
	}
	a.jobUpdate(j, func() { j.Percent = 90; j.File = path; j.Message = "SHA-256 check passes. Opening " + art.Name + "…" })
	switch art.Format {
	case "msi", "exe":
		err = launchInstaller(path, art.Format)
	default:
		err = openFolder(path)
	}
	if err != nil {
		a.jobFail(j, "The download passes the SHA-256 check, but the store cannot open it. It is in "+downloadDir()+".")
		return
	}
	_ = saveLedgerEntry(id, &LedgerEntry{Version: it.Version, File: art.Name, SHA256: art.SHA256, At: time.Now().Format(time.RFC3339)})
	if art.Format == "zip" || art.Format == "wsl" {
		a.jobDone(j, art.Name+" downloads and passes the SHA-256 check. File Explorer shows it, ready to unpack.")
	} else {
		a.jobDone(j, art.Name+" downloads and passes the SHA-256 check. Its installer opens now.")
	}
}

func (a *App) runUpdateAll(j *Job) {
	rows := DiffUpdates(a.items(), a.wingetSnapshot())
	var todo []UpdateRow
	for _, r := range rows {
		if r.Status == "update" && r.Action == "update" {
			todo = append(todo, r)
		}
	}
	if len(todo) == 0 {
		a.jobDone(j, "Everything is up to date.")
		return
	}
	failed := 0
	for i, r := range todo {
		a.jobUpdate(j, func() {
			j.Message = fmt.Sprintf("Updating %s (%d of %d)…", r.Name, i+1, len(todo))
			j.Percent = i * 100 / len(todo)
		})
		sub := &Job{ID: j.ID, Name: r.Name, Log: []string{}}
		if r.Source == "winget" {
			a.runWingetJob(sub, "update", r.ID)
		} else {
			a.runCyberdeckJob(sub, "update", r.ID)
		}
		a.mu.Lock()
		j.Log = append(j.Log, sub.Log...)
		if sub.Command != "" {
			if j.Command != "" {
				j.Command += "\n"
			}
			j.Command += sub.Command
		}
		if sub.State == "failed" {
			failed++
			j.Log = append(j.Log, r.Name+": "+sub.Message)
		}
		a.mu.Unlock()
	}
	if failed > 0 {
		a.jobFail(j, fmt.Sprintf("%d of %d updates do not finish. The log shows details.", failed, len(todo)))
		return
	}
	if DryRun() {
		a.jobDone(j, fmt.Sprintf("Dry run: %d updates are planned and nothing changes.", len(todo)))
		return
	}
	a.jobDone(j, fmt.Sprintf("%d updates finish.", len(todo)))
}

func (a *App) wingetSnapshot() WingetState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.winget
}

// ---------- HTTP ----------

func (a *App) hostOK(r *http.Request) bool {
	h := r.Host
	return h == fmt.Sprintf("127.0.0.1:%d", a.port) || h == fmt.Sprintf("localhost:%d", a.port)
}

func (a *App) tokenOK(r *http.Request) bool {
	t := r.Header.Get("X-WCAS-Token")
	return subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) == 1
}

func sendJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	securityHeaders(w)
	if !a.hostOK(r) {
		http.Error(w, "bad host", http.StatusForbidden)
		return
	}
	p := r.URL.Path
	if p == "/" {
		b, _ := webFS.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(strings.Replace(string(b), "__WCAS_TOKEN__", a.token, 1)))
		return
	}
	if strings.HasPrefix(p, "/static/") {
		sub, _ := fs.Sub(webFS, "web")
		name := strings.TrimPrefix(p, "/static/")
		if strings.Contains(name, "..") || strings.Contains(name, "/") {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, sub, name)
		return
	}
	if !strings.HasPrefix(p, "/api/") {
		http.NotFound(w, r)
		return
	}
	if !a.tokenOK(r) {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Missing or wrong session token."})
		return
	}
	if r.Method == "POST" {
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			sendJSON(w, http.StatusForbidden, map[string]string{"error": "Cross-origin request refused."})
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			sendJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Send JSON."})
			return
		}
	}
	a.api(w, r, p)
}

func body(r *http.Request) map[string]any {
	m := map[string]any{}
	_ = json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64*1024)).Decode(&m)
	return m
}

func str(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

func (a *App) api(w http.ResponseWriter, r *http.Request, p string) {
	switch {
	case p == "/api/bootstrap" && r.Method == "GET":
		a.mu.Lock()
		feedInfo := map[string]any{"ok": a.feed != nil, "error": a.feedErr}
		if a.feed != nil {
			feedInfo["generated_at"] = a.feed.GeneratedAt
			feedInfo["source"] = a.feed.Source
			feedInfo["count"] = len(a.feed.Products)
		}
		start := a.startView
		a.mu.Unlock()
		sendJSON(w, 200, map[string]any{
			"version": Version(), "name": AppName, "start_view": start, "settings": loadSettings(),
			"feed": feedInfo, "why_free": WhyFreeURL, "cyberdeck_os": CyberdeckURL, "ms_store": MSStoreURL,
			"dry_run": DryRun(), "mock": MockMode(), "winget_available": a.wingetSnapshot().Available,
			"os": runtime.GOOS, "arch": a.arch, "categories": a.wcat.Categories,
		})
	case p == "/api/cyberdeck" && r.Method == "GET":
		sendJSON(w, 200, map[string]any{"items": a.items()})
	case p == "/api/winget" && r.Method == "GET":
		st := a.wingetSnapshot()
		sendJSON(w, 200, map[string]any{"available": st.Available, "error": st.Error, "items": st.Items, "categories": a.wcat.Categories})
	case p == "/api/updates" && r.Method == "GET":
		if r.URL.Query().Get("refresh") == "1" {
			if os.Getenv("WCAS_NO_FEED_REFRESH") != "1" {
				RefreshFeed()
				a.reloadFeed()
			}
			a.refreshWinget()
		}
		a.mu.Lock()
		feedInfo := map[string]any{"ok": a.feed != nil, "error": a.feedErr}
		if a.feed != nil {
			feedInfo["generated_at"] = a.feed.GeneratedAt
			feedInfo["source"] = a.feed.Source
		}
		a.mu.Unlock()
		ws := a.wingetSnapshot()
		sendJSON(w, 200, map[string]any{"rows": DiffUpdates(a.items(), ws), "feed": feedInfo, "winget_available": ws.Available, "winget_error": ws.Error})
	case p == "/api/job" && r.Method == "GET":
		a.mu.Lock()
		j := a.jobs[r.URL.Query().Get("id")]
		var cp *Job
		if j != nil {
			c := *j
			c.Log = append([]string{}, j.Log...)
			cp = &c
		}
		a.mu.Unlock()
		if cp == nil {
			sendJSON(w, 404, map[string]string{"error": "No such job."})
			return
		}
		sendJSON(w, 200, cp)
	case p == "/api/jobs" && r.Method == "GET":
		a.mu.Lock()
		list := []*Job{}
		for i := len(a.jobOrder) - 1; i >= 0; i-- {
			list = append(list, a.jobs[a.jobOrder[i]])
		}
		a.mu.Unlock()
		sendJSON(w, 200, map[string]any{"jobs": list})
	case p == "/api/action" && r.Method == "POST":
		m := body(r)
		source, action, id := str(m, "source"), str(m, "action"), str(m, "id")
		if action != "install" && action != "update" && action != "uninstall" {
			sendJSON(w, 400, map[string]string{"error": "That action is not supported."})
			return
		}
		var j *Job
		switch source {
		case "winget":
			if _, err := BuildWingetArgs(action, id); err != nil {
				sendJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			name := id
			for _, pk := range a.wcat.Packages {
				if strings.EqualFold(pk.ID, id) {
					name = pk.Name
				}
			}
			j = a.newJob(action, id, name)
			go a.runWingetJob(j, action, id)
		case "cyberdeck":
			if !idRe.MatchString(id) {
				sendJSON(w, 400, map[string]string{"error": "That release id is not valid."})
				return
			}
			it := findCyberdeck(a.items(), id)
			if it == nil {
				sendJSON(w, 404, map[string]string{"error": "That release is not in the Cyberdeck category."})
				return
			}
			j = a.newJob(action, id, it.Name)
			go a.runCyberdeckJob(j, action, id)
		default:
			sendJSON(w, 400, map[string]string{"error": "That source is not supported."})
			return
		}
		sendJSON(w, 200, map[string]string{"job": j.ID})
	case p == "/api/update-all" && r.Method == "POST":
		j := a.newJob("update-all", "", "All updates")
		go a.runUpdateAll(j)
		sendJSON(w, 200, map[string]string{"job": j.ID})
	case p == "/api/settings" && r.Method == "POST":
		m := body(r)
		s := loadSettings()
		if t := str(m, "theme"); t == "system" || t == "light" || t == "dark" {
			s.Theme = t
		}
		_ = writeJSON(settingsPath(), s)
		sendJSON(w, 200, s)
	case p == "/api/open" && r.Method == "POST":
		m := body(r)
		u := safeLink(str(m, "url"))
		if u == "" {
			sendJSON(w, 400, map[string]string{"error": "The store opens only trusted https links."})
			return
		}
		if os.Getenv("WCAS_NO_BROWSER") != "1" {
			_ = openExternal(u)
		}
		sendJSON(w, 200, map[string]string{"opened": u})
	case p == "/api/alive" && r.Method == "POST":
		noteAlive()
		sendJSON(w, 200, map[string]string{"ok": "alive"})
	case p == "/api/closing" && r.Method == "POST":
		noteClosing()
		sendJSON(w, 200, map[string]string{"ok": "closing"})
	case p == "/api/quit" && r.Method == "POST":
		sendJSON(w, 200, map[string]string{"ok": "bye"})
		go func() { time.Sleep(300 * time.Millisecond); os.Exit(0) }()
	default:
		sendJSON(w, 404, map[string]string{"error": "Not found."})
	}
}

func listen() (net.Listener, int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, 0, err
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}

func serve(openWindow bool) error {
	a := &App{token: newToken(), jobs: map[string]*Job{}, arch: archName()}
	wc, err := LoadWingetCatalog()
	if err != nil {
		return err
	}
	a.wcat = wc
	a.startView = "browse"
	if firstRunPending() {
		a.startView = "about"
		markFirstRunDone()
	}
	a.reloadFeed()
	a.refreshWinget()
	if os.Getenv("WCAS_NO_FEED_REFRESH") != "1" {
		go func() {
			if RefreshFeed() == "ok" {
				a.reloadFeed()
			}
		}()
	}
	ln, port, err := listen()
	if err != nil {
		return err
	}
	a.port = port
	u := fmt.Sprintf("http://127.0.0.1:%d/", port)
	if pf := os.Getenv("WCAS_URL_FILE"); pf != "" {
		_ = os.WriteFile(pf, []byte(u+"\n"), 0o600)
	}
	fmt.Println(u)
	_ = os.WriteFile(windowURLFile(), []byte(u+"\n"), 0o600)
	if openWindow && os.Getenv("WCAS_NO_BROWSER") != "1" {
		_, _ = openAppWindow(u)
		// Edge can hand the app window to another Edge process and exit right away, so the
		// window's own heartbeat decides when the store leaves (see watchWindow).
		go watchWindow(true, fmt.Sprint(port))
	}
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

func cli(args []string) int {
	if len(args) == 0 {
		if err := serve(true); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	switch args[0] {
	case "--version", "-v":
		fmt.Println("Cyberdeck App Store for Windows " + Version())
		return 0
	case "--check-catalog":
		f, err := LoadFeed()
		if err != nil {
			fmt.Println("RELEASE FEED FAILED:", err)
			return 1
		}
		items := CyberdeckItems(f, archName())
		fmt.Printf("RELEASE FEED OK: signature verified (Ed25519), %d releases, %d shown in the Cyberdeck category on Windows, %s copy from %s\n",
			len(f.Products), len(items), f.Source, f.GeneratedAt)
		return 0
	case "--refresh-feed":
		fmt.Println("feed refresh:", RefreshFeed())
		return 0
	case "--list":
		for _, it := range CyberdeckItems(mustFeed(), archName()) {
			fmt.Printf("%-28s %-20s %-10s %s\n", it.ID, it.TypeLabel, it.Version, it.Name)
		}
		return 0
	case "--check-updates":
		wc, _ := LoadWingetCatalog()
		ws := RefreshWinget(wc)
		n := 0
		for _, r := range DiffUpdates(CyberdeckItems(mustFeed(), archName()), ws) {
			if r.Status == "update" {
				n++
				fmt.Printf("UPDATE %-9s %-32s %s -> %s\n", r.Source, r.ID, r.Installed, r.Latest)
			}
		}
		fmt.Printf("%d updates\n", n)
		return 0
	case "--winget-command":
		if len(args) < 2 {
			fmt.Println("usage: --winget-command install|update|uninstall|list|upgrade-list [id]")
			return 2
		}
		id := ""
		if len(args) > 2 {
			id = args[2]
		}
		a, err := BuildWingetArgs(args[1], id)
		if err != nil {
			fmt.Println("REJECTED:", err)
			return 1
		}
		b, _ := json.Marshal(a)
		fmt.Println(string(b))
		fmt.Println(CommandLine("winget", a))
		return 0
	case "--serve":
		if err := serve(false); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "--help", "-h":
		fmt.Println("Cyberdeck App Store for Windows " + Version())
		fmt.Println("  --version          print the version")
		fmt.Println("  --check-catalog    check the Ed25519 signature on the Unified Release System feed")
		fmt.Println("  --refresh-feed     download the newest signed feed")
		fmt.Println("  --list             list the Cyberdeck category for Windows")
		fmt.Println("  --check-updates    list updates from the signed feed and winget")
		fmt.Println("  --serve            run the local store without opening a window")
		fmt.Println("Environment: WCAS_DRY_RUN=1 plans actions without changing anything; WCAS_HOME sets the data folder.")
		return 0
	}
	fmt.Println("Unknown option:", args[0])
	return 2
}

func mustFeed() *Feed {
	f, err := LoadFeed()
	if err != nil {
		fmt.Println("RELEASE FEED FAILED:", err)
		os.Exit(1)
	}
	return f
}

var errUnused = errors.New("")

func main() {
	_ = errUnused
	attachParentConsole()
	args := os.Args[1:]
	if len(args) == 0 && !claimOrAskReopen() {
		return
	}
	os.Exit(cli(args))
}
