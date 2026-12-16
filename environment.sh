#!/bin/bash
# An intentionally separate workflow from PAM. Nothing loads before confirmation.
set -eu
trap 'printf "\nCancelled.\n"; exit 0' INT
printf '\n  Infisical · Environment shell\n\n'
printf '\033]7501;state=blocked:kind=question:app=infisical\033\134'
if ! command -v infisical >/dev/null; then
  printf '  Install the Infisical CLI on this Rex host.\n'
  read -r -p '  Press Enter to close. ' || :
  exit 1
fi
while true; do
  IFS= read -er -p '  Linked project directory (blank cancels)  ' project || exit 0
  [[ -n $project ]] || exit 0
  case $project in
    \~/*) project="$HOME/${project:2}" ;;
  esac
  if [[ -f "$project/.infisical.yaml" || -f "$project/.infisical.json" ]]; then
    break
  fi
  printf '  Choose a directory with .infisical.yaml or .infisical.json.\n'
done
cd -P -- "$project"
IFS= read -er -p '  Environment [dev]  ' environment || exit 0
IFS= read -er -p '  Secret folder [/]  ' folder || exit 0
environment=${environment:-dev}
folder=${folder:-/}
printf '\n  Project   %s\n  Scope     %s  %s\n' "$PWD" "$environment" "$folder"
printf '  Only continue for a trusted project. Bash and its child processes\n'
printf '  will receive these secrets. Exit the shell when finished.\n'
IFS= read -r -p '  Type open to continue  ' answer || exit 0
[[ $answer == open ]] || exit 0
printf '\033]7501;state=clear:app=infisical\033\134'
exec infisical run "--project-config-dir=$PWD" "--env=$environment" "--path=$folder" -- /bin/bash --noprofile --norc -i
