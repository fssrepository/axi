#ifndef AXI_MAP_U32_RUNNER_H
#define AXI_MAP_U32_RUNNER_H

#include "contract.h"

struct variant {
    const char *name;
    map_function *run;
};

uint32_t expected_value(uint32_t a, uint32_t b);
void check_contract(map_function *run);
void measure(const struct variant *variants, size_t count);

#endif
