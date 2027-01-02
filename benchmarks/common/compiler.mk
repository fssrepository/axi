AXIC_SOURCES = $(COMPILER)/go.mod $(wildcard $(COMPILER)/*.go $(COMPILER)/*/*.go \
  $(COMPILER)/internal/source/*.go $(COMPILER)/cmd/axic/*.go $(COMPILER)/common/linux_amd64/*.s)

# Keep the direct C comparison independent of project knowledge. The
# offline search may seed a new program and publish its replayed decision.
export AXI_KNOWLEDGE = off
export AXI_LEARN ?= ../../evolve/operations.json
