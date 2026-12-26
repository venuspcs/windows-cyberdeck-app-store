// winget integration: strict package-id validation, argument-array commands (never a shell),
// dry-run mode, output parsing and a built-in sample catalog for previews and tests.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

type WingetPackage struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Category  string `json:"category"`
	Summary   string `json:"summary"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
}

type WingetCategory struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Icon  string `json:"icon"`
}

type WingetCatalog struct {
	Schema     string           `json:"schema"`
	Categories []WingetCategory `json:"categories"`
	Packages   []WingetPackage  `json:"packages"`
}

// winget package identifiers: letters, digits, dot, plus, underscore, hyphen. Nothing a shell or
// winget could read as an option or an operator gets through, and the command never uses a shell anyway.
var wingetIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,127}$`)

func ValidWingetID(id string) bool {
	return wingetIDRe.MatchString(id) && !strings.Contains(id, "..")
}

func LoadWingetCatalog() (*WingetCatalog, error) {
	var c WingetCatalog
	if err := json.Unmarshal(wingetCatalogRaw, &c); err != nil {
		return nil, err
	}
	for _, p := range c.Packages {
		if !ValidWingetID(p.ID) {
			return nil, fmt.Errorf("The winget catalog holds a bad package id.")
		}
	}
	return &c, nil
}

