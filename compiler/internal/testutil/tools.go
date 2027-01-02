package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func Run(t *testing.T, dir, tool string, args ...string) {
	t.Helper()
	if tool == "cc" {
		tool = os.Getenv("CC")
		if tool == "" {
			tool = "gcc-15"
			if _, err := exec.LookPath(tool); err != nil {
				tool = "gcc"
			}
		}
		args = append([]string{"-std=c23"}, args...)
	}
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", tool, err, out)
	}
}

func Write(t *testing.T, dir, path, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
