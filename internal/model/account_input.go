package model

// UserInput is the validated administrator command, distinct from a credential row.
type UserInput struct {
	// Roles is authoritative when supplied; Role supports legacy single-role clients.
	Roles                       []string
	Name, Email, Role, Password string
	Active                      bool
}

// ProfileInput is the current user's requested profile and credential change.
type ProfileInput struct{ Name, Email, JobTitle, CurrentPassword, NewPassword string }
