package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/authenticity-labs/snapi/internal/actions"
	"github.com/authenticity-labs/snapi/internal/buildscript"
	"github.com/authenticity-labs/snapi/internal/cache"
	"github.com/authenticity-labs/snapi/internal/cloudflared"
	"github.com/authenticity-labs/snapi/internal/completion"
	"github.com/authenticity-labs/snapi/internal/connect"
	"github.com/authenticity-labs/snapi/internal/discovery"
	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/logstream"
	"github.com/authenticity-labs/snapi/internal/logtui"
	"github.com/authenticity-labs/snapi/internal/model"
	"github.com/authenticity-labs/snapi/internal/platformauth"
	"github.com/authenticity-labs/snapi/internal/provider/amazon"
	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
	"github.com/authenticity-labs/snapi/internal/runtimecheck"
	"github.com/authenticity-labs/snapi/internal/target"
	"github.com/authenticity-labs/snapi/internal/transport"
)

const bootstrapSchemaVersion = 1
const discoveryVersion = 1

func Run(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: snapi <logon|organizations|logoff> [--registry <url>] | snapi <provider>:<resource> [action] | snapi local register <runtime> [--env <file>] | snapi local:<server>.<environment>.<type>-<instance> <action> | snapi cloudflare:<name>.tunnel <register|start|stop|restart|status|logs|unregister>")
	}

	switch args[0] {
	case "logon", "organizations", "logoff", "logout":
		return runPlatform(ctx, args, stdout)
	case "_transport":
		return transport.Run(ctx, args[1:], stdin, stdout, stderr)

	case "_complete":
		return printCompletion(ctx, args[1:], stdout)

	case "completion":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi completion <zsh|bash>")
		}
		switch args[1] {
		case "zsh":
			fmt.Fprint(stdout, completion.Zsh())
		case "bash":
			fmt.Fprint(stdout, completion.Bash())
		default:
			return fmt.Errorf("unsupported shell %q", args[1])
		}
		return nil

	case "discover":
		if err := completion.EnsureInstalled(); err != nil {
			fmt.Fprintln(stderr, "snapi: autocomplete installation warning:", err)
		}
		return printDiscovery(ctx, stdout)
	}

	if err := completion.EnsureInstalled(); err != nil {
		fmt.Fprintln(stderr, "snapi: autocomplete installation warning:", err)
	}

	if strings.EqualFold(args[0], "local") {
		if len(args) >= 2 && args[1] == "register" {
			return runLocalRegister(ctx, args, stdout)
		}
		return fmt.Errorf("usage: snapi local register <absolute-path-to-runtime> [--env <file>]")
	}
	if strings.HasPrefix(strings.ToLower(args[0]), "local:") {
		return runLocal(ctx, args, stdin, stdout, stderr)
	}
	if _, err := cloudflared.ParseReference(args[0]); err == nil {
		return runCloudflaredService(ctx, args, stdin, stdout, stderr)
	}

	targetValue, err := target.Parse(args[0])
	if err != nil {
		return err
	}

	action := ""
	flavor := ""
	actionArgs := []string{}

	for index := 1; index < len(args); index++ {
		if action != "" {
			actionArgs = append(actionArgs, args[index])
			continue
		}
		switch args[index] {
		case "--flavor":
			index++
			if index >= len(args) {
				return fmt.Errorf("--flavor requires a value")
			}
			flavor = args[index]

		default:
			if strings.HasPrefix(args[index], "-") {
				return fmt.Errorf("unknown parameter %q", args[index])
			}
			if action != "" {
				return fmt.Errorf("unexpected argument %q", args[index])
			}
			action = args[index]
		}
	}

	object, err := discovery.Find(ctx, targetValue.Namespace, targetValue.Resource)
	if err != nil {
		return err
	}

	if action == "" {
		action = object.DefaultAction
	}
	if action == "" {
		return fmt.Errorf("%s has no default action", args[0])
	}
	switch action {
	case actions.Connect:
		return connect.Launch(ctx, object, args[0], flavor, stdin, stdout, stderr)
	case actions.Logs:
		return runLogs(ctx, object, actionArgs, stdout, stderr)
	case actions.Describe, actions.Status, actions.Diagnostics, actions.Start, actions.Stop, actions.Restart:
		return runObjectAction(ctx, object, action, stdout)
	default:
		return fmt.Errorf("action %q is not implemented", action)
	}
}

