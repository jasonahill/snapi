package logtui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/authenticity-labs/snapi/internal/model"
)

func TestExitKeysQuit(t *testing.T) {
	for _, key := range []string{"esc", "q", "ctrl+c"} {
		ctx, cancel := context.WithCancel(context.Background())
		state := modelState{
			ctx:     ctx,
			cancel:  cancel,
			members: []model.Object{{ID: "auth-01"}},
			lines:   map[string][]string{},
			errors:  map[string]string{},
			done:    map[string]bool{},
		}

		_, command := state.Update(keyMsg(key))
		if command == nil {
			t.Fatalf("%s did not return quit command", key)
		}
	}
}

func keyMsg(key string) tea.KeyMsg {
	switch key {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "q":
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	default:
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
}
