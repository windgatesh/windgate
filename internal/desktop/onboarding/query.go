package onboarding

func (intro *Intro) Step() int { return intro.step }

func (intro *Intro) Leaving() bool { return !intro.leaveAt.IsZero() }

func (intro *Intro) ClickTheme(index int) { intro.themes.Click(index) }

func (intro *Intro) ClickNext() { intro.next.Click() }

func (intro *Intro) SetPasswords(pass, confirm string) {
	intro.password.SetText(pass)
	intro.confirm.SetText(confirm)
}

func (intro *Intro) PasswordError() string { return intro.passErr }

func (intro *Intro) TypeServer(address string) { intro.address.SetText(address) }