func runLogs(ctx context.Context, object model.Object, args []string, stdout io.Writer, stderr io.Writer) error {
	if len(object.LogChannels) == 0 {
		return fmt.Errorf("%s:%s has no available log channels", object.Provider, object.ID)
	}

	request := logstream.Request{
		Instance: object,
		Follow:   true,
		Output:   logstream.OutputPrettyJSONL,
	}
	outputExplicit := false

	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--output":
			index++
			if index >= len(args) {
				return fmt.Errorf("--output requires a value")
			}
			request.Output = args[index]
			outputExplicit = true
		case "--limit":
			index++
			if index >= len(args) {
				return fmt.Errorf("--limit requires a value")
			}
			var limit int
			if _, err := fmt.Sscanf(args[index], "%d", &limit); err != nil || limit < 0 {
				return fmt.Errorf("--limit requires a non-negative integer")
			}
			request.Limit = limit
		case "--follow":
			request.Follow = true
		case "--no-follow":
			request.Follow = false
		case "--since":
			index++
			if index >= len(args) {
				return fmt.Errorf("--since requires a value")
			}
			// Parsed by future streaming providers. Boot logs are finite snapshots.
		default:
			if strings.HasPrefix(args[index], "-") {
				return fmt.Errorf("unknown logs parameter %q", args[index])
			}
			if request.Channel != "" {
				return fmt.Errorf("unexpected logs argument %q", args[index])
			}
			request.Channel = args[index]
		}
	}

	if request.Channel == "" {
		for _, channel := range object.LogChannels {
			fmt.Fprintln(stdout, channel)
		}
		return nil
	}
	if !logstream.SupportedChannel(object, request.Channel) {
		return fmt.Errorf("log channel %q is not available for %s:%s", request.Channel, object.Provider, object.ID)
	}

	if object.EntityType == actions.EntityCompute && object.EntityClass == actions.ClassGroup {
		return runGroupLogs(ctx, object, request, stdout, stderr, outputExplicit)
	}

	if object.Provider == "amazon" &&
		object.EntityType == actions.EntityCompute &&
		object.EntityClass == actions.ClassInstance {
		return amazon.Logs(ctx, request, stdout)
	}
	return fmt.Errorf("logs are not implemented for %s:%s", object.Provider, object.ID)
}

func runGroupLogs(ctx context.Context, group model.Object, request logstream.Request, stdout io.Writer, stderr io.Writer, outputExplicit bool) error {
	if len(group.Members) == 0 {
		return fmt.Errorf("%s:%s has no resolved members", group.Provider, group.ID)
	}

	members, err := resolvedGroupMembers(group)
	if err != nil {
		return err
	}

	if shouldUseLogTUI(stdout, request, outputExplicit) {
		title := fmt.Sprintf("%s:%s logs %s", group.Provider, group.ID, request.Channel)
		return logtui.Run(ctx, title, members, func(ctx context.Context, member model.Object, writer io.Writer) error {
			memberRequest := request
			memberRequest.Instance = member
			memberRequest.Output = logstream.OutputJSONL
			return runMemberLogs(ctx, member, memberRequest, writer)
		})
	}

	successes := 0
	for _, member := range members {
		if !logstream.SupportedChannel(member, request.Channel) {
			fmt.Fprintf(stderr, "snapi: %s:%s: log channel %q is not available\n", member.Provider, member.ID, request.Channel)
			continue
		}
		memberRequest := request
		memberRequest.Instance = member
		if err := runMemberLogs(ctx, member, memberRequest, stdout); err != nil {
			fmt.Fprintf(stderr, "snapi: %s:%s: %v\n", member.Provider, member.ID, err)
			continue
		}
		successes++
	}
	if successes == 0 {
		return fmt.Errorf("logs failed for all %d members of %s:%s", len(members), group.Provider, group.ID)
	}
	return nil
}

