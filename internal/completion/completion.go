package completion

import (
	"context"
	"sort"
	"strings"

	"github.com/authenticity-labs/snap/internal/discovery"
	"github.com/authenticity-labs/snap/internal/target"
)

func Candidates(ctx context.Context, words []string) ([]string, error) {
	state, err := discovery.All(ctx, false)
	if err != nil {
		return nil, err
	}

	switch len(words) {
	case 0:
		return []string{"amazon:", "aws:", "cloudflare:", "cf:", "gcp:", "google:"}, nil
	case 1:
		current := words[0]
		if !strings.Contains(current, ":") {
			return filter([]string{"amazon:", "aws:", "cloudflare:", "cf:", "gcp:", "google:"}, current), nil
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
		if strings.HasPrefix("--flavor", words[2]) {
			return []string{"--flavor"}, nil
		}
	case 4:
		if words[2] == "--flavor" {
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
	return `#compdef snap
_snap() {
  local -a candidates
  candidates=("${(@f)$(snap _complete "${words[@]:1}")}")
  _describe 'snap' candidates
}
_snap
`
}

func Bash() string {
	return `_snap_completion() {
  local IFS=$'\n'
  COMPREPLY=($(snap _complete "${COMP_WORDS[@]:1}"))
}
complete -F _snap_completion snap
`
}
