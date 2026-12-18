#!/bin/bash
# Rex supplies the account and duration (empty means prompt), followed by CLI options.
set -eu
account=$1
duration=$2
shift 2

status() {
  if [[ -t 1 ]]; then printf '\033]7501;state=%s:app=infisical\033\134' "$1"; fi
}

cancel() {
  status idle
  printf '\nCancelled.\n'
  exit 0
}
trap cancel INT

if ! command -v infisical >/dev/null; then
  status error
  printf 'Infisical CLI missing. Install it on this Rex host and check your login PATH.\n' >&2
  exit 127
fi

if [[ -z $account ]] && command -v python3 >/dev/null; then
  exec python3 -I -B "${BASH_SOURCE[0]%/*}/browser.py" --pick "$duration" "$@"
fi

printf '\n  Infisical PAM\n\n'
status 'blocked:kind=question'
if [[ -z $account ]]; then
  IFS= read -er -p '  Account path (folder/account)  ' account || cancel
  [[ -n $account ]] || cancel
else
  printf '  Account   %s\n' "$account"
fi
if [[ $account == -* || $account =~ [[:cntrl:]] || ! $account =~ [^[:space:]/] ]]; then
  status error
  printf 'Expected a PAM account path, for example servers/bastion.\n' >&2
  exit 2
fi

helper=
if [[ ${1:-} == --helper=* ]]; then helper=${1#--helper=}; shift; fi
reviewed=false
if [[ ${1:-} == --reviewed ]]; then reviewed=true; shift; fi
for flag in "$@"; do
  case "$flag" in
    --reason=*) continue ;;
    --proxy) printf '  Mode      Local proxy or credential helper\n' ;;
    --*=*) key=${flag%%=*}; printf '  %-9s %s\n' "${key#--}" "${flag#*=}" ;;
  esac
done
if [[ -z $duration ]]; then
  IFS= read -er -p '  Duration (30m, 2h) [1h]  ' duration || cancel
  duration=${duration:-1h}
else
  printf '  Duration  %s\n' "$duration"
fi

if [[ $reviewed == false ]]; then
  printf '\n  Enter submits the request. Ctrl+C cancels.\n'
  IFS= read -er -p '  Audit reason (optional)  ' reason || cancel
  if [[ -n $reason ]]; then set -- "$@" "--reason=$reason"; fi
fi
printf '\n'
status clear
trap - INT
if [[ -n $helper ]]; then
  exec python3 -I -B "${BASH_SOURCE[0]%/*}/workspace.py" "$helper" "$account" "--duration=$duration" "$@"
fi
# Keep the terminal and signals attached directly to the interactive CLI.
exec infisical pam access "$account" "--duration=$duration" "$@"
