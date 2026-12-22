//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

// Dialogue is only held while the user inspects a step. Neither the project
// subscription nor launcher preferences should retain conversation text.
type Dialogue struct {
	StepID, Host, Issue string
	Loading             bool
	Round, Total        int
	At                  int64
	Messages            []DialogueMessage
}

type DialogueMessage struct {
	Role, Text string
	At         int64
}
