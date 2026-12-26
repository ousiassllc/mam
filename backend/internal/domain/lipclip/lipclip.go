// Package lipclip is the rule by which Lip Sync gives a spoken line to a clip. The sync of the cut to the sound
// follows it too, so that moving a cut point takes no line from Lip Sync.
package lipclip

// Tolerance is how far a line may run past the end of the clip it is lip-synced to, or start before it.
const Tolerance = 0.1

// Of is the clip of a line from start to end: the first of n clips whose span holds its start (-1: none). crosses
// reports that the line runs over the end of that clip.
func Of(n int, span func(i int) (from, length float64), start, end float64) (clip int, crosses bool) {
	for i := range n {
		if from, length := span(i); start >= from-Tolerance && start < from+length {
			return i, end > from+length+Tolerance
		}
	}
	return -1, false
}
