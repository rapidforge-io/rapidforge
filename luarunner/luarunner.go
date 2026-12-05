package luarunner

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/rapidforge-io/rapidforge/runner"
)

// LuaRunner embeds the Lua executable and manages script execution
type LuaRunner struct {
	luaPath string
	libPath string
	tempDir string
	// shellExec: the embedded lua is a shell/binary polyglot (APE), which the
	// kernel refuses to exec directly in some environments ("exec format
	// error"); handing the path to sh as an argument runs it as a script. Set
	// only for the embedded binary — a real ELF is exec'd directly.
	shellExec bool
}

//go:embed lua
//go:embed libs/*
var embedFS embed.FS

// findSystemLua attempts to locate the system's Lua executable
func findSystemLua() (string, error) {
	luaNames := []string{"lua", "lua5.1", "lua5.2", "lua5.3", "lua5.4"}

	for _, name := range luaNames {
		path, err := exec.LookPath(name)
		if err == nil {
			return path, nil
		}
	}

	return "", fmt.Errorf("no system Lua installation found")
}

// extractLibraries extracts embedded Lua libraries to the specified directory
func extractLibraries(destDir string) error {
	entries, err := embedFS.ReadDir("libs")
	if err != nil {
		return fmt.Errorf("failed to read embedded libraries: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		content, err := embedFS.ReadFile(filepath.Join("libs", entry.Name()))
		if err != nil {
			return fmt.Errorf("failed to read embedded library %s: %w", entry.Name(), err)
		}

		libPath := filepath.Join(destDir, entry.Name())
		if err := os.WriteFile(libPath, content, 0644); err != nil {
			return fmt.Errorf("failed to write library %s: %w", entry.Name(), err)
		}
	}

	return nil
}

// NewLuaRunner initializes LuaRunner by first checking for system Lua,
// falling back to embedded binary if necessary
func NewLuaRunner() (*LuaRunner, error) {
	// Create a temporary directory for libraries
	tmpDir, err := os.MkdirTemp("", "golua")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %w", err)
	}

	// Create libs subdirectory
	libsDir := filepath.Join(tmpDir, "libs")
	if err := os.MkdirAll(libsDir, 0755); err != nil {
		os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("failed to create libs directory: %w", err)
	}

	// Extract libraries
	if err := extractLibraries(libsDir); err != nil {
		os.RemoveAll(tmpDir)
		return nil, err
	}

	// Try to find system Lua first
	luaPath, err := findSystemLua()
	shellExec := false
	if err != nil {
		// Fall back to embedded binary
		luaPath = filepath.Join(tmpDir, "lua")
		luaData, err := embedFS.ReadFile("lua")
		if err != nil {
			os.RemoveAll(tmpDir)
			return nil, fmt.Errorf("failed to read embedded lua binary: %w", err)
		}

		if err := os.WriteFile(luaPath, luaData, 0755); err != nil {
			os.RemoveAll(tmpDir)
			return nil, fmt.Errorf("failed to write lua binary: %w", err)
		}
		shellExec = true
	}

	return &LuaRunner{
		luaPath:   luaPath,
		libPath:   libsDir,
		tempDir:   tmpDir,
		shellExec: shellExec,
	}, nil
}

// Cleanup removes temporary files
func (lr *LuaRunner) Cleanup() error {
	if lr.tempDir != "" {
		return os.RemoveAll(lr.tempDir)
	}
	return nil
}

// Run executes a Lua script and returns the result
func (lr *LuaRunner) Run(script string, envVars map[string]string) (runner.ScriptResult, error) {
	var result runner.ScriptResult

	executablePath := envVars["RAPIDFORGE_BIN"]
	if executablePath == "" {
		var err error
		executablePath, err = os.Executable()
		if err != nil {
			return result, fmt.Errorf("failed to locate rapidforge binary: %w", err)
		}
	}

	// The runner instance is shared, so the script file must be unique per run.
	tmp, err := os.CreateTemp(lr.tempDir, "script-*.lua")
	if err != nil {
		return result, fmt.Errorf("failed to create script file: %w", err)
	}
	scriptFile := tmp.Name()
	defer os.Remove(scriptFile)

	if _, err := tmp.WriteString(script); err != nil {
		tmp.Close()
		return result, fmt.Errorf("failed to write script file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return result, fmt.Errorf("failed to close script file: %w", err)
	}

	// Env vars go into the process environment, never onto a shell command line:
	// request data becomes env var *names* (FORM_*, URL_PARAM_*, HEADER_*), and a
	// shell would execute whatever a name contains.
	var cmd *exec.Cmd
	if lr.shellExec {
		// sh gets the interpreter and script as argv, so it parses nothing but
		// the polyglot prologue in the interpreter itself.
		cmd = exec.Command("sh", lr.luaPath, scriptFile)
	} else {
		cmd = exec.Command(lr.luaPath, scriptFile)
	}
	cmd.Env = append(os.Environ(),
		"LUA_PATH="+lr.libPath+"/?.lua;",
		"RAPIDFORGE_BIN="+executablePath,
	)
	for key, value := range envVars {
		cmd.Env = append(cmd.Env, key+"="+value)
	}

	// Capture output and errors
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	// Run the command
	err = cmd.Run()

	// Capture the output and error messages
	result.Output = outBuf.String()
	result.Error = errBuf.String()

	// Get the exit code
	if exitErr, ok := err.(*exec.ExitError); ok {
		result.ExitCode = exitErr.ExitCode()
	} else if err != nil {
		result.ExitCode = 1 // General failure
		return result, fmt.Errorf("failed to run script: %w", err)
	} else {
		result.ExitCode = 0 // Success
	}

	return result, nil
}
