package completion

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Strategy interface {
	Name() string
	ScriptPath(home string) string
	ProfilePath(home string) string
	Script() string
	ManagedBlock(scriptPath string) string
}

func Detect() Strategy {
	shell := strings.ToLower(filepath.Base(os.Getenv("SHELL")))
	switch shell {
	case "zsh":
		return zshStrategy{}
	case "bash":
		return bashStrategy{}
	case "fish":
		return fishStrategy{}
	default:
		return nil
	}
}

type zshStrategy struct{}

func (zshStrategy) Name() string { return "zsh" }

func (zshStrategy) ScriptPath(home string) string {
	return filepath.Join(home, ".cache", "snapi", "completion", "snapi.zsh")
}

func (zshStrategy) ProfilePath(home string) string {
	return filepath.Join(home, ".zshrc")
}

func (zshStrategy) Script() string {
	return `autoload -Uz compinit
if (( ! $+functions[compdef] )); then
  compinit
fi

_snapi() {
  local -a candidates
  candidates=("${(@f)$(snapi _complete "${words[@]:1}")}")
  _describe 'snapi' candidates
}

compdef _snapi snapi
`
}

func (zshStrategy) ManagedBlock(scriptPath string) string {
	return fmt.Sprintf(`# >>> snapi completion >>>
[[ -r %q ]] && source %q
# <<< snapi completion <<<
`, scriptPath, scriptPath)
}

type bashStrategy struct{}

func (bashStrategy) Name() string { return "bash" }

func (bashStrategy) ScriptPath(home string) string {
	return filepath.Join(home, ".cache", "snapi", "completion", "snapi.bash")
}

func (bashStrategy) ProfilePath(home string) string {
	return filepath.Join(home, ".bashrc")
}

func (bashStrategy) Script() string {
	return `_snapi_completion() {
  local IFS=$'\n'
  COMPREPLY=($(snapi _complete "${COMP_WORDS[@]:1}"))
}
complete -F _snapi_completion snapi
`
}

func (bashStrategy) ManagedBlock(scriptPath string) string {
	return fmt.Sprintf(`# >>> snapi completion >>>
[ -r %q ] && . %q
# <<< snapi completion <<<
`, scriptPath, scriptPath)
}

type fishStrategy struct{}

func (fishStrategy) Name() string { return "fish" }

func (fishStrategy) ScriptPath(home string) string {
	return filepath.Join(home, ".config", "fish", "completions", "snapi.fish")
}

func (fishStrategy) ProfilePath(home string) string { return "" }

func (fishStrategy) Script() string {
	return `function __snapi_complete
    snapi _complete (commandline -opc | string split ' ' | tail -n +2)
end

complete -c snapi -f -a '(__snapi_complete)'
`
}

func (fishStrategy) ManagedBlock(scriptPath string) string { return "" }
