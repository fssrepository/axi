# Use one C profile for direct checks, offline search and independent replay.
ifeq ($(origin CC),default)
CC := $(if $(shell command -v gcc-15),gcc-15,gcc)
endif
FLAGS = -std=c23 -Wall -Wextra -Wpedantic -Werror -O3 -fno-lto
export CC FLAGS

# Rebuild C objects if a caller changes compiler or flags in the same tree.
.DEFAULT_GOAL := check
.PHONY: check-toolchain
$(BUILD)/c-profile: check-toolchain ../common/c23.mk
	@mkdir -p $(@D)
	@printf 'static_assert(__STDC_VERSION__ >= 202311L);\n' | $(CC) $(FLAGS) -x c -fsyntax-only -
	@{ $(CC) --version | head -1; echo "$(CC) $(FLAGS)"; echo "Axi CPU $(AXI_CPU)"; } > $@.tmp
	@if cmp -s $@.tmp $@; then rm $@.tmp; else mv $@.tmp $@; fi
