package view

// A screen that plays something reports how far it has got to whichever source offers
// ProgressVerb, as the person watching: {id, event, at (seconds), paused, session}. A source
// that keeps people's places (a media server) offers it; nothing else is assumed.
const (
	ProgressVerb = "media.progress"
	// GetVerb reads one item again, to see whether it was played elsewhere meanwhile.
	GetVerb = "media.get"
)

// PlayEvent is what happened in the player.
type PlayEvent string

const (
	// Playing began.
	PlayStart PlayEvent = "start"
	// Still playing, or paused: where it is now.
	PlayProgress PlayEvent = "progress"
	// Playing ended: where it stopped.
	PlayStop PlayEvent = "stop"
)
