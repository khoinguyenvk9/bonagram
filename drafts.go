package main

// Unsent text is kept per chat while the app runs (model.drafts); here it outlives it: written when the app ends
// (Ctrl+Q, a closed terminal, a signal), read at the next start.
// shortcut: a kill -9 or a power cut loses what was typed since the start; write on every pause if that happens.

import (
	"encoding/json"
	"os"
)

const draftsFile = "drafts.json" // in the config folder: chat#topic → text

// loadDrafts never fails: without a readable file there are no drafts. The map is never nil.
func loadDrafts(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &out) != nil || out == nil {
		return map[string]string{}
	}
	return out
}

// saveDrafts writes the drafts, the text in the box included; with none the file goes.
func (m *model) saveDrafts(path string) error {
	m.keepDraft()
	if len(m.drafts) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(m.drafts)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
