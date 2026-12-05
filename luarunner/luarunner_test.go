package luarunner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func writeFakeKVCLI(t *testing.T, dir string) string {
	t.Helper()

	path := filepath.Join(dir, "rapidforge-cli.sh")
	script := `#!/bin/sh
STORE_DIR=$(dirname "$0")
STORE_FILE="$STORE_DIR/kv-store.txt"
touch "$STORE_FILE"

cmd="$1"
shift

key=""
value=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --key)
      key="$2"
      shift 2
      ;;
    --value)
      value="$2"
      shift 2
      ;;
    *)
      shift
      ;;
  esac
done

get_value() {
  awk -F '\t' -v k="$1" '$1 == k { print substr($0, index($0, FS) + 1); found=1; exit } END { if (!found) exit 1 }' "$STORE_FILE"
}

delete_key() {
  if grep -Fq "$(printf '%s\t' "$1")" "$STORE_FILE"; then
    grep -Fv "$(printf '%s\t' "$1")" "$STORE_FILE" > "$STORE_FILE.tmp"
    mv "$STORE_FILE.tmp" "$STORE_FILE"
    exit 0
  fi
  exit 1
}

case "$cmd" in
  set)
    grep -Fv "$(printf '%s\t' "$key")" "$STORE_FILE" > "$STORE_FILE.tmp" || true
    printf '%s\t%s\n' "$key" "$value" >> "$STORE_FILE.tmp"
    mv "$STORE_FILE.tmp" "$STORE_FILE"
    ;;
  get)
    get_value "$key"
    ;;
  del)
    delete_key "$key"
    ;;
  list)
    cut -f1 "$STORE_FILE" | sed '/^$/d' | sort
    ;;
  *)
    exit 2
    ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("failed to write fake cli: %v", err)
	}

	return path
}

func TestLuaRunnerKVHelpers(t *testing.T) {
	tempDir := t.TempDir()
	fakeCLI := writeFakeKVCLI(t, tempDir)

	runner, err := NewLuaRunner()
	if err != nil {
		t.Fatalf("NewLuaRunner() error = %v", err)
	}
	defer runner.Cleanup()

	script := `local kv = require('kv')
local ok, err = kv.set('alpha', 'one')
if not ok then
  error(err)
end

local value = kv.get('alpha')
print('value=' .. tostring(value))

local missing = kv.get('missing')
print('missing=' .. tostring(missing))

local keys = kv.list()
print('count=' .. tostring(#keys))
print('first=' .. tostring(keys[1]))

local deleted = kv.del('alpha')
print('deleted=' .. tostring(deleted))

local deletedMissing = kv.del('missing')
print('deleted_missing=' .. tostring(deletedMissing))
`

	result, err := runner.Run(script, map[string]string{
		"RAPIDFORGE_BIN": fakeCLI,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("Run() exit code = %d, stderr = %s", result.ExitCode, result.Error)
	}

	expected := []string{
		"value=one",
		"missing=nil",
		"count=1",
		"first=alpha",
		"deleted=true",
		"deleted_missing=false",
	}
	for _, item := range expected {
		if !strings.Contains(result.Output, item) {
			t.Fatalf("Run() output missing %q\noutput:\n%s", item, result.Output)
		}
	}
}

// Env var names come from request data (FORM_*, URL_PARAM_*, HEADER_*), so they
// must never be interpreted by a shell.
func TestRunDoesNotExecuteEnvVarNames(t *testing.T) {
	runner, err := NewLuaRunner()
	if err != nil {
		t.Fatalf("NewLuaRunner() error = %v", err)
	}
	t.Cleanup(func() { _ = runner.Cleanup() })

	marker := filepath.Join(t.TempDir(), "pwned")

	result, err := runner.Run(`print(os.getenv('FORM_$(touch `+marker+`)') or 'clean')`, map[string]string{
		"FORM_$(touch " + marker + ")": "x",
		"FORM_A=1; touch " + marker:    "y",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("Run() exit code = %d, stderr = %s", result.ExitCode, result.Error)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("env var name was executed by a shell (marker %s exists)", marker)
	}
	if strings.Contains(result.Output, marker) {
		t.Fatalf("env var name leaked into the process command line: %s", result.Output)
	}
}

// One runner instance is shared by every request, so concurrent runs must not
// overwrite each other's script file.
func TestRunConcurrent(t *testing.T) {
	runner, err := NewLuaRunner()
	if err != nil {
		t.Fatalf("NewLuaRunner() error = %v", err)
	}
	t.Cleanup(func() { _ = runner.Cleanup() })

	var wg sync.WaitGroup
	failures := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			want := fmt.Sprintf("run-%d", i)
			res, err := runner.Run("print('"+want+"')", nil)
			if err != nil {
				failures <- fmt.Sprintf("run %d: error %v", i, err)
				return
			}
			if strings.TrimSpace(res.Output) != want {
				failures <- fmt.Sprintf("run %d: got %q, want %q", i, res.Output, want)
			}
		}(i)
	}
	wg.Wait()
	close(failures)

	for failure := range failures {
		t.Error(failure)
	}
}

// The embedded interpreter is a shell/binary polyglot, which some kernels refuse
// to exec directly. That path is covered here because it is the one production
// uses (the machine running the tests usually has a system lua).
func TestRunViaShellWithEmbeddedInterpreter(t *testing.T) {
	dir := t.TempDir()
	libsDir := filepath.Join(dir, "libs")
	if err := os.MkdirAll(libsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := extractLibraries(libsDir); err != nil {
		t.Fatal(err)
	}

	luaData, err := embedFS.ReadFile("lua")
	if err != nil {
		t.Fatal(err)
	}
	luaPath := filepath.Join(dir, "lua")
	if err := os.WriteFile(luaPath, luaData, 0755); err != nil {
		t.Fatal(err)
	}

	runner := &LuaRunner{luaPath: luaPath, libPath: libsDir, tempDir: dir, shellExec: true}
	if res, err := runner.Run("print('probe')", nil); err != nil || res.ExitCode != 0 {
		t.Skipf("embedded interpreter does not run here: %v %v", err, res.Error)
	}

	marker := filepath.Join(dir, "pwned")
	res, err := runner.Run("print('ok')", map[string]string{
		"FORM_$(touch " + marker + ")": "x",
	})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("Run() error = %v, exit = %d, stderr = %s", err, res.ExitCode, res.Error)
	}
	if strings.TrimSpace(res.Output) != "ok" {
		t.Fatalf("Run() output = %q, want \"ok\"", res.Output)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("env var name was executed by a shell")
	}
}