func runMemberLogs(ctx context.Context, member model.Object, request logstream.Request, stdout io.Writer) error {
	switch {
	case member.Provider == "amazon" &&
		member.EntityType == actions.EntityCompute &&
		member.EntityClass == actions.ClassInstance:
		return amazon.Logs(ctx, request, stdout)
	default:
		return fmt.Errorf("logs are not implemented")
	}
}

func shouldUseLogTUI(stdout io.Writer, request logstream.Request, outputExplicit bool) bool {
	if outputExplicit || !request.Follow || request.Output != logstream.OutputPrettyJSONL {
		return false
	}
	file, ok := stdout.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func resolvedGroupMembers(group model.Object) ([]model.Object, error) {
	graph, err := cache.LoadObjectGraph()
	if err != nil {
		return nil, err
	}

	memberSet := map[string]struct{}{}
	for _, member := range group.Members {
		memberSet[member] = struct{}{}
	}

	var members []model.Object
	for _, object := range graph.Objects {
		if object.Namespace != group.Namespace || object.Provider != group.Provider {
			continue
		}
		if _, ok := memberSet[object.ID]; ok &&
			object.EntityType == actions.EntityCompute &&
			object.EntityClass == actions.ClassInstance {
			members = append(members, object)
		}
	}
	if len(members) == 0 {
		return nil, fmt.Errorf("%s:%s has no resolved member instances in cache", group.Provider, group.ID)
	}
	return members, nil
}

func bootstrap(ctx context.Context, stdout io.Writer, stderr io.Writer) error {
	install, err := completion.EnsureInstalledResult()
	if err != nil {
		return err
	}
	if install.Changed {
		fmt.Fprintln(stdout, "Installing shell integration...")
		fmt.Fprintln(stdout, "✓ Completion installed.")
	}

	discoveryRequired := true
	if graph, err := cache.LoadObjectGraph(); err == nil && cache.ObjectGraphFresh(graph) {
		discoveryRequired = false
	}

	var lastDiscovery time.Time
	if discoveryRequired {
		fmt.Fprintln(stdout, "Discovering...")
		graph, err := discovery.All(ctx, true)
		if err != nil {
			return err
		}
		lastDiscovery = graph.GeneratedAt
		fmt.Fprintln(stdout, "✓ Discovery complete.")
	} else if graph, err := cache.LoadObjectGraph(); err == nil {
		lastDiscovery = graph.GeneratedAt
	}

	completionVersion := install.Version
	if completionVersion == "" {
		if state, err := cache.LoadBootstrapState(); err == nil {
			completionVersion = state.CompletionVersion
		}
	}
	if err := cache.SaveBootstrapState(model.BootstrapState{
		SchemaVersion:     bootstrapSchemaVersion,
		CompletionVersion: completionVersion,
		DiscoveryVersion:  discoveryVersion,
		LastDiscovery:     lastDiscovery,
	}); err != nil {
		return err
	}

	if install.Changed {
		fmt.Fprintln(stdout, "Please begin a new shell session to continue.")
	}

	_ = stderr
	return nil
}

func printCompletion(ctx context.Context, words []string, stdout io.Writer) error {
	values, err := completion.Candidates(ctx, words)
	if err != nil {
		return err
	}

	for _, value := range values {
		fmt.Fprintln(stdout, value)
	}
	return nil
}

func printDiscovery(ctx context.Context, stdout io.Writer) error {
	graph, err := discovery.All(ctx, true)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(graph)
}

func printObject(object model.Object, stdout io.Writer) error {
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(object)
}

func runObjectAction(ctx context.Context, object model.Object, action string, stdout io.Writer) error {
	if object.EntityType == actions.EntityCompute && object.EntityClass == actions.ClassGroup {
		return runGroupObjectAction(ctx, object, action, stdout)
	}

	return runMemberObjectAction(ctx, object, action, stdout)
}

func runGroupObjectAction(ctx context.Context, group model.Object, action string, stdout io.Writer) error {
	if action == actions.Describe {
		return printObject(group, stdout)
	}
	if !contains(group.Actions, action) {
		return fmt.Errorf("action %q is not available for %s:%s", action, group.Provider, group.ID)
	}

	members, err := resolvedGroupMembers(group)
	if err != nil {
		return err
	}
	successes := 0
	for _, member := range members {
		if !contains(member.Actions, action) {
			continue
		}
		if err := runMemberObjectAction(ctx, member, action, stdout); err != nil {
			return fmt.Errorf("%s:%s %s: %w", member.Provider, member.ID, action, err)
		}
		successes++
	}
	if successes == 0 {
		return fmt.Errorf("action %q failed for all %d members of %s:%s", action, len(members), group.Provider, group.ID)
	}
	return nil
}

func runMemberObjectAction(ctx context.Context, object model.Object, action string, stdout io.Writer) error {
	if object.Provider == "amazon" &&
		object.EntityType == actions.EntityCompute &&
		object.EntityClass == actions.ClassInstance {
		switch action {
		case actions.Describe:
			return amazon.Describe(ctx, object, stdout)
		case actions.Status:
			return amazon.Status(ctx, object, stdout)
		case actions.Diagnostics:
			return amazon.Diagnostics(ctx, object, stdout)
		case actions.Start:
			return amazon.Start(ctx, object, stdout)
		case actions.Stop:
			return amazon.Stop(ctx, object, stdout)
		case actions.Restart:
			return amazon.Restart(ctx, object, stdout)
		}
	}
	if action == actions.Describe {
		return printObject(object, stdout)
	}
	return fmt.Errorf("action %q is not implemented for %s:%s", action, object.Provider, object.ID)
}

func contains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

const defaultRegistry = "https://auth.enti.city"

func runPlatform(ctx context.Context, args []string, stdout io.Writer) error {
	registry := strings.TrimSpace(os.Getenv("SNAPI_REGISTRY"))
	if registry == "" {
		registry = defaultRegistry
	}
	for i := 1; i < len(args); i++ {
		if args[i] != "--registry" || i+1 >= len(args) {
			return fmt.Errorf("usage: snapi %s [--registry <https-url>]", args[0])
		}
		i++
		registry = strings.TrimRight(strings.TrimSpace(args[i]), "/")
	}
	store, err := platformauth.DefaultStore()
	if err != nil {
		return err
	}
	switch args[0] {
	case "logon":
		logonCtx, cancel := context.WithTimeout(ctx, 6*time.Minute)
		defer cancel()
		credentials, err := platformauth.Logon(logonCtx, registry, store, platformauth.OpenBrowser)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Logged on to %s.\n", credentials.Registry)
		return nil
	case "organizations":
		payload, err := platformauth.Organizations(ctx, registry, store)
		if err != nil {
			return err
		}
		var formatted any
		if err := json.Unmarshal(payload, &formatted); err != nil {
			return err
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(formatted)
	case "logoff", "logout":
		if err := platformauth.Logout(ctx, registry, store); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Logged out of %s.\n", registry)
		return nil
	default:
		return fmt.Errorf("unknown platform command %q", args[0])
	}
}

func runLocal(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) >= 2 && args[1] == "build" {
		return runLocalBuild(ctx, args, stdin, stdout, stderr)
	}
	ref, err := reference.ParseLocalReference(args[0])
	if err != nil {
		return err
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: snapi %s <start|stop|restart|status|logs|unregister>", ref)
	}
	store, err := registration.DefaultStore()
	if err != nil {
		return err
	}
	record, err := store.Load(ref)
	if err != nil {
		return err
	}
	provider, kind, err := localProvider(store.Root)
	if err != nil {
		return err
	}
	if record.Provider.Kind != kind {
		return fmt.Errorf("%s was registered with %s and cannot be managed by %s on %s",
			record.Reference, record.Provider.Kind, kind, runtime.GOOS)
	}
	action := args[1]
	switch action {
	case "start":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s start", ref)
		}
		if err := provider.Start(ctx, record); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, record)
	case "stop":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s stop", ref)
		}
		if err := provider.Stop(ctx, record); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, record)
	case "restart":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s restart", ref)
		}
		if err := provider.Restart(ctx, record); err != nil {
			return err
		}
		return writeStatus(ctx, stdout, provider, record)
	case "status":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s status", ref)
		}
		return writeStatus(ctx, stdout, provider, record)
	case "logs":
		follow := false
		if len(args) == 3 && args[2] == "--follow" {
			follow = true
		} else if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s logs [--follow]", ref)
		}
		return provider.Logs(ctx, record, local.LogOptions{Follow: follow, Output: stdout})
	case "unregister":
		if len(args) != 2 {
			return fmt.Errorf("usage: snapi %s unregister", ref)
		}
		if err := provider.Unregister(ctx, record); err != nil {
			return err
		}
		if err := store.Remove(ref); err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(local.Status{Registered: false, Label: record.Provider.Label, Reference: record.Reference})
	default:
		return fmt.Errorf("local action %q is not implemented", action)
	}
}

