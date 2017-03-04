#!/usr/bin/env bash

set -euo pipefail

SNAPI_HOME="${SNAPI_HOME:-$HOME/.snapi}"
COMMAND_CACHE="$SNAPI_HOME/commands"
SERVICE_CACHE="$SNAPI_HOME/services"

initialize_cache() {
  mkdir -p "$SNAPI_HOME"
  touch "$COMMAND_CACHE" "$SERVICE_CACHE"
}

remember() {
  local cache_file="$1"
  shift
  local value="$*"

  grep -Fqx "$value" "$cache_file" 2>/dev/null || printf '%s\n' "$value" >>"$cache_file"
}

list_cache() {
  local cache_file="$1"
  sort -u "$cache_file"
}

complete_reference() {
  local prefix="${1:-}"
  {
    list_cache "$COMMAND_CACHE"
    list_cache "$SERVICE_CACHE"
  } | grep -F "${prefix}" | sort -u
}

usage() {
  cat <<'EOF'
Usage:
  snapi cache command <provider:application.environment.target> [operation ...]
  snapi cache service <service:service.resource.operation-v1>
  snapi list [commands|services]
  snapi complete [prefix]
  snapi <reference> [operation] [arguments ...]
EOF
}

run_reference() {
  local reference="$1"
  shift

  case "$reference" in
    service:*)
      remember "$SERVICE_CACHE" "$reference"
      ;;
    *:*)
      remember "$COMMAND_CACHE" "$reference"
      ;;
    *)
      printf '{"error":"invalid reference","reference":"%s"}\n' "$reference" >&2
      return 2
      ;;
  esac

  # Provider and service adapters will replace this discovery response.
  printf '{"reference":"%s","arguments":[' "$reference"
  local separator=""
  local argument
  for argument in "$@"; do
    printf '%s"%s"' "$separator" "$argument"
    separator=","
  done
  printf ']}\n'
}

main() {
  initialize_cache

  case "${1:-}" in
    cache)
      case "${2:-}" in
        command)
          shift 2
          [ "$#" -gt 0 ] || { usage >&2; return 2; }
          remember "$COMMAND_CACHE" "$*"
          ;;
        service)
          shift 2
          [ "$#" -gt 0 ] || { usage >&2; return 2; }
          remember "$SERVICE_CACHE" "$1"
          ;;
        *)
          usage >&2
          return 2
          ;;
      esac
      ;;
    list)
      case "${2:-commands}" in
        commands) list_cache "$COMMAND_CACHE" ;;
        services) list_cache "$SERVICE_CACHE" ;;
        *) usage >&2; return 2 ;;
      esac
      ;;
    complete)
      complete_reference "${2:-}"
      ;;
    help|-h|--help|'')
      usage
      ;;
    *)
      run_reference "$@"
      ;;
  esac
}

main "$@"
