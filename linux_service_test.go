//go:build !windows

package service

import (
	"bytes"
	"strings"
	"testing"
)

func TestServiceTemplateRender(t *testing.T) {
	content := struct {
		Desc    string
		Path    string
		WorkDir string
	}{
		Desc:    "My App service",
		Path:    "/usr/local/bin/myapp",
		WorkDir: "/usr/local/bin",
	}

	var buf bytes.Buffer
	if err := serviceTmpl.Execute(&buf, content); err != nil {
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
}

func TestServiceTemplateRenderPathWithSpaces(t *testing.T) {
	content := struct {
		Desc    string
		Path    string
		WorkDir string
	}{
		Desc:    "test",
		Path:    "/opt/my apps/server",
		WorkDir: "/opt/my apps",
	}

	var buf bytes.Buffer
	if err := serviceTmpl.Execute(&buf, content); err != nil {
		t.Fatalf("template execute failed: %v", err)
	}

	if !strings.Contains(buf.String(), `ExecStart="/opt/my apps/server"`) {
		t.Errorf("path with spaces not quoted: %s", buf.String())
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
