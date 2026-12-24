package live

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// Wire event kinds.
const (
	KindCell   = "cell"
	KindSwap   = "swap"
	KindOps    = "ops"
	KindReset  = "reset"
	KindReady  = "ready"
	KindResync = "resync"
	KindDev    = "dev"
	KindToken  = "token"
)

// Why a resync ended a session; the page's onSessionEnd hook receives it.
const (
	// ReasonLost: the server no longer holds the session or cannot catch it up.
	ReasonLost = "lost"
	// ReasonOverflow: the page could not keep up with its events.
	ReasonOverflow = "overflow"
	// ReasonRevoked: the app ended the session with World.EndSessions.
	ReasonRevoked = "revoked"
	// ReasonMaxAge: the session outlived WithMaxSessionAge.
	ReasonMaxAge = "max-age"
	// ReasonRefused: WithAdmit refused the session's connect.
	ReasonRefused = "refused"
)

// resyncBody is the body of a resync frame naming why the session ended.
func resyncBody(reason string) []byte {
	b, _ := json.Marshal(struct {
		Reason string `json:"reason"`
	}{reason})
	return b
}

// version orders value-shaped events of one topic when offers interleave.
type event struct {
	kind    string
	topic   string
	body    jsontext.Value // marshaled {"v":…} or {"html":"…"}
	version uint64
}

type commandRequest struct {
	SID    string         `json:"sid"`
	Action string         `json:"action"`
	Args   jsontext.Value `json:"args"`
	Submit string         `json:"submit,omitempty"`
	// Page reports the address after an ordinary GET, without executing a command.
	Page string `json:"page,omitempty"`
	// Subscribe, sent with no action, maps collection topics to the version the page holds.
	Subscribe map[string]int64 `json:"subscribe,omitempty"`
	// Unsubscribe, sent with no action, names cell, region and collection topics the page no longer uses.
	Unsubscribe []string `json:"unsubscribe,omitempty"`
}
