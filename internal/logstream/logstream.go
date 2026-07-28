package logstream

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/model"
)

const (
	Boot        = "boot"
	System      = "system"
	Kernel      = "kernel"
	Agent       = "agent"
	Application = "application"
	Audit       = "audit"

	OutputPrettyJSONL = "pretty-jsonl"
	OutputJSONL       = "jsonl"
	OutputText        = "text"
)

type Event struct {
	Time       time.Time      `json:"time,omitempty"`
	ObservedAt time.Time      `json:"observed_at,omitempty"`
	Level      string         `json:"level,omitempty"`
	Channel    string         `json:"channel"`
	Source     string         `json:"source,omitempty"`
	Message    string         `json:"message"`
	Reference  string         `json:"reference,omitempty"`
	Provider   string         `json:"provider,omitempty"`
	Instance   string         `json:"instance,omitempty"`
	NativeID   string         `json:"native_id,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

type Request struct {
	Instance model.Object
	Channel  string
	Since    *time.Time
	Follow   bool
	Limit    int
	Output   string
}

type Renderer interface {
	Render(Event) error
}

func NewRenderer(output string, stdout io.Writer) (Renderer, error) {
	switch output {
	case "", OutputPrettyJSONL, OutputJSONL:
		return JSONLRenderer{stdout: stdout}, nil
	case OutputText:
		return TextRenderer{stdout: stdout}, nil
	default:
		return nil, fmt.Errorf("unknown log output %q", output)
	}
}

type JSONLRenderer struct {
	stdout io.Writer
}

func (renderer JSONLRenderer) Render(event Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(renderer.stdout, string(data))
	return err
}

type TextRenderer struct {
	stdout io.Writer
}

func (renderer TextRenderer) Render(event Event) error {
	prefix := event.Channel
	if event.Level != "" {
		prefix += "/" + event.Level
	}
	if event.Source != "" {
		prefix += " " + event.Source
	}
	message := strings.ReplaceAll(event.Message, "\n", "\\n")
	if !event.Time.IsZero() {
		_, err := fmt.Fprintf(renderer.stdout, "%s %s %s\n", event.Time.Format(time.RFC3339), prefix, message)
		return err
	}
	_, err := fmt.Fprintf(renderer.stdout, "%s %s\n", prefix, message)
	return err
}

func SupportedChannel(object model.Object, channel string) bool {
	for _, candidate := range object.LogChannels {
		if candidate == channel {
			return true
		}
	}
	return false
}
