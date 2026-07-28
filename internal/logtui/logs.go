package logtui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/authenticity-labs/snapi/internal/logstream"
	"github.com/authenticity-labs/snapi/internal/model"
)

const maxLines = 200

type Runner func(context.Context, model.Object, io.Writer) error

type eventMsg struct {
	member string
	event  logstream.Event
}

type errorMsg struct {
	member string
	err    error
}

type doneMsg struct {
	member string
}

type modelState struct {
	ctx     context.Context
	cancel  context.CancelFunc
	title   string
	members []model.Object
	lines   map[string][]string
	errors  map[string]string
	done    map[string]bool
	width   int
	height  int
}

func Run(ctx context.Context, title string, members []model.Object, runner Runner) error {
	runCtx, cancel := context.WithCancel(ctx)
	state := modelState{
		ctx:     runCtx,
		cancel:  cancel,
		title:   title,
		members: members,
		lines:   map[string][]string{},
		errors:  map[string]string{},
		done:    map[string]bool{},
	}

	program := tea.NewProgram(state, tea.WithContext(runCtx))
	var wait sync.WaitGroup
	for _, member := range members {
		member := member
		wait.Add(1)
		go func() {
			defer wait.Done()
			runMember(runCtx, program, member, runner)
		}()
	}
	go func() {
		wait.Wait()
		program.Send(doneMsg{})
	}()

	_, err := program.Run()
	cancel()
	return err
}

func runMember(ctx context.Context, program *tea.Program, member model.Object, runner Runner) {
	reader, writer := io.Pipe()
	scanDone := make(chan struct{})

	go func() {
		defer close(scanDone)
		scanner := bufio.NewScanner(reader)
		for scanner.Scan() {
			var event logstream.Event
			if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
				program.Send(eventMsg{member: member.ID, event: logstream.Event{
					Channel: "internal",
					Level:   "error",
					Message: scanner.Text(),
				}})
				continue
			}
			program.Send(eventMsg{member: member.ID, event: event})
		}
		if err := scanner.Err(); err != nil {
			program.Send(errorMsg{member: member.ID, err: err})
		}
	}()

	err := runner(ctx, member, writer)
	if err != nil {
		_ = writer.CloseWithError(err)
		program.Send(errorMsg{member: member.ID, err: err})
	} else {
		_ = writer.Close()
	}
	<-scanDone
	program.Send(doneMsg{member: member.ID})
}

func (state modelState) Init() tea.Cmd {
	return nil
}

func (state modelState) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "q", "ctrl+c":
			state.cancel()
			return state, tea.Quit
		}
	case tea.WindowSizeMsg:
		state.width = msg.Width
		state.height = msg.Height
	case eventMsg:
		line := formatEvent(msg.event)
		state.lines[msg.member] = append(state.lines[msg.member], line)
		if len(state.lines[msg.member]) > maxLines {
			state.lines[msg.member] = state.lines[msg.member][len(state.lines[msg.member])-maxLines:]
		}
	case errorMsg:
		if msg.err != nil {
			state.errors[msg.member] = msg.err.Error()
		}
	case doneMsg:
		if msg.member == "" {
			if state.allDone() {
				return state, tea.Quit
			}
			return state, nil
		}
		state.done[msg.member] = true
		if state.allDone() {
			return state, tea.Quit
		}
	}
	return state, nil
}

func (state modelState) View() string {
	width := state.width
	if width <= 0 {
		width = 100
	}
	height := state.height
	if height <= 0 {
		height = 30
	}

	var builder strings.Builder
	builder.WriteString(state.title)
	builder.WriteString("  [esc/q/ctrl+c exits]\n\n")

	columns := 1
	if width >= 100 && len(state.members) > 1 {
		columns = 2
	}
	paneWidth := width / columns
	paneHeight := max(5, (height-3)/((len(state.members)+columns-1)/columns))

	for index := 0; index < len(state.members); index += columns {
		rows := make([][]string, 0, columns)
		for column := 0; column < columns && index+column < len(state.members); column++ {
			rows = append(rows, state.renderPane(state.members[index+column], paneWidth, paneHeight))
		}
		for row := 0; row < paneHeight; row++ {
			for column, pane := range rows {
				if column > 0 {
					builder.WriteString("  ")
				}
				builder.WriteString(padRight(pane[row], paneWidth))
			}
			builder.WriteByte('\n')
		}
	}
	return builder.String()
}

func (state modelState) renderPane(member model.Object, width int, height int) []string {
	header := member.ID
	if state.done[member.ID] {
		header += " [done]"
	}
	if err := state.errors[member.ID]; err != "" {
		header += " [error: " + err + "]"
	}
	lines := []string{truncate("["+header+"]", width)}

	bodyHeight := height - 1
	memberLines := state.lines[member.ID]
	if len(memberLines) > bodyHeight {
		memberLines = memberLines[len(memberLines)-bodyHeight:]
	}
	for _, line := range memberLines {
		lines = append(lines, truncate(line, width))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
}

func (state modelState) allDone() bool {
	for _, member := range state.members {
		if !state.done[member.ID] {
			return false
		}
	}
	return len(state.members) > 0
}

func formatEvent(event logstream.Event) string {
	parts := []string{}
	if !event.Time.IsZero() {
		parts = append(parts, event.Time.Format("15:04:05"))
	}
	if event.Level != "" {
		parts = append(parts, event.Level)
	}
	if event.Source != "" {
		parts = append(parts, event.Source)
	}
	parts = append(parts, event.Message)
	return strings.Join(parts, " ")
}

func truncate(value string, width int) string {
	if width <= 1 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	return string(runes[:width-1]) + "…"
}

func padRight(value string, width int) string {
	runes := []rune(value)
	if len(runes) >= width {
		return truncate(value, width)
	}
	return value + strings.Repeat(" ", width-len(runes))
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func DebugView(events []logstream.Event) string {
	state := modelState{members: []model.Object{{ID: "debug"}}, lines: map[string][]string{}, errors: map[string]string{}, done: map[string]bool{}, width: 80, height: 10}
	for _, event := range events {
		state.lines["debug"] = append(state.lines["debug"], fmt.Sprint(formatEvent(event)))
	}
	return state.View()
}
