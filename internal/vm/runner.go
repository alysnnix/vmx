package vm

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/alysnnix/vmx/internal/cache"
	"github.com/alysnnix/vmx/internal/cidata"
	"github.com/alysnnix/vmx/internal/config"
	"github.com/alysnnix/vmx/internal/doctor"
	"github.com/alysnnix/vmx/internal/hooks"
	"github.com/alysnnix/vmx/internal/ux"
)

// Options configures a single disposable microVM execution.
type Options struct {
	VCPUs            int
	MemMB            int
	DiskGB           int
	Timeout          time.Duration
	Repo             string
	Command          string
	JITConfig        string
	ExpectedActor    string
	AllowPRTarget    bool
	HookScript       string
	StreamSerial     bool
	DiskPathOverride string
	Cache            cache.Disk
}

// Result reports the outcome of a microVM execution.
type Result struct {
	ExitCode   int
	Duration   time.Duration
	BootMarker string
	SerialLog  string
	CacheClean bool // the guest unmounted a writable cache
}

// Run boots a microVM inside a rootless pasta + nftables network namespace,
// executes the requested payload, and cleans up all ephemeral state.
func Run(ctx context.Context, paths config.Paths, tools doctor.ToolPaths, opts Options, out io.Writer) (Result, error) {
	opts = normalizeOptions(opts)
	if _, err := os.Stat(paths.FirmwarePath); err != nil {
		return Result{}, fmt.Errorf("firmware missing at %s (run 'vmx image pull' first)", paths.FirmwarePath)
	}
	nice, err := config.Nice()
	if err != nil {
		return Result{}, err
	}
	runDir, err := newRunDir(paths.RunsDir, out)
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(runDir)

	diskPath, err := prepareDisk(ctx, paths, tools.QemuImg, opts, runDir, nice)
	if err != nil {
		return Result{}, err
	}
	isoPath := filepath.Join(runDir, "cidata.iso")
	serialPath := filepath.Join(runDir, "serial.log")
	innerScript := filepath.Join(runDir, "netns-launch.sh")

	if err := buildRunAssets(ctx, tools, paths.FirmwarePath, diskPath, isoPath, serialPath, innerScript, opts); err != nil {
		return Result{}, err
	}

	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	start := time.Now()
	cmd := niced(runCtx, nice, tools.Pasta, "--config-net", "--no-map-gw", "--", innerScript)
	if opts.StreamSerial {
		cmd.Stdout = out
		cmd.Stderr = out
	}
	runErr := cmd.Run()
	res := parseSerialResult(serialPath, time.Since(start))
	if paths.LogsDir != "" && res.SerialLog != "" {
		_, _ = ux.SaveLog(paths.LogsDir, opts.Repo, res.SerialLog, time.Now())
	}

	if runCtx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("microVM timed out after %s", opts.Timeout)
	}
	if runErr != nil && res.ExitCode == -1 {
		return res, fmt.Errorf("microVM execution failed: %w", runErr)
	}
	return res, nil
}

func buildRunAssets(ctx context.Context, tools doctor.ToolPaths, fw, disk, iso, serial, script string, opts Options) error {
	hookScript := opts.HookScript
	if hookScript == "" && opts.JITConfig != "" {
		hookScript = hooks.JobStartedScript
	}
	spec := cidata.Spec{
		InstanceID: fmt.Sprintf("vmx-%d", time.Now().UnixNano()), Hostname: "vmx-guest",
		Command: opts.Command, JITConfig: opts.JITConfig, ExpectedActor: opts.ExpectedActor, AllowPRTarget: opts.AllowPRTarget, HookScript: hookScript,
		CacheMode: cacheMode(opts.Cache),
	}
	if err := cidata.BuildISO(ctx, tools.Xorriso, iso, spec); err != nil {
		return fmt.Errorf("build cidata iso: %w", err)
	}
	body := buildInnerScript(tools, fw, disk, iso, serial, opts)
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		return fmt.Errorf("write netns launch script: %w", err)
	}
	return nil
}
