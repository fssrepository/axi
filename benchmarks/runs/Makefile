PROGRAM = runs
SYMBOLS = longest qualifies
SCOPE = local/runs-i32-mixed-n1024-v5
include ../common/program.mk
ifeq ($(AXI_CPU),avx2)
FLAGS += -mavx2
endif

.PHONY: profiles
profiles: replay
	python3 ../common/qualify.py --profiles
