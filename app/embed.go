// Package app — встроенная консоль SIL Cloud (без внешних CDN).
// Каталог app/static зашивается в бинарник на этапе сборки.
package app

import (
	"embed"
	"io/fs"
)

//go:embed static
var staticFS embed.FS

// Static возвращает FS с корнем в static/
// (index.html, style.css, cluster.css, utils.js, dialogs.js, app.js, cluster.js).
func Static() fs.FS {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err) // невозможно при корректной сборке: каталог зашит embed'ом
	}
	return sub
}
