//go:build !windows

package service

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestServiceTemplateRender(t *testing.T) {
	data := buildUnitFileData(&Options{
		Name:        "myapp",
		Description: "My App service",
		Executable:  "/usr/local/bin/myapp",
		WorkDir:     "/usr/local/bin",
		Linux:       &LinuxOptions{},
	})

	var buf bytes.Buffer
	if err := serviceTmpl.Execute(&buf, data); err != nil {
		t.Fatalf("template execute failed: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, `Description=My App service`) {
		t.Errorf("missing Description in output: %s", out)
	}
	if !strings.Contains(out, `WorkingDirectory=/usr/local/bin`) {
		t.Errorf("missing WorkingDirectory in output: %s", out)
	}
	if !strings.Contains(out, `ExecStart="/usr/local/bin/myapp"`) {
		t.Errorf("ExecStart path not quoted correctly: %s", out)
	}
	if !strings.Contains(out, `After=network.target`) {
		t.Errorf("missing After in output: %s", out)
	}
}

func TestServiceTemplateRenderPathWithSpaces(t *testing.T) {
	data := buildUnitFileData(&Options{
		Name:       "test",
		Executable: "/opt/my apps/server",
		WorkDir:    "/opt/my apps",
		Linux:      &LinuxOptions{},
	})

	var buf bytes.Buffer
	if err := serviceTmpl.Execute(&buf, data); err != nil {
		t.Fatalf("template execute failed: %v", err)
	}

	if !strings.Contains(buf.String(), `ExecStart="/opt/my apps/server"`) {
		t.Errorf("path with spaces not quoted: %s", buf.String())
	}
}

func TestServiceTemplateRenderWithOptions(t *testing.T) {
	user := "myapp"
	group := "myapp"
	data := buildUnitFileData(&Options{
		Name:        "myapp",
		Description: "desc",
		Executable:  "/usr/bin/myapp",
		WorkDir:     "/var/lib/myapp",
		Args:        []string{"--config", "/etc/myapp.yaml"},
		Env:         []string{"FOO=bar"},
		Linux: &LinuxOptions{
			After:      []string{"network-online.target"},
			User:       user,
			Group:      group,
			ExtraLines: []string{"NoNewPrivileges=true"},
		},
	})

	var buf bytes.Buffer
	if err := serviceTmpl.Execute(&buf, data); err != nil {
		t.Fatalf("template execute failed: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, `After=network-online.target`) {
		t.Errorf("missing After: %s", out)
	}
	if !strings.Contains(out, `User=myapp`) {
		t.Errorf("missing User: %s", out)
	}
	if !strings.Contains(out, `Environment=FOO=bar`) {
		t.Errorf("missing Environment: %s", out)
	}
	if !strings.Contains(out, `--config`) {
		t.Errorf("missing args in ExecStart: %s", out)
	}
	if !strings.Contains(out, `NoNewPrivileges=true`) {
		t.Errorf("missing extra lines: %s", out)
	}
}

func TestStartServiceEmptyName(t *testing.T) {
	err := StartService("", "desc", nil)
	if err == nil {
		t.Fatal("expected error for empty name")
	}
	if err.Error() != "service name must not be empty" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestStartServiceWithOptionsNil(t *testing.T) {
	err := StartServiceWithOptions(nil)
	if err == nil {
		t.Fatal("expected error for nil options")
	}
}
