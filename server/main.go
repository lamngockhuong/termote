package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// `termote serve` runs the server; it is what the service and the container
// entrypoint run. Without arguments the interactive menu opens; anything else
// is a CLI subcommand.
func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		os.Exit(runServe(args[1:]))
	}
	if len(args) == 0 {
		args = []string{"menu"}
	}
	os.Exit(runCLI(args))
}

// runServe reads the saved config (or, without one, the environment),
// removes every TERMOTE_* variable so no terminal inherits it, records its
// PID for stop and status, and serves until SIGTERM.
func runServe(args []string) int {
	service := false
	for _, a := range args {
		switch a {
		case "--service":
			// Started by the Windows task or Startup launcher.
			service = true
		default:
			fmt.Fprintf(os.Stderr, "[ERROR] serve takes no arguments but --service; settings come from 'termote start'\n")
			return 2
		}
	}
	if service {
		hideConsole()
	}
	c, err := newCLI()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		return 1
	}
	if service {
		// The Windows task and Startup launchers give serve no output: write
		// it to the log that start and `termote logs` read.
		if c.ensureStateDir() == nil {
			if f, err := os.OpenFile(c.serverLog(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
				defer f.Close()
				os.Stdout, os.Stderr = f, f
				log.SetOutput(f)
			}
		}
	}
	// Recorded apart from the PID file, so a serve that cannot bind (another
	// one runs) never overwrites the running server's PID, yet stop still
	// ends a serve that has not bound its port yet.
	if err := c.writePID(c.startingPIDFile()); err != nil {
		fmt.Fprintf(os.Stderr, "[WARN] cannot write %s: %v\n", c.startingPIDFile(), err)
	}
	defer removeOwnPID(c.startingPIDFile())
	cfg, err := c.loadServeConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		if errors.Is(err, errConfigUnusable) {
			// launchd's KeepAlive restarts any failed exit every few
			// seconds; exit 0 so only `termote start --fresh` runs it again.
			if os.Getenv("XPC_SERVICE_NAME") == launchdLabel {
				return 0
			}
			return exitConfigUnusable
		}
		return 1
	}
	scrubTermoteEnv()
	serverInstall = c.installKind()
	serverUpdateSteps = c.updateSteps()
	cfg.FilesDenyDirs = filesDenyDirs(c.configDir(), c.stateDir())
	cfg.FilesWriteDenyDirs = []string{c.dataDir()}
	cfg.PlaceEnv = c.allowPathEnv()
	cfg.UploadDir = uploadDir()
	cfg.TrashDir = trashDir()
	// Under the state dir, which FilesDenyDirs already keeps from the Files
	// view, and which does not roam on Windows (a private key).
	cfg.PushDir = filepath.Join(c.stateDir(), "push")
	cfg.DevicesDir = filepath.Join(c.stateDir(), "devices")
	cfg.TemplatesDir = filepath.Join(c.stateDir(), "templates")
	cfg.RecentGroupsDir = c.recentGroupsDir()
	cfg.TasksDir = filepath.Join(c.stateDir(), "tasks")
	cfg.JobsDir = filepath.Join(c.stateDir(), "jobs")
	cfg.PlanLimitsDir = filepath.Join(c.stateDir(), "plan-limits")
	cfg.ClaudeHookDir = filepath.Join(c.stateDir(), "claude-hook")
	cfg.StatuslineExe, cfg.StatuslineInstall = c.stableExe(), serverInstall
	cfg.WorktreeSetupDir = filepath.Join(c.stateDir(), "worktree-setup")
	cfg.AgentStartFlagsDir = filepath.Join(c.stateDir(), "agent-start-flags")
	cfg.CLIStartModeDir = filepath.Join(c.stateDir(), "cli-start-mode")
	cfg.InstanceDir = c.stateDir()
	cfg.GateWatch = c.serverGateWatch
	cfg.CheckGate = &checkGate{c}
	if cfg.LocalSocketDir != "" {
		sweepLoginFiles(cfg.LocalSocketDir)
	}
	cfg.OnListen = func() {
		if err := c.writePIDFile(); err != nil {
			fmt.Fprintf(os.Stderr, "[WARN] cannot write %s: %v\n", c.pidFile(), err)
		}
		removeOwnPID(c.startingPIDFile())
	}
	cfg.OnFatal = func() {
		removeOwnPID(c.startingPIDFile())
		c.removePIDFile()
	}
	defer c.removePIDFile()
	if cfg.LocalSocketDir != "" {
		// Native, from the saved config: one saved before hashes has its
		// passwords hashed once this server has run a while.
		go c.migrateConfigLater(configMigrateDelay)
	}
	startServeMode(cfg)
	return 0
}
