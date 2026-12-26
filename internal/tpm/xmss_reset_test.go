package tpm

// resetXMSSStateForTest clears the package-level XMSS verifier state (the
// seen-index watermark and cached attestors) so repeated -count runs start from
// a clean verifier. Tests are sequential in this package, so clearing the maps
// at test start is safe; the maps are guarded by their respective mutexes.
func resetXMSSStateForTest() {
	xmssSeenMutex.Lock()
	xmssSeenIndex = map[string]uint64{}
	xmssSeenQuotes = map[string]string{}
	xmssSeenMutex.Unlock()

	attestorMutex.Lock()
	for id := range attestors {
		delete(attestors, id)
	}
	attestorMutex.Unlock()

	cacheMutex.Lock()
	for id := range quoteCache {
		delete(quoteCache, id)
	}
	cacheMutex.Unlock()
}
