PROGRAM = filter
SYMBOLS = above
SCOPE = local/filter-f32-n4096-v1
include ../common/program.mk
FLAGS += -ffp-contract=off -fopenmp
ifeq ($(AXI_CPU),avx2)
FLAGS += -march=native
endif
