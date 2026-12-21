#!/usr/bin/env bash
set -euo pipefail

# vmx job-started hook (ACTIONS_RUNNER_HOOK_JOB_STARTED)
# Enforces that only jobs triggered by VMX_EXPECTED_ACTOR can run on this machine.

EXPECTED="${VMX_EXPECTED_ACTOR:-}"
ACTOR="${GITHUB_ACTOR:-}"
TRIGGERING_ACTOR="${GITHUB_TRIGGERING_ACTOR:-}"
EVENT_NAME="${GITHUB_EVENT_NAME:-}"
REF_NAME="${GITHUB_REF_NAME:-}"
DENY_BRANCHES="${VMX_DENY_BRANCHES:-}"
EXPECTED="${EXPECTED,,}"
ACTOR="${ACTOR,,}"
TRIGGERING_ACTOR="${TRIGGERING_ACTOR,,}"
EVENT_NAME="${EVENT_NAME,,}"
REF_NAME="${REF_NAME,,}"

echo "[vmx-hook] expected_actor='${EXPECTED}' github_actor='${ACTOR}' triggering_actor='${TRIGGERING_ACTOR}' event='${EVENT_NAME}' ref='${REF_NAME}'"

if [[ "${EVENT_NAME}" == "pull_request_target" && "${VMX_ALLOW_PR_TARGET:-0}" != "1" ]]; then
  echo "[vmx-hook] BLOCKED: pull_request_target events are disabled by default for secret safety." >&2
  exit 1
fi

if [[ "${EVENT_NAME}" == "workflow_run" && "${VMX_ALLOW_WORKFLOW_RUN:-0}" != "1" ]]; then
  echo "[vmx-hook] BLOCKED: workflow_run events are disabled by default to prevent fork artifact execution." >&2
  exit 1
fi

if [[ -n "${DENY_BRANCHES}" && -n "${REF_NAME}" ]]; then
  IFS=',' read -ra _DENIED <<< "${DENY_BRANCHES,,}"
  for b in "${_DENIED[@]}"; do
    b="${b// /}"
    if [[ -n "${b}" && "${REF_NAME}" == "${b}" ]]; then
      echo "[vmx-hook] BLOCKED: branch '${REF_NAME}' is in VMX_DENY_BRANCHES." >&2
      exit 1
    fi
  done
fi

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
