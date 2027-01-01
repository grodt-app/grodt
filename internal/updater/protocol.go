// Package updater is Grodt's self-update: the updater container's release check, its socket protocol
// and the client Grodt uses, and the Docker Engine calls the swap is built on. It imports no other internal
// package.
//
// The JSON in this file is what both sides of the updater socket speak. It is additive only from now on: fields
// may be added, never removed or renamed.
package updater

import "time"

// SocketName is the name of the Unix socket the updater serves on, in the volume the two containers share.
const SocketName = "updater.sock"

// StatusName is the name of the file the updater keeps its Status in, in that volume.
const StatusName = "status.json"

// Status is the updater's answer to GET /v1/status and POST /v1/check, and to an accepted POST /v1/update.
type Status struct {
	Running    string     `json:"running"`
	Latest     *string    `json:"latest"`
	CheckedAt  *time.Time `json:"checkedAt"`
	CheckError *string    `json:"checkError"`
	Updating   bool       `json:"updating"`
	Compose    bool       `json:"compose"`
	Last       *Result    `json:"last"`
}

// Result is one finished update attempt, as the swapper reports it.
type Result struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	Message string    `json:"message"`
	Logs    string    `json:"logs"`
}

// The outcomes of an update attempt.
const (
	Updated    = "updated"
	RolledBack = "rolled_back"
	Failed     = "failed"
)

// Refusal is the body of a 409: why an update was refused.
type Refusal struct {
	Message string `json:"message"`
}
