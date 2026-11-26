package panel

import "embed"

//go:embed page.html app.js
var files embed.FS

func Read(name string) ([]byte, error) {
	return files.ReadFile(name)
}
