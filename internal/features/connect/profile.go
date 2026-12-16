package connect

// ProfileView is this installation's public identity. It carries no secrets.
type ProfileView struct {
	Protocol    string
	InstanceID  string
	URL         string
	Name        string
	Title       string
	Description string
	LogoURL     string
	Version     string
	Locale      string
}
