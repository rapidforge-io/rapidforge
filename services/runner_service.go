package services

import (
	"fmt"
	"sync"

	"github.com/rapidforge-io/rapidforge/bashrunner"
	"github.com/rapidforge-io/rapidforge/luarunner"
	"github.com/rapidforge-io/rapidforge/mrubyrunner"
	"github.com/rapidforge-io/rapidforge/runner"
)

type RunnerType string

const (
	BashRunner  RunnerType = "bash"
	LuaRunner   RunnerType = "lua"
	MRubyRunner RunnerType = "mruby"
)

// The interpreter runners extract a binary and their libs into a temp dir, so
// they are created once per process instead of once per run: a per-run instance
// leaked a temp dir on every request. Their per-run files are unique, so sharing
// one instance across concurrent requests is safe.
var (
	luaOnce   sync.Once
	luaRunner runner.Runner
	mrubyOnce sync.Once
	mrubyRun  runner.Runner
)

// failedRunner reports setup failure instead of panicking on a nil runner or
// silently running the script under the wrong interpreter.
type failedRunner struct{ err error }

func (f failedRunner) Run(string, map[string]string) (runner.ScriptResult, error) {
	return runner.ScriptResult{ExitCode: -1}, f.err
}

func GetRunner(runnerType RunnerType) runner.Runner {
	switch runnerType {
	case LuaRunner:
		luaOnce.Do(func() {
			lr, err := luarunner.NewLuaRunner()
			if err != nil {
				luaRunner = failedRunner{err: fmt.Errorf("lua runner unavailable: %w", err)}
				return
			}
			luaRunner = lr
		})
		return luaRunner
	case MRubyRunner:
		mrubyOnce.Do(func() {
			mr, err := mrubyrunner.NewMRubyRunner()
			if err != nil {
				mrubyRun = failedRunner{err: fmt.Errorf("mruby runner unavailable: %w", err)}
				return
			}
			mrubyRun = mr
		})
		return mrubyRun
	default:
		return bashrunner.NewBashRunner()
	}
}
