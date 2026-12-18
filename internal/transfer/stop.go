package transfer

import "slices"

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
