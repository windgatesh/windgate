package shell

var readlineShells = map[string]struct{}{"wsl": {}, "gitbash": {}}

type Profile struct {
	ID      string
	Name    string
	Command []string
}

func (profile Profile) Readline() bool {
	_, ok := readlineShells[profile.ID]
	return ok
}
