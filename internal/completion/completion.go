package completion

import (
	"context"
	"errors"
	"os"
	"sort"
	"strings"

	"github.com/authenticity-labs/snapi/internal/buildscript"
	"github.com/authenticity-labs/snapi/internal/cache"
	"github.com/authenticity-labs/snapi/internal/cloudflared"
	"github.com/authenticity-labs/snapi/internal/model"
	"github.com/authenticity-labs/snapi/internal/namespaces"
	"github.com/authenticity-labs/snapi/internal/providers"
	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
	"github.com/authenticity-labs/snapi/internal/target"
)

const maxCandidates = 50

func Candidates(ctx context.Context, words []string) ([]string, error) {
	_ = ctx
	if len(words) >= 3 && strings.HasPrefix(strings.ToLower(words[0]), "local:") && words[1] == "build" {
		return buildCandidates(words[2:]), nil
	}
	switch len(words) {
	case 0:
		return globalCandidates(), nil
	case 1:
		current := words[0]
		if !strings.Contains(current, ":") {
			return filter(globalCandidates(), current), nil
		}
		if strings.HasPrefix(strings.ToLower(current), "local:") {
			return localReferences(current)
		}
		graph, err := completionObjectGraph()
		if err != nil {
			return nil, err
		}
		parts := strings.SplitN(current, ":", 2)
		typed := strings.ToLower(parts[0])
		if providers.IsProvider(typed) {
			canonical, _ := providers.Normalize(typed)
			values := referenceCandidates(graph, canonical, typed, parts[1])
			if canonical == "cloudflare" {
				tunnels, err := registeredTunnelCandidates(current)
				if err != nil {
					return nil, err
				}
				values = append(values, tunnels...)
				values = uniqueSorted(values)
			}
			return values, nil
		}
		return nil, nil
	case 2:
		if words[0] == "logon" || words[0] == "logoff" || words[0] == "logout" || words[0] == "organizations" {
			return filter([]string{"--registry"}, words[1]), nil
		}
		if strings.HasPrefix(strings.ToLower(words[0]), "local:") {
			if _, err := reference.ParseLocalBuildReference(words[0]); err == nil {
				return filter([]string{"build"}, words[1]), nil
			}
			if _, err := reference.ParseLocalReference(words[0]); err == nil {
				return filter([]string{"logs", "restart", "start", "status", "stop", "unregister"}, words[1]), nil
			}
			return nil, nil
		}
		if err := cloudflared.ParseReference(words[0]); err == nil {
			// cloudflare:tunnel <name> -- offer the registered names.
			return filter(cloudflaredNames(), words[1]), nil
		}
		graph, err := completionObjectGraph()
		if err != nil {
			return nil, err
		}
		t, err := target.Parse(words[0])
		if err != nil {
			return nil, nil
		}
		for _, object := range graph.Objects {
			if object.Namespace == t.Namespace && object.ID == t.Resource {
				return filter(object.Actions, words[1]), nil
			}
		}
	case 3:
		if err := cloudflared.ParseReference(words[0]); err == nil {
			// cloudflare:tunnel <name> <action>
			return filter([]string{"logs", "register", "restart", "start", "status", "stop", "unregister"}, words[2]), nil
		}
		if strings.HasPrefix(strings.ToLower(words[0]), "local:") && words[1] == "logs" {
			return filter([]string{"--follow"}, words[2]), nil
		}
		if words[1] == "logs" {
			graph, err := completionObjectGraph()
			if err != nil {
				return nil, err
			}
			t, err := target.Parse(words[0])
			if err != nil {
				return nil, nil
			}
			for _, object := range graph.Objects {
				if object.Namespace == t.Namespace && object.ID == t.Resource {
					return filter(object.LogChannels, words[2]), nil
				}
			}
		}
		if words[1] == "connect" && strings.HasPrefix("--flavor", words[2]) {
			return []string{"--flavor"}, nil
		}
	case 4:
		if err := cloudflared.ParseReference(words[0]); err == nil {
			// cloudflare:tunnel <name> <action> <flag>
			switch words[2] {
			case "logs":
				return filter([]string{"--follow"}, words[3]), nil
			case "register":
				// --token-prompt is gone: an interactive register prompts by
				// default, so only the non-interactive sources remain flags.
				return filter([]string{"--cloudflared", "--token-file"}, words[3]), nil
			}
			return nil, nil
		}
		if words[2] == "--flavor" {
			graph, err := completionObjectGraph()
			if err != nil {
				return nil, err
			}
			t, err := target.Parse(words[0])
			if err != nil {
				return nil, nil
			}
			for _, object := range graph.Objects {
				if object.Namespace == t.Namespace && object.ID == t.Resource {
					return filter(object.Flavors, words[3]), nil
				}
			}
		}
	}
	return nil, nil
}

func registeredTunnelCandidates(prefix string) ([]string, error) {
	root, err := registration.DefaultRoot()
	if err != nil {
		return nil, err
	}
	records, err := (cloudflared.Store{Root: root}).List()
	if err != nil {
		return nil, err
	}
	values := make([]string, 0, len(records))
	for _, record := range records {
		if strings.HasPrefix(record.Reference, strings.ToLower(prefix)) {
			values = append(values, record.Reference)
		}
	}
	return values, nil
}

