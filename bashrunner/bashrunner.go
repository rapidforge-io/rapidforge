package bashrunner

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/rapidforge-io/rapidforge/runner"
)

type BashRunner struct {
	tempDir string // allows overriding temp directory for testing
}

// MockRunner implements Runner interface for testing
type MockRunner struct {
	Result runner.ScriptResult
	Error  error
}

// Run implements the Runner interface for MockRunner
func (m *MockRunner) Run(script string, envVars map[string]string) (runner.ScriptResult, error) {
	return m.Result, m.Error
}

type Option func(*BashRunner)

// NewBashRunner creates a new BashRunner instance
func NewBashRunner(opts ...Option) *BashRunner {
	br := &BashRunner{
		tempDir: os.TempDir(), // default to system temp dir
	}

	// Apply any custom options
	for _, opt := range opts {
		opt(br)
	}

	return br
}

// WithTempDir sets a custom temporary directory
func WithTempDir(dir string) Option {
	return func(br *BashRunner) {
		br.tempDir = dir
	}
}

const kvPrelude = `
kv_get() {
  "$RAPIDFORGE_BIN" get --key "$1"
}

kv_set() {
  "$RAPIDFORGE_BIN" set --key "$1" --value "$2"
}

kv_del() {
  "$RAPIDFORGE_BIN" del --key "$1"
}

kv_list() {
  "$RAPIDFORGE_BIN" list
}
`

func (br *BashRunner) Run(script string, envVars map[string]string) (runner.ScriptResult, error) {
	fileName := fmt.Sprintf("script-%d.sh", time.Now().Unix())
	tmpFile, err := os.CreateTemp(br.tempDir, fileName)
	if err != nil {
		return runner.ScriptResult{}, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	executablePath := envVars["RAPIDFORGE_BIN"]
	if executablePath == "" {
		executablePath, err = os.Executable()
		if err != nil {
			return runner.ScriptResult{}, fmt.Errorf("failed to locate rapidforge binary: %w", err)
		}
	}

	fullScript := kvPrelude + "\n" + script

	if _, err := tmpFile.Write([]byte(fullScript)); err != nil {
		return runner.ScriptResult{}, fmt.Errorf("failed to write script to temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return runner.ScriptResult{}, fmt.Errorf("failed to close temp file: %w", err)
	}

	if err := os.Chmod(tmpFile.Name(), 0755); err != nil {
		return runner.ScriptResult{}, fmt.Errorf("failed to make script executable: %w", err)
	}

	var cmd *exec.Cmd
	scriptTrimmed := strings.TrimLeft(script, " \t\r\n")
	if strings.HasPrefix(scriptTrimmed, "#!") {
		cmd = exec.Command(tmpFile.Name())
	} else {
		cmd = exec.Command("bash", tmpFile.Name())
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	env := os.Environ()
	for key, value := range envVars {
		env = append(env, fmt.Sprintf("%s=%s", key, value))
	}
	env = append(env, fmt.Sprintf("RAPIDFORGE_BIN=%s", executablePath))
	cmd.Env = env

	err = cmd.Run()

	fmt.Println(stderr.String())

	result := runner.ScriptResult{
		Output: stdout.String(),
		Error:  stderr.String(),
	}

	if exitErr, ok := err.(*exec.ExitError); ok {
		result.ExitCode = exitErr.ExitCode()
	} else if err != nil {
		// Non-exit error (command not found, etc.)
		result.ExitCode = -1
		return result, fmt.Errorf("failed to execute script: %w", err)
	}

	return result, nil
}
