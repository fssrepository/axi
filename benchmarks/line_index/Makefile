PROGRAM = lines
SYMBOLS = line_index
SCOPE = local/line-index-n8192-v1
include ../common/program.mk
FLAGS += -fopenmp
ifeq ($(AXI_CPU),avx2)
FLAGS += -mavx2
endif

.PHONY: cli
cli: build/offsets build/offsets-c

build/offsets: axi/cli.axi axi/blocks.axi build/axic
	build/axic -o $@ $<

build/offsets-c: cli/main.c build/c-profile
	$(CC) $(FLAGS) cli/main.c -o $@
