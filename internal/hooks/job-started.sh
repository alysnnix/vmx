#!/usr/bin/env bash
set -euo pipefail

# vmx job-started hook (ACTIONS_RUNNER_HOOK_JOB_STARTED)
# Enforces that only jobs triggered by VMX_EXPECTED_ACTOR can run on this machine.

EXPECTED="${VMX_EXPECTED_ACTOR:-}"
ACTOR="${GITHUB_ACTOR:-}"
TRIGGERING_ACTOR="${GITHUB_TRIGGERING_ACTOR:-}"
EXPECTED="${EXPECTED,,}"
ACTOR="${ACTOR,,}"
TRIGGERING_ACTOR="${TRIGGERING_ACTOR,,}"

echo "[vmx-hook] expected_actor='${EXPECTED}' github_actor='${ACTOR}' triggering_actor='${TRIGGERING_ACTOR}'"

if [[ -z "${EXPECTED}" ]]; then
  echo "[vmx-hook] ERROR: VMX_EXPECTED_ACTOR is not set; refusing to run job." >&2
  exit 1
fi

if [[ -z "${ACTOR}" ]]; then
  echo "[vmx-hook] ERROR: GITHUB_ACTOR is empty; cannot verify job author." >&2
  exit 1
fi

if [[ "${ACTOR}" != "${EXPECTED}" ]]; then
  echo "[vmx-hook] BLOCKED: GITHUB_ACTOR ('${ACTOR}') != expected ('${EXPECTED}')." >&2
  exit 1
fi

if [[ -n "${TRIGGERING_ACTOR}" && "${TRIGGERING_ACTOR}" != "${EXPECTED}" ]]; then
  echo "[vmx-hook] BLOCKED: GITHUB_TRIGGERING_ACTOR ('${TRIGGERING_ACTOR}') != expected ('${EXPECTED}')." >&2
  exit 1
fi

echo "[vmx-hook] ALLOWED: actor verified as '${EXPECTED}'."