// BuildWingetArgs returns the exact argument list for an action. It rejects any id outside the allow-list.
func BuildWingetArgs(action, id string) ([]string, error) {
	switch action {
	case "install", "update":
		if !ValidWingetID(id) {
			return nil, errors.New("That package id is not valid.")
		}
		verb := "install"
		if action == "update" {
			verb = "upgrade"
		}
		return []string{verb, "--id", id, "--exact", "--source", "winget", "--silent",
			"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}, nil
	case "uninstall":
		if !ValidWingetID(id) {
			return nil, errors.New("That package id is not valid.")
		}
		return []string{"uninstall", "--id", id, "--exact", "--silent", "--disable-interactivity"}, nil
	case "list":
		return []string{"list", "--accept-source-agreements", "--disable-interactivity"}, nil
	case "upgrade-list":
		return []string{"upgrade", "--accept-source-agreements", "--disable-interactivity"}, nil
	case "version":
		return []string{"--version"}, nil
	}
	return nil, errors.New("That action is not supported.")
}

// QuoteArgWindows quotes one argument the way CommandLineToArgvW reads it back (for logs and dry-run display only).
func QuoteArgWindows(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\n\v\"") {
		return a
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, c := range a {
		switch c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes*2+1))
			b.WriteRune('"')
			slashes = 0
		default:
			b.WriteString(strings.Repeat(`\`, slashes))
			slashes = 0
			b.WriteRune(c)
		}
	}
	b.WriteString(strings.Repeat(`\`, slashes*2))
	b.WriteByte('"')
	return b.String()
}

func CommandLine(exe string, args []string) string {
	parts := []string{QuoteArgWindows(exe)}
	for _, a := range args {
		parts = append(parts, QuoteArgWindows(a))
	}
	return strings.Join(parts, " ")
}

func DryRun() bool   { return os.Getenv("WCAS_DRY_RUN") == "1" }
func MockMode() bool { return os.Getenv("WCAS_MOCK_WINGET") == "1" }

func wingetPath() (string, error) {
	if p := os.Getenv("WCAS_WINGET_PATH"); p != "" {
		return p, nil
	}
	return exec.LookPath("winget")
}

func decodeConsole(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		}
		return string(utf16.Decode(u))
	}
	if bytes.Count(b, []byte{0}) > len(b)/4 {
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		}
		return string(utf16.Decode(u))
	}
	return string(b)
}

// RunWinget runs winget with an argument array. Dry-run returns the command without running it.
// readOnlyWinget reports whether the arguments only read package information.
func readOnlyWinget(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if args[0] == "list" || args[0] == "--version" {
		return true
	}
	// "upgrade" without --id lists upgrades; "upgrade --id ..." installs one.
	return args[0] == "upgrade" && (len(args) < 2 || args[1] != "--id")
}

// RunWinget runs winget with an argument array. Dry-run never runs a command that changes the PC;
// read-only list commands still run so the Library and Updates views show real data.
func RunWinget(args []string, timeout time.Duration, onLine func(string)) (string, error) {
	if MockMode() {
		return mockWinget(args), nil
	}
	if DryRun() && !readOnlyWinget(args) {
		return "dry-run", nil
	}
	exe, err := wingetPath()
	if err != nil {
		return "", errors.New("winget is not on this PC. Install App Installer from the Microsoft Store to use winget packages.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	hideWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	text := decodeConsole(out.Bytes())
	if onLine != nil {
		for _, l := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
			onLine(l)
		}
	}
	if ctx.Err() == context.DeadlineExceeded {
		return text, errors.New("winget takes too long, so the store stops waiting.")
	}
	return text, err
}

// ---------- table parsing ----------

type WingetRow struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	Version   string `json:"version"`
	Available string `json:"available,omitempty"`
	Source    string `json:"source,omitempty"`
}

var sepRe = regexp.MustCompile(`^-{5,}\s*$`)

// ParseWingetTable reads the fixed-column table winget prints for list and upgrade.
func ParseWingetTable(text string) []WingetRow {
	// Windows ends every line with CRLF. Normalize CRLF first so one line break stays one line;
	// a lone CR (progress spinner redraws) still counts as a line break.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	sep := -1
	for i, l := range lines {
		if sepRe.MatchString(strings.TrimSpace(l)) {
			sep = i
			break
		}
	}
	if sep < 1 {
		return nil
	}
	// The header is the closest non-empty line above the separator.
	h := sep - 1
	for h >= 0 && strings.TrimSpace(lines[h]) == "" {
		h--
	}
	if h < 0 {
		return nil
	}
	header := lines[h]
	cols := []string{"Name", "Id", "Version", "Available", "Source"}
	starts := map[string]int{}
	for _, c := range cols {
		if idx := strings.Index(header, c); idx >= 0 {
			starts[c] = len([]rune(header[:idx]))
		}
	}
	if _, ok := starts["Id"]; !ok {
		return nil
	}
	order := []string{}
	for _, c := range cols {
		if _, ok := starts[c]; ok {
			order = append(order, c)
		}
	}
	for i := 0; i < len(order); i++ {
		for j := i + 1; j < len(order); j++ {
			if starts[order[j]] < starts[order[i]] {
				order[i], order[j] = order[j], order[i]
			}
		}
	}
	var rows []WingetRow
	for _, l := range lines[sep+1:] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		r := []rune(l)
		vals := map[string]string{}
		for i, c := range order {
			s := starts[c]
			e := len(r)
			if i+1 < len(order) {
				e = starts[order[i+1]]
			}
			if s > len(r) {
				s = len(r)
			}
			if e > len(r) {
				e = len(r)
			}
			if e < s {
				e = s
			}
			vals[c] = strings.TrimSpace(string(r[s:e]))
		}
		id := vals["Id"]
		// Summary lines such as "3 upgrades available." are not package rows.
		if id == "" || strings.Contains(id, " ") || !ValidWingetID(id) {
			continue
		}
		rows = append(rows, WingetRow{Name: vals["Name"], ID: id, Version: vals["Version"], Available: vals["Available"], Source: vals["Source"]})
	}
	return rows
}

// ---------- mock winget for previews, screenshots and tests ----------

const mockList = `Name                     Id                           Version   Available Source
--------------------------------------------------------------------------------
7-Zip 24.08 (x64)        7zip.7zip                    24.08               winget
Mozilla Firefox (en-US)  Mozilla.Firefox              134.0               winget
Visual Studio Code       Microsoft.VisualStudioCode   1.96.0    1.97.1    winget
VLC media player         VideoLAN.VLC                 3.0.21              winget
Git                      Git.Git                      2.47.0    2.47.1    winget
`

const mockUpgrade = `Name                  Id                           Version   Available Source
-----------------------------------------------------------------------------
Visual Studio Code    Microsoft.VisualStudioCode   1.96.0    1.97.1    winget
Git                   Git.Git                      2.47.0    2.47.1    winget
2 upgrades available.
`

func mockWinget(args []string) string {
	if len(args) == 0 {
		return ""
	}
	switch args[0] {
	case "list":
		return mockList
	case "upgrade":
		if len(args) > 1 && args[1] == "--id" {
			return "Found " + args[2] + "\nSuccessfully installed"
		}
		return mockUpgrade
	case "install":
		return "Found\nSuccessfully installed"
	case "uninstall":
		return "Found\nSuccessfully uninstalled"
	case "--version":
		return "v1.9.25200"
	}
	return ""
}
