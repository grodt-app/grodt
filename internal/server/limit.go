package server

// The request counts and the login failures per user name and address are per fixed
// one-minute window; the login failures per user name alone are per fixed one-hour window.
const (
	loginFailuresPerUsername     = 5
	loginFailuresPerUsernameHour = 50
	loginRequestsPerAddress      = 20
	setupRequestsPerAddress      = 5
)
