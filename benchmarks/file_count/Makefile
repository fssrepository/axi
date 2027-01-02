PROGRAM = count
SYMBOLS = count_file newlines
SCOPE = local/file-count-1MiB-v1
include ../common/program.mk

.PHONY: cli
cli: build/file-count

build/file-count: axi/cli.axi axi/counter.axi build/axic
	build/axic -o $@ $<
