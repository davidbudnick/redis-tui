package types

// DetailSearchMsg fires when typing in the detail search pauses, then again with the scanned matches.
type DetailSearchMsg struct {
	Seq     int
	Query   string
	Matches []DetailMatch
	Scanned bool
}

// DetailMatch is a search hit at a rune offset within one line of the unwrapped detail body.
type DetailMatch struct {
	Line   int
	Offset int
}
