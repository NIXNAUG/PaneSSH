package app

import (
	"github.com/egoist/mygo/ui"
	"panessh/internal/remote/sftpsvc"
	"panessh/internal/ui/fileicons"
	"panessh/internal/ui/kit"
)

func entryIcon(e sftpsvc.Entry) *fileicons.Icon {
	return fileicons.Lookup(e.Name, e.IsDir)
}

// fileImage preserves the artwork's colors, including in selected rows.
// The adjacent file name supplies the accessible text.
func fileImage(c *ui.Context, icon *fileicons.Icon, size float32) {
	src := icon.Light
	if kit.Tokens(c).Dark {
		src = icon.Dark
	}
	ui.Image(c, src).Size(size, size).Shrink(0)
}

func fileMenuEntry(name string, isDir bool) kit.MenuEntry {
	icon := fileicons.Lookup(name, isDir)
	return kit.MenuEntry{Image: icon.Light, DarkImage: icon.Dark, Label: shownName(name)}
}