func runLocalBuild(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	ref, err := reference.ParseLocalBuildReference(args[0])
	if err != nil {
		return err
	}
	targetName := "default"
	var suppliedPath string
	pathProvided, targetProvided := false, false
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--path":
			if pathProvided || i+1 >= len(args) {
				return localBuildUsage(ref)
			}
			i++
			pathProvided = true
			suppliedPath = strings.TrimSpace(args[i])
		case "--target":
			if targetProvided || i+1 >= len(args) {
				return localBuildUsage(ref)
			}
			i++
			targetProvided = true
			targetName = strings.TrimSpace(args[i])
			if targetName == "" {
				return fmt.Errorf("build target cannot be empty")
			}
		default:
			return localBuildUsage(ref)
		}
	}
	targetName, err = buildscript.NormalizeTarget(targetName)
	if err != nil {
		return err
	}
	root, err := registration.DefaultRoot()
	if err != nil {
		return err
	}
	store := buildscript.Store{Root: root}
	var record buildscript.Record
	if pathProvided {
		record, err = store.Save(ref, targetName, suppliedPath)
		if err != nil {
			return err
		}
	} else {
		record, err = store.Load(ref, targetName)
		if err != nil && !errors.Is(err, buildscript.ErrNotConfigured) {
			return err
		}
		if errors.Is(err, buildscript.ErrNotConfigured) {
			file, interactive := stdin.(*os.File)
			if !interactive || !runtimecheck.IsInteractive(file) {
				return fmt.Errorf("%w; configure it with: snapi %s build --target %s --path /absolute/path/to/build-script", err, ref, targetName)
			}
			fmt.Fprintf(stderr, "Build script path for %s target %s (absolute path): ", ref, targetName)
			path, readErr := bufio.NewReader(stdin).ReadString('\n')
			if readErr != nil && strings.TrimSpace(path) == "" {
				return readErr
			}
			record, err = store.Save(ref, targetName, strings.TrimSpace(path))
			if err != nil {
				return err
			}
		}
	}
	return (buildscript.ExecRunner{}).Run(ctx, record, stdin, stdout, stderr)
}

func localBuildUsage(ref reference.LocalBuildReference) error {
	return fmt.Errorf("usage: snapi %s build [--target <lower-dash-name>] [--path /absolute/path/to/build-script]", ref)
}

func writeStatus(ctx context.Context, output io.Writer, provider local.Provider, record registration.Record) error {
	status, err := provider.Status(ctx, record)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	return encoder.Encode(status)
}
