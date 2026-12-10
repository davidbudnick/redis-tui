package types

// DetailSearchMsg fires when typing in the detail search pauses, then again with the scanned matches.
type DetailSearchMsg struct {
	Seq     int
	Query   string
	Matches []DetailMatch
	Scanned bool
	// Raw is the fully rendered detail body when the scan had to render pages not yet shown.
	Raw string
}

// DetailMatch is a search hit at a rune offset within one line of the unwrapped detail body.
type DetailMatch struct {
	Line   int
	Offset int
}
