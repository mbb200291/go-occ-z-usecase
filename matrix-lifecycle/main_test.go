package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mbb200291/go-occ-z/occ"
)

var _ occ.TargetAdapter = cells{}
var _ occ.Command = (*point)(nil)

func TestLifecycleChild(t *testing.T) {
	if os.Getenv("MATRIX_LIFECYCLE_CHILD") != "1" {
		return
	}
	if err := run(2, 12, false); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentLifecycle(t *testing.T) {
	for i := 0; i < 3; i++ {
		tmp := t.TempDir()
		cmd := exec.Command(os.Args[0], "-test.run=^TestLifecycleChild$", "-test.v")
		cmd.Env = append(os.Environ(), "MATRIX_LIFECYCLE_CHILD=1", "TMPDIR="+tmp)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("lifecycle failed: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "PASS: all 4 cells are absent") {
			t.Fatalf("missing success marker: %s", out)
		}
		dirs, err := filepath.Glob(filepath.Join(tmp, "occ-matrix-lifecycle-*", "cells"))
		if err != nil || len(dirs) != 1 {
			t.Fatalf("expected one cells directory: %v, %v", dirs, err)
		}
		entries, err := os.ReadDir(dirs[0])
		if err != nil || len(entries) != 0 {
			t.Fatalf("expected empty cells directory: %v, %v", entries, err)
		}
	}
}
