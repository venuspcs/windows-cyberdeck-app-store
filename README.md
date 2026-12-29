# Cyberdeck App Store for Windows 1.1.0

> **[💖 Help me keep this free - Sponsor Now →](https://github.com/sponsors/venuspcs)**

Cyberdeck App Store for Windows brings the Cyberdeck apps from VeteranPrepper and winget packages for Windows into one place.

Richard Colbert, a disabled Navy vet, makes Cyberdeck App Store and Cyberdeck OS, a free Linux desktop based on Debian.

## Features

- **Cyberdeck category first.** The Cyberdeck category lists only the VeteranPrepper releases that run on Windows, in a browser or on the web, from the signed Unified Release System feed. Windows software, the operating system, web apps, browser extensions and bots each carry a clear label.
- **winget categories.** Productivity, Media, Utilities, Development, Security, Communication, Games, Graphics and Education show winget packages as clean cards with the publisher, a winget badge and Install, Update and Uninstall buttons.
- **Updates in one place.** The Updates view checks the signed Unified Release System feed and `winget upgrade`, and offers Update and Update all.
- **Switch to Cyberdeck OS.** A card in the sidebar and a banner on Browse open a detail view that explains Cyberdeck OS and links to the Cyberdeck OS page and the free Cyberdeck OS WSL2 Edition on the Microsoft Store.
- **Signed feed.** The store checks the Ed25519 signature on `release-catalog.json` with the same catalog signing key as the Linux edition of Cyberdeck App Store. It ships a signed copy and downloads the newest signed copy from GitHub. It ignores a feed that fails the signature check.
- **SHA-256 checks.** Every Cyberdeck download passes a SHA-256 check before it opens, and a file that fails the check never opens. Downloads come only from GitHub over HTTPS with TLS 1.2 or newer and full certificate checks.
- **No shell.** Every winget command starts winget directly with an argument array, and package ids must match a strict allow-list, so there is no command injection.
- **Dry run.** Set `WCAS_DRY_RUN=1` to plan Install, Update and Uninstall actions without changing anything. The progress panel shows the exact command.
- **Local only.** The store window is a local page served on 127.0.0.1 with a per-session token, a Host check and a strict Content Security Policy. It opens in a Microsoft Edge app window.
- **Light and dark themes.** Follow the system, or pick Light or Dark.
- **First run.** The store opens to About on the first run only, then to Browse.

## Screenshots

These screenshots show Cyberdeck App Store for Windows 1.1.0 running on Windows.

**Browse, light mode.** The Switch to Cyberdeck OS banner sits above the Cyberdeck apps.

![Cyberdeck App Store for Windows, Browse view in light mode with the Switch to Cyberdeck OS banner and Cyberdeck apps](https://raw.githubusercontent.com/venuspcs/windows-cyberdeck-app-store/main/screenshots/windows-browse-light.png)

**Browse, dark mode.**

![Cyberdeck App Store for Windows, Browse view in dark mode](https://raw.githubusercontent.com/venuspcs/windows-cyberdeck-app-store/main/screenshots/windows-browse-dark.png)

**winget category.** Productivity shows winget packages as clean cards with Install buttons.

![Cyberdeck App Store for Windows, Productivity category with winget packages in light mode](https://raw.githubusercontent.com/venuspcs/windows-cyberdeck-app-store/main/screenshots/windows-winget-productivity-light.png)

![Cyberdeck App Store for Windows, Productivity category with winget packages in dark mode](https://raw.githubusercontent.com/venuspcs/windows-cyberdeck-app-store/main/screenshots/windows-winget-productivity-dark.png)

**Search.** One search box finds winget packages, such as VLC media player.

![Cyberdeck App Store for Windows, search results for vlc showing the VLC media player winget package](https://raw.githubusercontent.com/venuspcs/windows-cyberdeck-app-store/main/screenshots/windows-winget-search-light.png)

**Updates.** The Updates view lists Cyberdeck releases and winget updates, with Update all.

![Cyberdeck App Store for Windows, Updates view in light mode](https://raw.githubusercontent.com/venuspcs/windows-cyberdeck-app-store/main/screenshots/windows-updates-light.png)

![Cyberdeck App Store for Windows, Updates view in dark mode with winget updates ready](https://raw.githubusercontent.com/venuspcs/windows-cyberdeck-app-store/main/screenshots/windows-updates-dark.png)

## Install

### Portable (no installer)

1. Download `windows-cyberdeck-app-store-1.1.0-portable-x64.zip` (or `-arm64.zip` for Windows on ARM).
2. Unzip it to a folder, for example `%LOCALAPPDATA%\Programs\Cyberdeck App Store for Windows`.
3. Open `CyberdeckAppStoreWindows.exe`.

### MSI (per user, no admin password)

1. Download `windows-cyberdeck-app-store-1.1.0-x64.msi`.
2. Double-click it, or run `msiexec /i windows-cyberdeck-app-store-1.1.0-x64.msi`.
3. It installs to `%LOCALAPPDATA%\Programs\Cyberdeck App Store for Windows` and adds a Start menu shortcut.

The builds are not code-signed yet, so Windows SmartScreen may ask before the first start.

### Requirements

- Windows 10 or Windows 11, x64 or ARM64
- Microsoft Edge (ships with Windows) for the app window
- winget (App Installer from the Microsoft Store) for winget packages

Settings, the install list and downloads live in `%LOCALAPPDATA%\CyberdeckAppStoreWindows`.

## Verify your download

```powershell
Get-FileHash .\windows-cyberdeck-app-store-1.1.0-portable-x64.zip -Algorithm SHA256
```

Compare the result with `SHA256SUMS`.

## Command line

```
CyberdeckAppStoreWindows.exe --version
CyberdeckAppStoreWindows.exe --check-catalog
CyberdeckAppStoreWindows.exe --list
CyberdeckAppStoreWindows.exe --check-updates
```

## Build from source on Linux

```sh
./build.sh
```

The build needs Go 1.24 or newer, `wixl` (msitools) and Python 3. It writes the Windows executables, the portable zips, the MSI, the source zip and `SHA256SUMS` to `dist/`.

## License

GPL-3.0-or-later. See [LICENSE](LICENSE).

## Why it's free

Cyberdeck App Store is free for everyone. Read why here: [Why It's Free!](https://www.veteranprepper.org/p/why-its-free.html)

## Screenshots (Design Playbook v1.1.0)

| Light Mode | Dark Mode |
| --- | --- |
| ![Windows Cyberdeck App Store Light](docs/screenshots/design-playbook-gate/main-light-1280.png) | ![Windows Cyberdeck App Store Dark](docs/screenshots/design-playbook-gate/main-dark-1280.png) |
