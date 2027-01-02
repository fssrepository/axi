BUILD = build
include ../common/c23.mk
RUNNER = $(BUILD)/add_u32
HARNESS = harness/main.c ../common/check.c ../common/measure.c
COMPILER = ../../compiler
include ../common/compiler.mk
AXIC = $(BUILD)/axic
OBJECTS = $(BUILD)/c_scalar.o $(BUILD)/c_optimized.o $(BUILD)/axi.o

.DELETE_ON_ERROR:

.PHONY: check sanitize bench

check: $(RUNNER)
	./$(RUNNER)

sanitize:
	$(MAKE) check BUILD=build/sanitize FLAGS="$(FLAGS) -O1 -g -fno-omit-frame-pointer -fsanitize=address,undefined -fno-sanitize-recover=all"

$(BUILD):
	mkdir -p $@

$(AXIC): $(AXIC_SOURCES) | $(BUILD)
	cd $(COMPILER) && go build -trimpath -o $(abspath $@) ./cmd/axic

$(BUILD)/axi.s: axi/add_u32.axi $(AXIC)
	$(AXIC) $< > $@

$(BUILD)/axi.o: $(BUILD)/axi.s
	$(AS) --64 $< -o $@

$(BUILD)/c_scalar.o: c/add_u32.c ../common/contract.h ../common/guard.h Makefile $(BUILD)/c-profile | $(BUILD)
	$(CC) $(FLAGS) -fno-tree-vectorize -Dadd_u32=c_scalar -c $< -o $@

$(BUILD)/c_optimized.o: c/add_u32.c ../common/contract.h ../common/guard.h Makefile $(BUILD)/c-profile | $(BUILD)
	$(CC) $(FLAGS) -Dadd_u32=c_optimized -c $< -o $@

$(RUNNER): $(HARNESS) ../common/runner.h ../common/contract.h ../common/guard.h $(OBJECTS) Makefile
	$(CC) $(FLAGS) $(HARNESS) $(OBJECTS) -o $@

bench: $(RUNNER)
	./$(RUNNER) --bench

PROGRAM = add_u32
SYMBOL = axi_add
WORKLOAD = add_u32-n1024-warm-v1
CONTROL = $(BUILD)/c_optimized.o
RECIPES = scalar sse2-tail
include ../common/map/evolve.mk
