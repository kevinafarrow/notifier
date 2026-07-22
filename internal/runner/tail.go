package runner

// tailBuffer retains the last N lines added to it. It is not safe for concurrent
// use; each output stream owns its own buffer.
type tailBuffer struct {
	max   int
	lines []string
}

func newTailBuffer(max int) *tailBuffer {
	return &tailBuffer{max: max}
}

func (t *tailBuffer) add(s string) {
	if t.max <= 0 {
		return
	}
	t.lines = append(t.lines, s)
	if len(t.lines) > t.max {
		t.lines = t.lines[len(t.lines)-t.max:]
	}
}

func (t *tailBuffer) snapshot() []string {
	out := make([]string, len(t.lines))
	copy(out, t.lines)
	return out
}
