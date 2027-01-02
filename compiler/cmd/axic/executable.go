package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fssrepository/axi/compiler/program"
)

func buildExecutable(path, out, recipe, cpu string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	src, ok, err := program.ProgramSource(path, raw)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("-o requires a structured Axi program")
	}
	if filepath.Ext(out) == ".axi" {
		return fmt.Errorf("refusing to overwrite an Axi source")
	}
	a, err := program.BuildFile(path, src, recipe, "", nil, cpu)
	if err != nil {
		return err
	}
	image, err := a.Executable()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(out), ".axic-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(image)
	if err == nil {
		err = f.Chmod(0755)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), out)
}
