package naming_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/naming"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/readme"
)

func TestName(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		owner  string
		repo   string
		readme string
		files  []string
		want   string
	}{
		{
			name: "the title is the owner", owner: "zen-browser", repo: "desktop",
			readme: "<img src=\"./docs/assets/zen-dark.svg\" width=\"100px\" align=\"left\">\n\n### `Zen Browser`\n\n[![Downloads](https://img.shields.io/d.svg)](https://x.y)\n",
			files:  []string{"zen.macos-universal.dmg", "zen.linux-x86_64.tar.xz", "zen.installer.exe"},
			want:   "Zen Browser",
		},
		{
			name: "a release file begins with the title", owner: "desktop", repo: "desktop",
			readme: "# [GitHub Desktop](https://desktop.github.com)\n",
			files:  []string{"GitHub.Desktop-arm64.zip", "GitHub.Desktop-macos-arm64.zip"},
			want:   "GitHub Desktop",
		},
		{
			name: "a file name with other signs between the words", owner: "mattermost", repo: "desktop",
			readme: "# Mattermost Desktop\n",
			files:  []string{"mattermost-desktop-5.9.0-linux-x64.tar.gz"},
			want:   "Mattermost Desktop",
		},
		{
			name: "the owner written apart", owner: "standardnotes", repo: "app",
			readme: "# Standard Notes\n",
			files:  []string{"standard-notes-3.195.13-linux-x86_64.AppImage"},
			want:   "Standard Notes",
		},
		{
			name: "a sign the author means stays", owner: "ppy", repo: "osu",
			readme: "<p align=\"center\">\n  <img width=\"500\" src=\"assets/lazer.png\">\n</p>\n\n# osu!\n",
			files:  []string{"osu.AppImage"},
			want:   "osu!",
		},
		{
			name: "a longer title of a generic repository", owner: "bitwarden", repo: "clients",
			readme: "# Bitwarden Client Applications\n",
			files:  []string{"Bitwarden-2025.1.0-x86_64.AppImage"},
			want:   "Bitwarden",
		},
		{
			name: "a comment before the heading", owner: "nextcloud", repo: "desktop",
			readme: "<!--\n  - # SPDX\n  -->\n# Nextcloud Desktop Client\n",
			files:  []string{"Nextcloud-3.15.0-x86_64.AppImage"},
			want:   "Nextcloud",
		},
		{
			name: "an owner with capitals stays as it is", owner: "TurboWarp", repo: "desktop",
			readme: "# TurboWarp Desktop\n",
			files:  []string{"TurboWarp-Setup-1.14.0-x64.exe"},
			want:   "TurboWarp",
		},
		{
			name: "the same title when a file confirms it", owner: "TurboWarp", repo: "desktop",
			readme: "# TurboWarp Desktop\n",
			files:  []string{"TurboWarp.Desktop-1.14.0.dmg"},
			want:   "TurboWarp Desktop",
		},
		{
			name: "the repository without its generic word", owner: "ferdium", repo: "ferdium-app",
			readme: "<p align=\"center\"></p>\n\n# Ferdium\n",
			want:   "Ferdium",
		},
		{
			name: "the repository with a capital", owner: "balena-io", repo: "etcher",
			readme: "# Etcher\n\n> Flash OS images\n",
			want:   "Etcher",
		},
		{
			name: "an underlined heading with an address", owner: "obsproject", repo: "obs-studio",
			readme: "OBS Studio <https://obsproject.com>\n===================================\n",
			want:   "OBS Studio",
		},
		{
			name: "a trade mark sign", owner: "wireapp", repo: "wire-desktop",
			readme: "# Wire™\n",
			want:   "Wire",
		},
		{
			name: "a title only a file confirms", owner: "tryliner", repo: "desktop",
			readme: "<div align=\"center\">\n\n# Liner\n",
			files:  []string{"Liner-1.4.0-arm64.dmg"},
			want:   "Liner",
		},
		{
			name: "the same title without such a file", owner: "tryliner", repo: "desktop",
			readme: "# Liner\n",
			files:  []string{"desktop-1.4.0.dmg"},
			want:   "Tryliner",
		},
		{
			name: "a first heading that names a chapter", owner: "PrismLauncher", repo: "PrismLauncher",
			readme: "<p align=\"center\"></p>\n\n## Installation\n\n# Prism Launcher\n",
			files:  []string{"PrismLauncher-macOS-9.2.zip"},
			want:   "PrismLauncher",
		},
		{
			name: "contributing", owner: "Anuken", repo: "Mindustry",
			readme: "![Logo](core/assets-raw/sprites/ui/logo.png)\n\n## Contributing\n",
			files:  []string{"Mindustry.jar"},
			want:   "Mindustry",
		},
		{
			name: "a heading for sponsors", owner: "upscayl", repo: "upscayl",
			readme: "<h3>Special thanks to our sponsors:</h3>\n\n# Upscayl\n",
			files:  []string{"upscayl-2.15.0-linux.AppImage"},
			want:   "upscayl",
		},
		{
			name: "a title that says more than the name", owner: "mullvad", repo: "mullvadvpn-app",
			readme: "# Mullvad VPN desktop and mobile app\n",
			want:   "mullvadvpn-app",
		},
		{
			name: "the title without its generic end", owner: "github", repo: "app",
			readme: "# GitHub Copilot app\n",
			files:  []string{"GitHub-Copilot-darwin-arm64.dmg"},
			want:   "GitHub Copilot",
		},
		{
			name: "a title that is a sentence", owner: "acme", repo: "desktop",
			readme: "# Acme is a fast notes app\n",
			want:   "Acme",
		},
		{
			name: "a title that goes on with a number", owner: "acme", repo: "desktop",
			readme: "# Acme 3D app\n",
			want:   "Acme",
		},
		{
			name: "a title that goes on with a generic word", owner: "acme", repo: "app",
			readme: "# Acme desktop notes\n",
			want:   "Acme",
		},
		{
			name: "a title that goes on with a line about the app isn't confirmed", owner: "acme", repo: "app",
			readme: "# ACME – fast notes\n",
			want:   "Acme",
		},
		{
			name: "a title that begins with another word", owner: "acme", repo: "app",
			readme: "# Fast Acme notes\n",
			want:   "Acme",
		},
		{
			name: "the whole title comes first", owner: "jellyfin", repo: "jellyfin-desktop",
			readme: "# Jellyfin Desktop\n",
			want:   "Jellyfin Desktop",
		},
		{
			name: "the whole title of another", owner: "rancher-sandbox", repo: "rancher-desktop",
			readme: "# Rancher Desktop\n",
			want:   "Rancher Desktop",
		},
		{
			name: "a repository that only holds the releases, not confirmed", owner: "obsidianmd", repo: "obsidian-releases",
			files: []string{"obsidians-1.16.2.dmg"},
			want:  "obsidian-releases",
		},
		{
			name: "a title that only repeats the repository", owner: "imputnet", repo: "helium-macos",
			readme: "# helium-macos\n",
			files:  []string{"helium_0.7.1_arm64-macos.dmg"},
			want:   "helium-macos",
		},
		{
			name: "nothing but generic words is left", owner: "desktop", repo: "electron-app",
			files: []string{"Electron-1.dmg"},
			want:  "electron-app",
		},
		{
			name: "help", owner: "laurent22", repo: "joplin",
			readme: "<!-- toc -->\n\n# Help and documentation\n",
			want:   "joplin",
		},
		{
			name: "the owner as the title spells it", owner: "open-webui", repo: "desktop",
			readme: "# Open WebUI Desktop\n", files: []string{"open-webui-0.0.1.dmg"},
			want: "Open WebUI",
		},
		{
			name: "the owner in one word of the title", owner: "owncloud", repo: "client",
			readme: "# ownCloud Desktop Client\n", files: []string{"ownCloud-5.3.2.dmg"},
			want: "ownCloud",
		},
		{
			name: "the title spells the owner as the address does", owner: "signal", repo: "desktop",
			readme: "# The signal desktop\n",
			want:   "Signal",
		},
		{
			name: "a file that only begins with the same letters", owner: "acme", repo: "tool",
			readme: "# Zen\n", files: []string{"zenith-1.0.dmg", "ZENITH-1.0.dmg", "zen2.dmg", "ze"},
			want: "tool",
		},
		{
			name: "a file with another beginning", owner: "acme", repo: "tool",
			readme: "# Zen\n", files: []string{"a-zen-1.0.dmg"},
			want: "tool",
		},
		{
			name: "letters of another script that go on", owner: "acme", repo: "tool",
			readme: "# 微信\n", files: []string{"微信输入法.exe"},
			want: "tool",
		},
		{
			name: "a title that is a generic word", owner: "acme", repo: "desktop",
			readme: "# Desktop\n", files: []string{"desktop-1.0.dmg"},
			want: "Acme",
		},
		{
			name: "a platform is a generic word", owner: "acme", repo: "macOS",
			readme: "# macOS\n", files: []string{"macos.dmg"},
			want: "Acme",
		},
		{
			name: "a repository of generic words only", owner: "acme", repo: "desktop-app",
			want: "Acme",
		},
		{
			name: "an owner of a generic word only", owner: "desktop", repo: "desktop",
			want: "desktop",
		},
		{
			name: "the owner without its generic word", owner: "beeper-app", repo: "thing",
			readme: "# Beeper\n",
			want:   "Beeper",
		},
		{
			name: "the repository without two generic words", owner: "acme", repo: "wire-desktop-app",
			readme: "# Wire\n",
			want:   "Wire",
		},
		{
			name: "no readme", owner: "zen-browser", repo: "desktop",
			want: "Zen Browser",
		},
		{
			name: "an owner with a capital, and no readme", owner: "TurboWarp", repo: "desktop",
			want: "TurboWarp",
		},
		{
			name: "an empty readme", owner: "acme", repo: "obs-studio",
			readme: "\n",
			want:   "obs-studio",
		},
		{
			name: "a readme without a heading", owner: "acme", repo: "obs-studio",
			readme: "OBS Studio\n\n#### OBS Studio\n",
			want:   "obs-studio",
		},
		{
			name: "a heading of a picture alone", owner: "acme", repo: "tool",
			readme: "# ![Tool](logo.png)\n\n# Tool\n",
			want:   "tool",
		},
		{
			name: "a release file spells the repository with capitals", owner: "amosblomqvist", repo: "learnharness",
			readme: "![LearnHarness](banner.png)\n\n## How it works\n",
			files:  []string{"LearnHarness-0.9.3-arm64.dmg"},
			want:   "LearnHarness",
		},
		{
			name: "a repository with a capital keeps its own", owner: "acme", repo: "Learnharness",
			files: []string{"LearnHarness-0.9.3-arm64.dmg"},
			want:  "Learnharness",
		},
		{
			name: "the first file with a capital", owner: "acme", repo: "learnharness",
			files: []string{"learnharness-1.0-linux-x64.zip", "LearnHarness-1.0.dmg", "LEARNHARNESS-1.0.msi"},
			want:  "LearnHarness",
		},
		{
			name: "capitals and separators", owner: "obsproject", repo: "obs-studio",
			files: []string{"OBS-Studio-31.0.0-macOS-Apple.dmg"},
			want:  "OBS-Studio",
		},
		{
			name: "a file with the name and more words", owner: "acme", repo: "learnharness",
			files: []string{"LearnHarness-Desktop-1.0.dmg"},
			want:  "LearnHarness",
		},
		{
			name: "a file of a longer word", owner: "acme", repo: "learnharness",
			files: []string{"LearnHarnessd-0.9.3-arm64.dmg", "learnharnessd-0.9.3-linux-x64.zip"},
			want:  "learnharness",
		},
		{
			name: "files that are no program", owner: "acme", repo: "learnharness",
			files: []string{"LearnHarness-1.0-linux-x64.zip.sha256", "LearnHarness-1.0.dmg.sig", "LearnHarness-src-1.0.zip"},
			want:  "learnharness",
		},
		{
			name: "a confirmed title before the file", owner: "acme", repo: "learnharness",
			readme: "# Learn Harness\n", files: []string{"LearnHarness-1.0.dmg"},
			want: "Learn Harness",
		},
		{
			name: "no capital and no files", owner: "acme", repo: "learnharness",
			want: "learnharness",
		},
		{
			name: "names of signs alone", owner: "--", repo: "__",
			readme: "# ***\n",
			want:   "__",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			got := naming.Name(tc.owner, tc.repo, readme.Title([]byte(tc.readme)), productsOf(tc.files))

			assert.Equal(t, tc.want, got)
		})
	}
}

func productsOf(
	files []string,
) []string {
	var products []string
	for _, file := range files {
		asset := domain.ReleaseAsset{Name: file, Digest: "sha256:0"}
		for _, platform := range domain.AllOS() {
			pick, _ := picker.New().Pick("", []domain.ReleaseAsset{asset}, platform)
			products = append(products, pick.Product, pick.Asset.Name)
		}
	}
	return products
}
