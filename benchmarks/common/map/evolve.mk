# The map harness supplies the operation's oracle and C control.
OBJCOPY = objcopy
SOURCE = axi/$(PROGRAM).axi
COMMON = ../common
MAP_OBJECTS = $(RECIPES:%=$(BUILD)/%.o)
MAP_HEADERS = $(COMMON)/runner.h $(COMMON)/contract.h $(COMMON)/map/compare.h
SNAPSHOT = axi/evolve/$(PROGRAM).selection.json
LOCAL_SCOPE = local/$(WORKLOAD)
SCOPE = i5-1335U/linux-6.8/powersave/$(WORKLOAD)

.PHONY: evolve history replay
history:
	python3 $(COMMON)/evolve.py history $(RECIPE)

$(MAP_OBJECTS): $(BUILD)/%.o: $(SOURCE) $(AXIC) Makefile $(COMMON)/map/evolve.mk
	$(AXIC) -recipe $* $< > $(BUILD)/$*.s
	$(AS) --64 $(BUILD)/$*.s -o $@
	$(OBJCOPY) --redefine-sym $(SYMBOL)=$(subst -,_,$*) $@

$(BUILD)/compare: $(HARNESS) $(MAP_HEADERS) $(CONTROL) $(MAP_OBJECTS) Makefile $(COMMON)/map/evolve.mk
	$(CC) $(FLAGS) -DEVOLVE $(HARNESS) $(CONTROL) $(MAP_OBJECTS) -o $@

replay: $(CONTROL) $(AXIC)
	$(AXIC) -scope $(SCOPE) -snapshot $(SNAPSHOT) $(SOURCE) > $(BUILD)/selected.s
	$(AS) --64 $(BUILD)/selected.s -o $(BUILD)/selected.o
	$(CC) $(FLAGS) -DREPLAY $(HARNESS) $(CONTROL) $(BUILD)/selected.o -o $(BUILD)/replay
	./$(BUILD)/replay
	$(AXIC) -emit query $(BUILD)/selected.o

evolve: $(BUILD)/compare
	python3 $(COMMON)/evolve.py $(BUILD) $(SOURCE) $(LOCAL_SCOPE) $(RECIPES)
	$(MAKE) replay SNAPSHOT=$(BUILD)/next.json SCOPE=$(LOCAL_SCOPE)
	AXI_CPU= python3 $(COMMON)/evolve.py select $(BUILD)/next.json $(BUILD)/$(PROGRAM).selection.json
