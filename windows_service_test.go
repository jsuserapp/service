//go:build windows

package service

import "testing"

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