func globalCandidates() []string {
	values := namespaces.CanonicalPrefixes()
	values = append(values, "local:", "logoff", "logon", "organizations")
	sort.Strings(values)
	return values
}

func referenceCandidates(graph model.ObjectGraph, canonicalProvider, typedProvider, prefix string) []string {
	candidates := map[string]struct{}{}
	for _, object := range graph.Objects {
		if object.Namespace != canonicalProvider {
			continue
		}
		if candidate, ok := stagedReferenceCandidate(object.ID, prefix); ok {
			candidates[typedProvider+":"+candidate] = struct{}{}
		}
	}
	out := make([]string, 0, len(candidates))
	for candidate := range candidates {
		out = append(out, candidate)
	}
	sort.Slice(out, func(i, j int) bool {
		left := strings.TrimPrefix(out[i], typedProvider+":")
		right := strings.TrimPrefix(out[j], typedProvider+":")
		leftRef, leftOK := reference.ParseLocal(left)
		rightRef, rightOK := reference.ParseLocal(right)
		if leftOK && rightOK && leftRef.Application == rightRef.Application && leftRef.Environment == rightRef.Environment && leftRef.Type == rightRef.Type {
			if leftRef.Kind != rightRef.Kind {
				return leftRef.Kind == reference.Type
			}
		}
		return out[i] < out[j]
	})
	if len(out) > maxCandidates {
		out = out[:maxCandidates]
	}
	return out
}

func stagedReferenceCandidate(id, prefix string) (string, bool) {
	if ref, ok := reference.ParseLocal(id); ok {
		return stagedCanonicalCandidate(ref, prefix)
	}
	if strings.HasPrefix(id, prefix) {
		return id, true
	}
	return "", false
}

func stagedCanonicalCandidate(ref reference.Reference, prefix string) (string, bool) {
	id := ref.Application + "." + ref.Environment + "."
	if ref.Kind == reference.Type {
		id += ref.Type
	} else {
		id += ref.Instance
	}
	if !strings.HasPrefix(id, prefix) {
		return "", false
	}

	switch dots := strings.Count(prefix, "."); {
	case prefix == "" || dots == 0:
		return ref.Application + ".", true
	case dots == 1:
		return ref.Application + "." + ref.Environment + ".", true
	default:
		return id, true
	}
}

func completionObjectGraph() (model.ObjectGraph, error) {
	graph, err := cache.LoadObjectGraph()
	if errors.Is(err, os.ErrNotExist) {
		return model.ObjectGraph{}, nil
	}
	return graph, err
}

func localReferences(prefix string) ([]string, error) {
	prefix = strings.ToLower(prefix)
	store, err := registration.DefaultStore()
	if err != nil {
		return nil, err
	}
	records, err := store.List()
	if err != nil {
		return nil, err
	}
	values := make([]string, 0, len(records))
	seen := make(map[string]struct{})
	for _, record := range records {
		if strings.HasPrefix(record.Reference, prefix) {
			values = append(values, record.Reference)
			seen[record.Reference] = struct{}{}
		}
	}
	builds, err := (buildscript.Store{Root: store.Root}).List()
	if err != nil {
		return nil, err
	}
	for _, record := range builds {
		if strings.HasPrefix(record.Reference, prefix) {
			if _, exists := seen[record.Reference]; !exists {
				values = append(values, record.Reference)
				seen[record.Reference] = struct{}{}
			}
		}
	}
	sort.Strings(values)
	return values, nil
}

func buildCandidates(arguments []string) []string {
	if len(arguments) == 0 {
		return []string{"--path", "--target"}
	}
	current := arguments[len(arguments)-1]
	if len(arguments) >= 2 {
		previous := arguments[len(arguments)-2]
		if previous == "--path" || previous == "--target" {
			return nil
		}
	}
	available := []string{"--path", "--target"}
	used := make(map[string]bool)
	for _, argument := range arguments[:len(arguments)-1] {
		if argument == "--path" || argument == "--target" {
			used[argument] = true
		}
	}
	values := make([]string, 0, len(available))
	for _, value := range available {
		if !used[value] && strings.HasPrefix(value, current) {
			values = append(values, value)
		}
	}
	return values
}

func filter(values []string, prefix string) []string {
	var out []string
	for _, value := range values {
		if strings.HasPrefix(value, prefix) {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func uniqueSorted(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func Zsh() string {
	return `#compdef snapi
_snapi() {
  local -a candidates
  candidates=("${(@f)$(snapi _complete "${words[@]:1}")}")
  _describe 'snapi' candidates
}
_snapi
`
}

func Bash() string {
	return `_snapi_completion() {
  local IFS=$'\n'
  COMPREPLY=($(snapi _complete "${COMP_WORDS[@]:1}"))
}
complete -F _snapi_completion snapi
`
}

// cloudflaredNames lists registered Cloudflare tunnel names for completion.
func cloudflaredNames() []string {
	root, err := registration.DefaultRoot()
	if err != nil {
		return nil
	}
	records, err := (cloudflared.Store{Root: root}).List()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(records))
	for _, record := range records {
		names = append(names, record.Name)
	}
	return names
}
