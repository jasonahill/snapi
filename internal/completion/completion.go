package completion

import (
	"context"
	"sort"
	"strings"

	"github.com/authenticity-labs/snapi/internal/buildscript"
	"github.com/authenticity-labs/snapi/internal/discovery"
	"github.com/authenticity-labs/snapi/internal/reference"
	"github.com/authenticity-labs/snapi/internal/registration"
	"github.com/authenticity-labs/snapi/internal/target"
)

func Candidates(ctx context.Context, words []string) ([]string, error) {
	if len(words) >= 3 && strings.HasPrefix(strings.ToLower(words[0]), "local:") && words[1] == "build" {
		return buildCandidates(words[2:]), nil
	}
	switch len(words) {
	case 0:
		return []string{"amazon:", "aws:", "cloudflare:", "cf:", "gcp:", "google:", "local:", "logoff", "logon", "organizations"}, nil
	case 1:
		current := words[0]
		if !strings.Contains(current, ":") {
			return filter([]string{"amazon:", "aws:", "cloudflare:", "cf:", "gcp:", "google:", "local:", "logoff", "logon", "organizations"}, current), nil
		}
		if strings.HasPrefix(strings.ToLower(current), "local:") {
			return localReferences(current)
		}
		state, err := discovery.All(ctx, false)
		if err != nil {
			return nil, err
		}
		parts := strings.SplitN(current, ":", 2)
		provider := target.NormalizeProvider(parts[0])
		prefix := parts[1]
		var values []string
		for _, object := range state.Objects {
			if object.Provider == provider && strings.HasPrefix(object.ID, prefix) {
				values = append(values, parts[0]+":"+object.ID)
			}
		}
		sort.Strings(values)
		return values, nil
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
		state, err := discovery.All(ctx, false)
		if err != nil {
			return nil, err
		}
		t, err := target.Parse(words[0])
		if err != nil {
			return nil, nil
		}
		for _, object := range state.Objects {
			if object.Provider == t.Provider && object.ID == t.Resource {
				return filter(object.Actions, words[1]), nil
			}
		}
	case 3:
		if strings.HasPrefix(strings.ToLower(words[0]), "local:") && words[1] == "logs" {
			return filter([]string{"--follow"}, words[2]), nil
		}
		if strings.HasPrefix("--flavor", words[2]) {
			return []string{"--flavor"}, nil
		}
	case 4:
		if words[2] == "--flavor" {
			state, err := discovery.All(ctx, false)
			if err != nil {
				return nil, err
			}
			t, err := target.Parse(words[0])
			if err != nil {
				return nil, nil
			}
			for _, object := range state.Objects {
				if object.Provider == t.Provider && object.ID == t.Resource {
					return filter(object.Flavors, words[3]), nil
				}
			}
		}
	}
	return nil, nil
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
