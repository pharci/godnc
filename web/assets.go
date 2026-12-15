// Package web содержит файлы панели, которые встраиваются в Gateway при сборке.
package web

import "embed"

//go:embed index.html app.js styles.css
var Files embed.FS
