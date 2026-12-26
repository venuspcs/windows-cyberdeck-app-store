// Store model: turns the signed Unified Release System feed into the Cyberdeck category for Windows,
// joins it with the install ledger, and diffs updates from the feed and from winget.
package main

import (
	"sort"
	"strings"
	"time"
)

var typeLabel = map[string]string{"software": "Windows software", "os": "Operating system", "mobile": "Web app",
	"extension": "Browser extension", "bot": "Bot"}
var typeIcon = map[string]string{"software": "📦", "os": "💿", "mobile": "📱", "extension": "🧩", "bot": "🤖"}
var typeColor = map[string]string{"software": "#0f5fc2", "os": "#3b4a6b", "mobile": "#2f6b3a", "extension": "#6d28d9", "bot": "#0f6e6b"}

type CyberdeckItem struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	TypeLabel     string     `json:"type_label"`
	Group         string     `json:"group"`
	Platforms     []string   `json:"platforms"`
	Version       string     `json:"version"`
	Summary       string     `json:"summary"`
	License       string     `json:"license"`
	Homepage      string     `json:"homepage"`
	ReleaseURL    string     `json:"release_url"`
	DownloadURL   string     `json:"download_url"`
	InstallMethod string     `json:"install_method"`
	Icon          string     `json:"icon"`
	Color         string     `json:"color"`
	Artifacts     []Artifact `json:"artifacts"`
	Installable   bool       `json:"installable"`
	Installed     string     `json:"installed"`
	Status        string     `json:"status"`
	WindowsOnly   bool       `json:"-"`
}

func hasPlatform(p []string, want string) bool {
	for _, x := range p {
		if x == want {
			return true
		}
	}
	return false
}

func windowsArtifacts(p Product, arch string) []Artifact {
	var out []Artifact
	for _, a := range p.Artifacts {
		if a.Platform == "windows" || a.Platform == "browser" {
			out = append(out, a)
		}
	}
	// Prefer the PC architecture first, then installers (msi, exe) before portable zips.
	rank := func(a Artifact) int {
		r := 0
		if a.Arch != arch && !(arch == "x64" && a.Arch == "amd64") && !(arch == "x64" && a.Arch == "x86_64") {
			r += 10
		}
		switch a.Format {
		case "msi":
		case "exe":
			r += 1
		case "zip":
			r += 2
		default:
			r += 3
		}
		return r
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

// CyberdeckItems returns ONLY Richard's releases that run on Windows, in a browser, or on the web,
// clearly labeled by type. Linux-only and Android-only releases stay out.
func CyberdeckItems(f *Feed, arch string) []CyberdeckItem {
	ledger := loadLedger()
	var out []CyberdeckItem
	for _, p := range f.Products {
		web := hasPlatform(p.Platforms, "web") || hasPlatform(p.Platforms, "browser")
		win := hasPlatform(p.Platforms, "windows")
		if !web && !win {
			continue
		}
		t := p.Type
		group := "Software"
		switch t {
		case "os":
			group = "Operating system"
		case "mobile":
			group = "Web apps"
		case "extension":
			group = "Browser extensions"
		case "bot":
			if win {
				group = "Software"
			} else {
				group = "Bots"
			}
		}
		label := typeLabel[t]
		if t == "bot" && !win {
			label = "Bot (web)"
		}
		if t == "bot" && win {
			label = "Windows software"
		}
		it := CyberdeckItem{
			ID: p.ID, Name: p.Name, Type: t, TypeLabel: label, Group: group, Platforms: p.Platforms,
			Version: p.Version, Summary: p.Summary, License: p.License,
			Homepage: safeLink(p.Homepage), ReleaseURL: safeLink(p.ReleaseURL), DownloadURL: safeLink(p.DownloadURL),
			InstallMethod: p.InstallMethod, Icon: typeIcon[t], Color: typeColor[t],
		}
		if it.Icon == "" {
			it.Icon = "📦"
		}
		it.Artifacts = windowsArtifacts(p, arch)
		it.Installable = win && len(it.Artifacts) > 0 && t != "os"
		if e, ok := ledger[p.ID]; ok {
			it.Installed = e.Version
		}
		if p.ID == "windows-cyberdeck-app-store" {
			it.Installed = Version()
		}
		switch {
		case it.Installed != "" && it.Version != "" && CompareVersions(it.Version, it.Installed) > 0:
			it.Status = "update"
		case it.Installed != "":
			it.Status = "current"
		case !win:
			it.Status = "hosted"
		default:
			it.Status = "available"
		}
		out = append(out, it)
	}
	order := map[string]int{"Software": 0, "Operating system": 1, "Web apps": 2, "Browser extensions": 3, "Bots": 4}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Group] < order[out[j].Group] })
	return out
}

