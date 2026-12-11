package assets

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed files/*
var files embed.FS

var (
	AppIconSVGBytes []byte
	MarkSVGBytes    []byte
	TrayIconPNG     []byte
	WindowIconPNG   []byte

	AppIconSVG *ui.SVG
	MarkSVG    *ui.SVG
)

func init() {
	var err error
	AppIconSVGBytes, err = files.ReadFile("files/app-icon.svg")
	if err == nil {
		AppIconSVG, _ = ui.ParseSVG(AppIconSVGBytes)
	}
	MarkSVGBytes, err = files.ReadFile("files/mark.svg")
	if err == nil {
		MarkSVG, _ = ui.ParseSVG(MarkSVGBytes)
	}
	TrayIconPNG, _ = files.ReadFile("files/tray-32.png")
	WindowIconPNG, _ = files.ReadFile("files/icon-64.png")
}
