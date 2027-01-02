# Use the donor's independent C23 oracle and controls on a different program.
include Makefile
OUT = build/transfer
AXIC = build/axic
.PHONY: transfer
transfer: export AXI_KNOWLEDGE =
transfer: build/c-profile build/axic
	mkdir -p $(OUT)
	$(AXIC) -recipe core-0 transfer/queue.axi >$(OUT)/direct.s
	$(AXIC) transfer/queue.axi >$(OUT)/shared.s
	as --64 $(OUT)/direct.s -o $(OUT)/direct.o
	objcopy --redefine-sym dispatch=original $(OUT)/direct.o
	as --64 $(OUT)/shared.s -o $(OUT)/shared.o
	$(AXIC) -emit query $(OUT)/shared.o >$(OUT)/query.json
	python3 -c 'import json; q=json.load(open("$(OUT)/query.json")); u,=q["reused_operations"]; assert q["graph_id"] != u["source_graph"] and u["rules"] == ["paired-window-sort"] and q["measured"]["ns_per_element"] is None'
	$(CC) $(FLAGS) -DREPLAY -Dstable_sort=dispatch $(OUT)/shared.o $(OUT)/direct.o c/*.c check.c -o $(OUT)/replay
	$(OUT)/replay --bench >$(OUT)/comparison.txt
	head -1 $(OUT)/comparison.txt
	PYTHONPATH=../common python3 -B -c 'import qualify; qualify.compare(open("$(OUT)/comparison.txt").read().splitlines())'
