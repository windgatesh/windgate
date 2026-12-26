package icons

const plate = "M3.5 4h17A1.5 1.5 0 0 1 22 5.5v13a1.5 1.5 0 0 1-1.5 1.5h-17A1.5 1.5 0 0 1 2 18.5v-13A1.5 1.5 0 0 1 3.5 4z"

var shells = map[string]*Icon{
	"powershell": powerShell,
	"pwsh":       powerShell,
	"cmd":        drawn(plate + "M5.8 8.4L6.9 7.3L11.6 12L6.9 16.7L5.8 15.6L9.4 12z" + "M12.5 15h5v1.6h-5z"),
	"gitbash":    drawn("M12 1.6L22.4 12L12 22.4L1.6 12z" + "M12 5.3a1.7 1.7 0 1 0 0 3.4a1.7 1.7 0 1 0 0-3.4z" + "M12 15.3a1.7 1.7 0 1 0 0 3.4a1.7 1.7 0 1 0 0-3.4z" + "M16.4 10.3a1.7 1.7 0 1 0 0 3.4a1.7 1.7 0 1 0 0-3.4z" + "M11.2 9.4h1.6v1.8h1.3v1.6h-1.3v1.8h-1.6z"),
	"wsl":        brands["linux"].Icon,
}

var powerShell = drawn("M6.2 4h15.3a1.3 1.3 0 0 1 1.27 1.6l-3 13.2A1.6 1.6 0 0 1 18.2 20H2.8a1.3 1.3 0 0 1-1.27-1.6l3-13.2A1.6 1.6 0 0 1 6.2 4z" + "M8.4 7.4L13.8 11.9L7 16.6L6.1 15.3L11 11.9L7.4 8.7z" + "M12 15h4.8v1.5h-4.8z")

func drawn(path string) *Icon {
	return outlined(evenOdd(parsePath(path)))
}

func Shell(id string) *Icon {
	if icon := shells[id]; icon != nil {
		return icon
	}

	return Prompt
}
