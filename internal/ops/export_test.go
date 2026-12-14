package ops

// CaseLines returns the script lines of every builtin golden case, which
// between them call every mutating op.
func CaseLines() []string {
	var lines []string
	for _, c := range builtinCases {
		lines = append(lines, c.lines...)
	}
	return lines
}
