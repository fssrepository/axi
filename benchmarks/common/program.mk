BUILD = build
include ../common/c23.mk
COMPILER = ../../compiler
include ../common/compiler.mk
COST_PROFILE ?= $(if $(AI_USAGE),task,machine)
export AXI_CPU COST_PROFILE AI_USAGE
REFERENCES = $(wildcard c/*.c)
CPU_FLAG = $(if $(AXI_CPU),-cpu $(AXI_CPU))
LOCAL_SNAPSHOT = build/$(PROGRAM).selection.json
ifeq ($(AXI_CPU),avx2)
check-toolchain:
	@grep -qw avx2 /proc/cpuinfo || { echo "AVX2 required for this benchmark" >&2; exit 1; }
endif

.DELETE_ON_ERROR:
.PHONY: check bench

check: build/check
	./$<

build/axic: $(AXIC_SOURCES)
	mkdir -p build
	cd $(COMPILER) && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o $(abspath $@) ./cmd/axic

build/$(PROGRAM).s: axi/$(PROGRAM).axi $(wildcard axi/*.axi) build/axic $(BUILD)/c-profile
	build/axic $(CPU_FLAG) $< > $@

build/check: build/$(PROGRAM).s $(REFERENCES) check.c $(wildcard c/*.h) Makefile ../common/program.mk $(BUILD)/c-profile
	$(CC) $(FLAGS) build/$(PROGRAM).s $(REFERENCES) check.c -o $@

bench: build/check
	./$< --bench

SNAPSHOT = $(LOCAL_SNAPSHOT)
.PHONY: evolve replay compare history
history:
	python3 ../common/evolve.py history $(RECIPE)

compare: replay
	./build/replay --bench

build/axi-evolve: build/axic $(wildcard $(COMPILER)/cmd/axi-evolve/*.go)
	cd $(COMPILER) && CGO_ENABLED=0 go build -trimpath -o $(abspath $@) ./cmd/axi-evolve

evolve: check build/axi-evolve
	python3 ../common/evolve.py build axi/$(PROGRAM).axi $(SCOPE)
	$(MAKE) replay SNAPSHOT=build/next.json
	python3 ../common/evolve.py select build/next.json $(LOCAL_SNAPSHOT)

replay: $(BUILD)/c-profile build/axic build/$(PROGRAM).s
	build/axic $(CPU_FLAG) -snapshot $(SNAPSHOT) -scope $(SCOPE) axi/$(PROGRAM).axi >build/selected.s
	as --64 build/$(PROGRAM).s -o build/direct.o
	objcopy $(foreach name,$(SYMBOLS),--redefine-sym $(name)=$(if $(filter $(name),$(firstword $(SYMBOLS))),original,original_$(name))) build/direct.o
	as --64 build/selected.s -o build/selected.o
	$(CC) $(FLAGS) -DREPLAY build/selected.o build/direct.o $(REFERENCES) check.c -o build/replay
	./build/replay
	build/axic -emit aim build/selected.o

.PHONY: qualify
qualify: replay
	python3 ../common/qualify.py

.PHONY: compile-times
compile-times: build/axi-evolve $(BUILD)/c-profile
	build/axi-evolve compile-times axi/$(PROGRAM).axi $(SNAPSHOT)
