package completion

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Strategy interface {
	Name() string
	Version() string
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

func (zshStrategy) Name() string    { return "zsh" }
func (zshStrategy) Version() string { return "11" }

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

_snap() {
  local -a parsed args candidates next
  local current suffix

  parsed=("${(z)LBUFFER}")
  args=("${parsed[@]:1}")
  if [[ "$LBUFFER" == *[[:space:]] ]]; then
    args+=("")
  fi

  candidates=("${(@f)$(command snapi _complete "${args[@]}")}")
  (( ${#candidates} )) || return 1

  current="${args[-1]}"
  if [[ "$current" == *:* ]]; then
    if (( ${#candidates} == 1 )) && [[ "${candidates[1]}" == "$current" ]]; then
      next=("${(@f)$(command snapi _complete "$current" "")}")
      if (( ${#next} )); then
        compadd -Q -S '' -p "$current " -- "${next[@]}"
        return
      fi
    fi

    suffix=''
    if (( ${#candidates} == 1 )); then
      suffix=' '
    fi
    compadd -Q -S "$suffix" -p "${current%:*}:" -- "${candidates[@]#*:}"
    return
  fi

  if (( ${#candidates} == 1 )) && [[ "${candidates[1]}" == "$current" ]]; then
    next=("${(@f)$(command snapi _complete "${args[@]}" "")}")
    if (( ${#next} )); then
      compadd -Q -S '' -p "$current " -- "${next[@]}"
      return
    fi
  fi

  compadd -Q -S '' -- "${candidates[@]}"
}

compdef _snap snapi

_snap_expand_or_complete() {
  local -a parsed candidates next
  local current tab_binding

  parsed=("${(z)LBUFFER}")
  if (( ${#parsed} >= 2 )) && [[ "${parsed[1]}" == "snapi" ]] && [[ "$LBUFFER" != *[[:space:]] ]]; then
    current="${parsed[-1]}"
    if [[ "$current" == *:* ]]; then
      candidates=("${(@f)$(command snapi _complete "$current")}")
      if (( ${#candidates} == 1 )) && [[ "${candidates[1]}" == "$current" ]]; then
        next=("${(@f)$(command snapi _complete "$current" "")}")
        if (( ${#next} )); then
          if (( ${#next} == 1 )); then
            LBUFFER+=" ${next[1]}"
            return
          fi
          LBUFFER+=" "
        fi
      fi
    else
      candidates=("${(@f)$(command snapi _complete "${parsed[@]:1}")}")
      if (( ${#candidates} == 1 )) && [[ "${candidates[1]}" == "$current" ]]; then
        next=("${(@f)$(command snapi _complete "${parsed[@]:1}" "")}")
        if (( ${#next} )); then
          if (( ${#next} == 1 )); then
            LBUFFER+=" ${next[1]}"
            return
          fi
          LBUFFER+=" "
        fi
      fi
    fi
  fi

  zle complete-word
}

tab_binding="$(bindkey '^I' 2>/dev/null)"
if [[ "$tab_binding" == *"complete-word"* || "$tab_binding" == *"expand-or-complete"* || "$tab_binding" == *"snapi-expand-or-complete"* ]]; then
  zle -N snapi-expand-or-complete _snap_expand_or_complete
  bindkey '^I' snapi-expand-or-complete
fi
`
}

func (zshStrategy) ManagedBlock(scriptPath string) string {
	return fmt.Sprintf(`# >>> snapi completion >>>
[[ -r %q ]] && source %q
# <<< snapi completion <<<
`, scriptPath, scriptPath)
}

type bashStrategy struct{}

func (bashStrategy) Name() string    { return "bash" }
func (bashStrategy) Version() string { return "1" }

func (bashStrategy) ScriptPath(home string) string {
	return filepath.Join(home, ".cache", "snapi", "completion", "snapi.bash")
}

func (bashStrategy) ProfilePath(home string) string {
	return filepath.Join(home, ".bashrc")
}

func (bashStrategy) Script() string {
	return `_snap_completion() {
  local IFS=$'\n'
  COMPREPLY=($(snapi _complete "${COMP_WORDS[@]:1}"))
}
complete -F _snap_completion snapi
`
}

func (bashStrategy) ManagedBlock(scriptPath string) string {
	return fmt.Sprintf(`# >>> snapi completion >>>
[ -r %q ] && . %q
# <<< snapi completion <<<
`, scriptPath, scriptPath)
}

type fishStrategy struct{}

func (fishStrategy) Name() string    { return "fish" }
func (fishStrategy) Version() string { return "1" }

func (fishStrategy) ScriptPath(home string) string {
	return filepath.Join(home, ".config", "fish", "completions", "snapi.fish")
}

func (fishStrategy) ProfilePath(home string) string { return "" }

func (fishStrategy) Script() string {
	return `function __snap_complete
    snapi _complete (commandline -opc | string split ' ' | tail -n +2)
end

complete -c snapi -f -a '(__snap_complete)'
`
}

func (fishStrategy) ManagedBlock(scriptPath string) string { return "" }
