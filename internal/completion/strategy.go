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
	return filepath.Join(home, ".cache", "snap", "completion", "snap.zsh")
}

func (zshStrategy) ProfilePath(home string) string {
	return filepath.Join(home, ".zshrc")
}

func (zshStrategy) Script() string {
	return `autoload -Uz compinit
if (( ! $+functions[compdef] )); then
  compinit
fi

_snap() {
  local -a candidates
  candidates=("${(@f)$(snap _complete "${words[@]:1}")}")
  _describe 'snap' candidates
}

compdef _snap snap
`
}

func (zshStrategy) ManagedBlock(scriptPath string) string {
	return fmt.Sprintf(`# >>> snap completion >>>
[[ -r %q ]] && source %q
# <<< snap completion <<<
`, scriptPath, scriptPath)
}

type bashStrategy struct{}

func (bashStrategy) Name() string { return "bash" }

func (bashStrategy) ScriptPath(home string) string {
	return filepath.Join(home, ".cache", "snap", "completion", "snap.bash")
}

func (bashStrategy) ProfilePath(home string) string {
	return filepath.Join(home, ".bashrc")
}

func (bashStrategy) Script() string {
	return `_snap_completion() {
  local IFS=$'\n'
  COMPREPLY=($(snap _complete "${COMP_WORDS[@]:1}"))
}
complete -F _snap_completion snap
`
}

func (bashStrategy) ManagedBlock(scriptPath string) string {
	return fmt.Sprintf(`# >>> snap completion >>>
[ -r %q ] && . %q
# <<< snap completion <<<
`, scriptPath, scriptPath)
}

type fishStrategy struct{}

func (fishStrategy) Name() string { return "fish" }

func (fishStrategy) ScriptPath(home string) string {
	return filepath.Join(home, ".config", "fish", "completions", "snap.fish")
}

func (fishStrategy) ProfilePath(home string) string { return "" }

func (fishStrategy) Script() string {
	return `function __snap_complete
    snap _complete (commandline -opc | string split ' ' | tail -n +2)
end

complete -c snap -f -a '(__snap_complete)'
`
}

func (fishStrategy) ManagedBlock(scriptPath string) string { return "" }
