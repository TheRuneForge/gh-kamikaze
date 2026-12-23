#!/usr/bin/env bash
set -euo pipefail

output=${1:-release-environment.txt}
tmp_packages="$(mktemp)"
trap 'rm -f "$tmp_packages"' EXIT

if command -v dpkg-query >/dev/null 2>&1; then
  dpkg-query -W -f='${binary:Package}\t${Version}\n' | sort >"${tmp_packages}"
else
  : >"${tmp_packages}"
fi

{
  echo "Release environment record"
  echo "========================="
  echo
  printf 'Recorded at (UTC): '
  date -u --iso-8601=seconds
  printf 'Repository: %s\n' "${GITHUB_REPOSITORY:-unknown}"
  commit=$(git rev-parse HEAD)
  printf 'Git commit: %s\n' "${commit}"
  printf 'Git ref: %s\n' "${GITHUB_REF:-unknown}"
  printf 'Git ref name: %s\n' "${GITHUB_REF_NAME:-unknown}"
  printf 'Workflow: %s\n' "${GITHUB_WORKFLOW:-unknown}"
  printf 'Workflow ref: %s\n' "${GITHUB_WORKFLOW_REF:-unknown}"
  printf 'Workflow SHA: %s\n' "${GITHUB_WORKFLOW_SHA:-unknown}"
  printf 'Run: %s\n' "${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:-unknown}/actions/runs/${GITHUB_RUN_ID:-unknown}"
  printf 'Run attempt: %s\n' "${GITHUB_RUN_ATTEMPT:-unknown}"
  printf 'Runner OS: %s\n' "${RUNNER_OS:-unknown}"
  printf 'Runner architecture: %s\n' "${RUNNER_ARCH:-unknown}"
  printf 'Runner image OS: %s\n' "${ImageOS:-unknown}"
  printf 'Runner image version: %s\n' "${ImageVersion:-unknown}"
  echo
  echo "Operating system"
  echo "----------------"
  cat /etc/os-release 2>/dev/null || true
  echo
  echo "Kernel and architecture"
  echo "-----------------------"
  uname -a
  echo
  echo "Tool versions"
  echo "-------------"
  for tool in go git gh make gcc; do
    if command -v "${tool}" >/dev/null 2>&1; then
      flag=--version
      [[ ${tool} == go ]] && flag=version
      printf '\n%s %s %s\n' '$' "${tool}" "${flag}"
      "${tool}" "${flag}" 2>&1 | head -n 2 || true
    else
      printf '\n%s: not installed\n' "${tool}"
    fi
  done
  echo
  echo "APT package inventory"
  echo "---------------------"
  count=$(wc -l <"${tmp_packages}")
  printf 'Package count: %s\n' "${count//[[:space:]]/}"
  cat "${tmp_packages}"
} >"${output}"

echo "Environment record: ${output}"
grep -E '^(Recorded at|Repository:|Git commit:|Git ref:|Workflow:|Workflow SHA:|Runner OS:|Runner architecture:|Runner image OS:|Runner image version:|Package count:)' "${output}"

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  {
    echo "### Build environment"
    echo
    printf -- '- Record: %s%s%s\n' '`' "${output}" '`'
    grep -E '^(Recorded at|Git commit:|Git ref:|Workflow SHA:|Runner OS:|Runner architecture:|Runner image OS:|Runner image version:|Package count:)' "${output}" | sed 's/^/- /'
    echo
    echo "The complete package inventory is included in the environment record."
  } >>"${GITHUB_STEP_SUMMARY}"
fi
