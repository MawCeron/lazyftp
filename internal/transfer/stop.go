package transfer

import (
	"slices"
	"time"
)

func (m *Manager) track(part string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.parts == nil {
		m.parts = map[string]struct{}{}
	}
	m.parts[part] = struct{}{}
}

func (m *Manager) untrack(part string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.parts, part)
}

// Leftovers are the partial files of the transfers still in progress, which a
// stop that gives up may leave behind. A remote one is marked as such.
func (m *Manager) Leftovers() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	parts := make([]string, 0, len(m.parts))
	for part := range m.parts {
		parts = append(parts, part)
	}
	slices.Sort(parts)
	return parts
}

// Stop cancels every job and waits, up to timeout, for each to delete its
// partial file. It returns what may still be left behind. It blocks, so it
// belongs in a command, never in Update.
func (m *Manager) Stop(timeout time.Duration) []string {
	for _, j := range m.Jobs() {
		m.Cancel(j.ID)
	}
	deadline := time.Now().Add(timeout)
	for m.Active() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	return m.Leftovers()
}
