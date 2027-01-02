BUILD = build
include ../common/c23.mk
COMPILER = ../../compiler
include ../common/compiler.mk
AXIC = $(BUILD)/axic
PROGRAM = abs_diff
SYMBOL = abs_diff
WORKLOAD = abs_diff-u32-n1024-warm-v1
CONTROL = $(BUILD)/c.o
HARNESS = harness/main.c ../common/check.c ../common/measure.c
RECIPES = scalar sse2-tail sse2-mask sse2-negate
include ../common/map/evolve.mk

.DELETE_ON_ERROR:
.PHONY: check bench sanitize replay

check: $(BUILD)/compare
	./$<

$(BUILD):
	mkdir -p $@

$(AXIC): $(AXIC_SOURCES) | $(BUILD)
	cd $(COMPILER) && go build -trimpath -o $(abspath $@) ./cmd/axic

$(BUILD)/c.o: c/abs_diff.c $(COMMON)/guard.h $(MAP_HEADERS) Makefile $(BUILD)/c-profile | $(BUILD)
	$(CC) $(FLAGS) -c $< -o $@

bench: $(BUILD)/compare
	./$< --bench

sanitize:
	$(MAKE) check BUILD=build/sanitize FLAGS="$(FLAGS) -O1 -g -fno-omit-frame-pointer -fsanitize=address,undefined -fno-sanitize-recover=all"
