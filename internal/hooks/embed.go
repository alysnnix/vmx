package hooks

import _ "embed"

// JobStartedScript is installed inside every vmx runner microVM as
// ACTIONS_RUNNER_HOOK_JOB_STARTED to verify GITHUB_ACTOR before any step runs.
//
//go:embed job-started.sh
var JobStartedScript string
