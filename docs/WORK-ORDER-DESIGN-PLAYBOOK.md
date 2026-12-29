# Work Order: Cyberdeck App Store for Windows Design Playbook Redesign

## 1. Objective & Scope
Complete Design Playbook compliance for Cyberdeck App Store for Windows (`venuspcs/windows-cyberdeck-app-store`, Go + embedded HTML/CSS/JS Web UI) per Apple HIG, Material 3, Fluent 2, Carbon, Atlassian, and Ant Design.
- **Leading system:** Fluent 2 (Windows native spacing and density) with Material 3 responsive breakpoints.
- **Preserved functionality:** Cyberdeck Windows category, winget package categories, search, install/update job progress, signed Ed25519 release feed, Switch to Cyberdeck OS card, and Why It's Free.
- **Free app CTA:** Keep the prominent `"Help me keep this free - Sponsor Now"` CTA linking to `https://github.com/sponsors/venuspcs` in `README.md`.
- **Delivery:** Commit to branch `design-playbook-redesign` and open a Pull Request. Do not merge, tag, or publish.

## 2. Design System & Requirements
- **Theme Toggle:** Replace `#theme-select` with an accessible Theme Toggle button (`#theme-toggle`) showing the mode the user switches TO (`"Dark Mode"` while in Light, `"Light Mode"` while in Dark), defaulting to system `prefers-color-scheme` and saving to `localStorage` + `/api/settings`.
- **200% Text Scaling & Responsive Gate (Playbook §3–13):**
  - Replace fixed-pixel `line-height` rules with unitless ratios (`1.45`) and add `overflow-wrap: anywhere` on nav items so 200% text scaling never overlaps or clips.
  - Zero horizontal page scrolling at 320 px (400% zoom), 375 px, 768 px, 1280 px, and 1440 px in both Light and Dark themes.
  - Visible `:focus-visible` ring, >= 40–44 px touch targets, and `prefers-reduced-motion` support.

## 3. Implementation Plan
1. Update `src/web/index.html` and `src/web/app.js` to replace `#theme-select` with `#theme-toggle`.
2. Update `src/web/app.css` to convert fixed-pixel `line-height` values to unitless ratios and add `overflow-x: clip`, `:focus-visible`, and `prefers-reduced-motion`.
3. Run `go test ./...` and `go build`.

## 4. Verification & 14-Point Design Playbook Gate
- Run `WCAS_DRY_RUN=1 ./wcas --serve` and capture Light & Dark screenshots via headless Chrome CDP at 320 px (400% zoom), 375 px, 768 px, 1280 px, 1440 px, 200% text scaling, and keyboard focus check, verifying `scrollWidth <= clientWidth`.
- Visually inspect screenshots and save them in `docs/screenshots/design-playbook-gate/`.
- Run secrets scan.

## 5. Rollback & Release Gate
- Changes live solely on branch `design-playbook-redesign` in `venuspcs/windows-cyberdeck-app-store`.
- Open a PR for Richard's review; do not merge or publish.
