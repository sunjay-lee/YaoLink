// Package ui contains the Web and browser extension resources shipped with YaoLink.
package ui

import "embed"

// Files uses the same relative paths at build time and at runtime.
// Keep the allowlist explicit so local development files stay out of the binary.
//
//go:embed web/admin.html web/admin.js web/icons.js web/licenses.txt web/link.js web/logo.svg web/phone.html web/phone.js web/ui.css
//go:embed extension/LICENSE extension/account.js extension/manifest.json extension/metadata.js extension/player.js extension/playlist.js extension/worker.js
var Files embed.FS
