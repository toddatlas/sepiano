package api

import (
	"errors"
	"net/http"

	"sepiano/deck"
)

// Nothing takes over the piano without asking (the owner, 2026-11-29: "If
// something is playing, when you go to play something else it should ask
// you the questions, never hijack automatically"). While the piano plays,
// is paused, or is loading or stopping a piece, a request to play something
// else (a piece, album or play list; an Up next item; an editor preview;
// voicing test notes) is refused with 409 and "playing": true, unless it
// says interrupt: the person chose "Play now". The app then asks, as it
// does before sending. Next, Previous, Replay and seeking move within what
// is playing, and Up next follows on by itself: those are not taking over.

var errPlaying = errors.New("the piano is playing: choose whether to stop it, play this next, or add it to Up next")

// VoicingPerformer marks voicing test notes in the deck's status.
const VoicingPerformer = "Voicing"

// mayStart says whether a request to play may go ahead now. `again` names
// the kind of thing that may replace itself without asking (an editor
// preview another preview, test notes other test notes: the person plays
// them again and again); "" for none.
func (s *Server) mayStart(interrupt bool, again string) error {
	if interrupt {
		return nil
	}
	st := s.Deck.Status()
	switch st.State {
	case deck.Playing, deck.Paused, deck.Loading, deck.Stopping:
		if again != "" && st.Piece != nil && st.Piece.Performer == again {
			return nil
		}
		return errPlaying
	}
	return nil
}

// failPlaying answers a request refused by mayStart.
func failPlaying(w http.ResponseWriter) {
	writeJSON(w, 409, map[string]any{"error": errPlaying.Error(), "playing": true})
}
