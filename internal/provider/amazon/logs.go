package amazon

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/logstream"
	"github.com/authenticity-labs/snapi/internal/model"
)

func Logs(ctx context.Context, request logstream.Request, stdout io.Writer) error {
	if request.Instance.InstanceType == "cloudwatch.log-group" && request.Channel == logstream.Application {
		return TailLogs(ctx, request, stdout)
	}
	if request.Channel != logstream.Boot {
		return fmt.Errorf("log channel %q is not implemented for %s:%s", request.Channel, request.Instance.Provider, request.Instance.ID)
	}
	return BootLogs(ctx, request, stdout)
}

func TailLogs(ctx context.Context, request logstream.Request, stdout io.Writer) error {
	renderer, err := logstream.NewRenderer(request.Output, stdout)
	if err != nil {
		return err
	}

	args := appendProfile(
		request.Instance.Profile,
		"logs", "tail", request.Instance.Reference,
		"--region", request.Instance.Region,
		"--format", "detailed",
	)
	if request.Follow {
		args = append(args, "--follow")
	}
	command := exec.CommandContext(ctx, "aws", args...)
	command.Env = os.Environ()

	pipe, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	command.Stderr = os.Stderr

	if err := command.Start(); err != nil {
		return fmt.Errorf("tail logs for %q: %w", request.Instance.ID, err)
	}

	scanner := bufio.NewScanner(pipe)
	index := 0
	for scanner.Scan() {
		line := strings.TrimSpace(stripANSI(scanner.Text()))
		if line == "" {
			continue
		}
		event := logstream.Event{
			ObservedAt: time.Now().UTC(),
			Level:      inferLogLevel(line),
			Channel:    logstream.Application,
			Source:     "cloudwatch.logs-tail",
			Message:    line,
			Reference:  request.Instance.Provider + ":" + request.Instance.ID,
			Provider:   request.Instance.Provider,
			Instance:   request.Instance.ID,
			NativeID:   nativeLogID(request.Instance.Reference, index, line),
		}
		if err := renderer.Render(event); err != nil {
			_ = command.Process.Kill()
			return err
		}
		index++
		if request.Limit > 0 && index >= request.Limit {
			_ = command.Process.Kill()
			break
		}
	}
	if err := scanner.Err(); err != nil {
		_ = command.Process.Kill()
		return err
	}
	if err := command.Wait(); err != nil && request.Limit == 0 {
		return fmt.Errorf("tail logs for %q: %w", request.Instance.ID, err)
	}
	return nil
}

func BootLogs(ctx context.Context, request logstream.Request, stdout io.Writer) error {
	output, err := runAWSForObject(
		ctx,
		request.Instance,
		"ec2", "get-console-output",
		"--region", request.Instance.Region,
		"--instance-id", request.Instance.Reference,
		"--latest",
		"--output", "json",
	)
	if err != nil {
		return fmt.Errorf("read boot logs for %q: %w", request.Instance.ID, err)
	}

	var response struct {
		InstanceID string    `json:"InstanceId"`
		Timestamp  time.Time `json:"Timestamp"`
		Output     string    `json:"Output"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return fmt.Errorf("decode boot logs for %q: %w", request.Instance.ID, err)
	}

	renderer, err := logstream.NewRenderer(request.Output, stdout)
	if err != nil {
		return err
	}

	lines := consoleLines(response.Output)
	if request.Limit > 0 && len(lines) > request.Limit {
		lines = lines[len(lines)-request.Limit:]
	}
	for index, line := range lines {
		event := logstream.Event{
			Time:       response.Timestamp,
			ObservedAt: time.Now().UTC(),
			Level:      inferLogLevel(line),
			Channel:    logstream.Boot,
			Source:     "ec2.console",
			Message:    line,
			Reference:  request.Instance.Provider + ":" + request.Instance.ID,
			Provider:   request.Instance.Provider,
			Instance:   request.Instance.ID,
			NativeID:   nativeLogID(response.InstanceID, index, line),
		}
		if err := renderer.Render(event); err != nil {
			return err
		}
	}
	return nil
}

func consoleLines(output string) []string {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	output = strings.ReplaceAll(output, "\r", "\n")
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(stripANSI(line))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func inferLogLevel(line string) string {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "error"), strings.Contains(lower, "failed"), strings.Contains(lower, "panic"):
		return "error"
	case strings.Contains(lower, "warn"):
		return "warn"
	default:
		return "info"
	}
}

func nativeLogID(instanceID string, index int, line string) string {
	hash := sha1.Sum([]byte(fmt.Sprintf("%s:%d:%s", instanceID, index, line)))
	return hex.EncodeToString(hash[:])
}

func stripANSI(value string) string {
	var builder strings.Builder
	inEscape := false
	for index := 0; index < len(value); index++ {
		char := value[index]
		if inEscape {
			if char >= '@' && char <= '~' {
				inEscape = false
			}
			continue
		}
		if char == 0x1b {
			inEscape = true
			continue
		}
		builder.WriteByte(char)
	}
	return builder.String()
}

func AvailableLogChannels(object model.Object) []string {
	if object.Provider == "amazon" && object.EntityType == "compute" && object.EntityClass == "instance" {
		return append([]string(nil), object.LogChannels...)
	}
	return nil
}
