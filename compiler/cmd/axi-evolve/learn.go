package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/program"
)

// Publish the projected operation only after replaying the source decision.
// Serialize merging different benchmarks and targets into a single index.
func learn(source, entry, selection, destination string) error {
	cpu := os.Getenv("AXI_CPU")
	s, err := aim.ReadSnapshot(selection, cpu)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	src, ok, err := program.ProgramSource(source, raw)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("operation learning requires a program source")
	}
	base, err := program.Prepare(src, cpu)
	if err != nil {
		return err
	}
	learned, err := base.Learn(&s, entry)
	if err != nil || learned.Operation == "" {
		return err
	}
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	lock, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	k, err := program.ReadKnowledge(destination)
	if os.IsNotExist(err) {
		k = program.Knowledge{Schema: program.OperationSchema}
	} else if err != nil {
		return err
	}
	k.Operations = slices.DeleteFunc(k.Operations, func(old aim.OperationUse) bool {
		return old.Target == learned.Target && old.Operation == learned.Operation && old.SourceGraph == learned.SourceGraph
	})
	k.Operations = append(k.Operations, learned)
	slices.SortFunc(k.Operations, func(a, b aim.OperationUse) int {
		return cmp.Or(cmp.Compare(a.Operation, b.Operation), cmp.Compare(a.Target, b.Target), cmp.Compare(a.SourceGraph, b.SourceGraph))
	})
	save(destination, k)
	return nil
}
