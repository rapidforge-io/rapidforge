package services

import "testing"

func TestGetRunnerMRuby(t *testing.T) {
	runner := GetRunner(MRubyRunner)
	if runner == nil {
		t.Fatal("GetRunner(mruby) returned nil")
	}
}

// The interpreter runners extract a binary and libs into a temp dir, so a new
// instance per run leaks a directory per request.
func TestGetRunnerIsSharedAcrossCalls(t *testing.T) {
	for _, runnerType := range []RunnerType{BashRunner, LuaRunner, MRubyRunner} {
		if GetRunner(runnerType) == nil {
			t.Fatalf("GetRunner(%s) returned nil", runnerType)
		}
	}

	if GetRunner(LuaRunner) != GetRunner(LuaRunner) {
		t.Fatal("GetRunner(lua) created a second instance; its temp dir leaks per request")
	}
	if GetRunner(MRubyRunner) != GetRunner(MRubyRunner) {
		t.Fatal("GetRunner(mruby) created a second instance; its temp dir leaks per request")
	}
}
