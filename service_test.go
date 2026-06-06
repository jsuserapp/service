package service

import (
	"context"
	"testing"
	"time"
)

func TestNormalizeOptionsDefaults(t *testing.T) {
	opt := &Options{
		Name: "myapp",
		Run:  func(ctx context.Context) {},
	}
	if err := normalizeOptions(opt); err != nil {
		t.Fatalf("normalizeOptions failed: %v", err)
	}
	if opt.Description != "myapp service" {
		t.Errorf("Description = %q, want %q", opt.Description, "myapp service")
	}
	if opt.DisplayName != "myapp service" {
		t.Errorf("DisplayName = %q, want %q", opt.DisplayName, "myapp service")
	}
	if opt.Executable == "" {
		t.Error("Executable should be set")
	}
	if opt.WorkDir == "" {
		t.Error("WorkDir should be set")
	}
	if opt.StopTimeout != 30*time.Second {
		t.Errorf("StopTimeout = %v, want 30s", opt.StopTimeout)
	}
	if opt.Linux == nil {
		t.Fatal("Linux options should be initialized")
	}
	if len(opt.Linux.After) != 1 || opt.Linux.After[0] != "network.target" {
		t.Errorf("Linux.After = %v", opt.Linux.After)
	}
	if opt.Linux.Restart != "always" {
		t.Errorf("Linux.Restart = %q", opt.Linux.Restart)
	}
	if opt.Linux.EnableOnInstall == nil || !*opt.Linux.EnableOnInstall {
		t.Error("EnableOnInstall should default to true")
	}
	if opt.Windows == nil {
		t.Fatal("Windows options should be initialized")
	}
	if opt.Windows.InstallEventLog == nil || !*opt.Windows.InstallEventLog {
		t.Error("InstallEventLog should default to true")
	}
}

func TestBuildExecStart(t *testing.T) {
	got := buildExecStart("/usr/bin/app", []string{"--foo", "bar baz"})
	want := `"/usr/bin/app" "--foo" "bar baz"`
	if got != want {
		t.Errorf("buildExecStart() = %q, want %q", got, want)
	}
}

func TestNormalizeOptionsNil(t *testing.T) {
	if err := normalizeOptions(nil); err == nil {
		t.Fatal("expected error for nil options")
	}
}

func TestEffectiveStartType(t *testing.T) {
	opt := &Options{Name: "x", StartType: StartTypeDefault}
	if got := effectiveStartType(opt); got != StartAutomatic {
		t.Errorf("effectiveStartType() = %v, want StartAutomatic", got)
	}
}