func findCyberdeck(items []CyberdeckItem, id string) *CyberdeckItem {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

// ---------- winget state ----------

type WingetItem struct {
	WingetPackage
	Installed string `json:"installed"`
	Available string `json:"available"`
	Status    string `json:"status"`
}

type WingetState struct {
	Available bool
	Items     []WingetItem
	Installed []WingetRow
	Upgrades  []WingetRow
	Error     string
	CheckedAt time.Time
}

func wingetUsable() bool {
	if MockMode() || DryRun() {
		return true
	}
	_, err := wingetPath()
	return err == nil
}

// RefreshWinget reads installed packages and available upgrades from winget.
func RefreshWinget(cat *WingetCatalog) WingetState {
	st := WingetState{CheckedAt: time.Now()}
	if !wingetUsable() {
		st.Error = "winget is not on this PC. Install App Installer from the Microsoft Store to install, update and remove winget packages."
		for _, p := range cat.Packages {
			st.Items = append(st.Items, WingetItem{WingetPackage: p, Status: "unknown"})
		}
		return st
	}
	st.Available = true
	la, _ := BuildWingetArgs("list", "")
	ua, _ := BuildWingetArgs("upgrade-list", "")
	var listText, upText string
	if la != nil {
		listText, _ = RunWinget(la, 3*time.Minute, nil)
		upText, _ = RunWinget(ua, 3*time.Minute, nil)
	} else {
		listText, upText = mockList, mockUpgrade
	}
	st.Installed = ParseWingetTable(listText)
	st.Upgrades = ParseWingetTable(upText)
	inst := map[string]WingetRow{}
	for _, r := range st.Installed {
		inst[strings.ToLower(r.ID)] = r
	}
	ups := map[string]WingetRow{}
	for _, r := range st.Upgrades {
		if r.Available != "" {
			ups[strings.ToLower(r.ID)] = r
		}
	}
	for _, p := range cat.Packages {
		it := WingetItem{WingetPackage: p, Status: "available"}
		if r, ok := inst[strings.ToLower(p.ID)]; ok {
			it.Installed = r.Version
			it.Status = "installed"
		}
		if r, ok := ups[strings.ToLower(p.ID)]; ok {
			it.Installed = r.Version
			it.Available = r.Available
			it.Status = "update"
		}
		st.Items = append(st.Items, it)
	}
	return st
}

// ---------- updates ----------

type UpdateRow struct {
	Source    string `json:"source"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Installed string `json:"installed"`
	Latest    string `json:"latest"`
	Status    string `json:"status"`
	Action    string `json:"action"`
	TypeLabel string `json:"type_label"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	Publisher string `json:"publisher"`
}

// DiffUpdates lists Cyberdeck releases from the signed feed and winget packages, with the ones that have an update first.
func DiffUpdates(items []CyberdeckItem, ws WingetState) []UpdateRow {
	var rows []UpdateRow
	for _, it := range items {
		r := UpdateRow{Source: "cyberdeck", ID: it.ID, Name: it.Name, Installed: it.Installed, Latest: it.Version,
			Status: it.Status, TypeLabel: it.TypeLabel, Icon: it.Icon, Color: it.Color, Publisher: "VeteranPrepper", Action: "open"}
		if it.Status == "update" && it.Installable {
			r.Action = "update"
		}
		rows = append(rows, r)
	}
	known := map[string]WingetItem{}
	for _, w := range ws.Items {
		known[strings.ToLower(w.ID)] = w
	}
	for _, u := range ws.Upgrades {
		if u.Available == "" {
			continue
		}
		r := UpdateRow{Source: "winget", ID: u.ID, Name: u.Name, Installed: u.Version, Latest: u.Available, Status: "update",
			Action: "update", TypeLabel: "winget package", Icon: "📦", Color: "#3b4a6b", Publisher: u.Source}
		if k, ok := known[strings.ToLower(u.ID)]; ok {
			r.Icon, r.Color, r.Publisher, r.Name = k.Icon, k.Color, k.Publisher, k.Name
		}
		if ValidWingetID(u.ID) {
			rows = append(rows, r)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		ui, uj := rows[i].Status == "update", rows[j].Status == "update"
		if ui != uj {
			return ui
		}
		if rows[i].Source != rows[j].Source {
			return rows[i].Source == "cyberdeck"
		}
		return false
	})
	return rows
}
