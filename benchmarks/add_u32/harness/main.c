#include "../../common/runner.h"

#include <stdio.h>
#include <string.h>

uint32_t expected_value(uint32_t a, uint32_t b) {
    return (uint32_t)((uint64_t)a + b);
}

#if defined(EVOLVE) || defined(REPLAY)
#define MAP_SYMBOL axi_add
#include "../../common/map/compare.h"
#else
extern map_function c_scalar, c_optimized, axi_add;

static const struct variant variants[] = {
    {"c_scalar", c_scalar},
    {"c_optimized", c_optimized},
    {"axi", axi_add},
};

int main(int argc, char **argv) {
    if (argc > 2 || (argc == 2 && strcmp(argv[1], "--bench") != 0)) {
        fprintf(stderr, "usage: %s [--bench]\n", argv[0]);
        return 2;
    }
    const size_t count = sizeof(variants) / sizeof(*variants);
    for (size_t i = 0; i < count; ++i) {
        check_contract(variants[i].run);
        fprintf(stderr, "%s passed add_u32 revision 1\n", variants[i].name);
    }
    if (argc == 2)
        measure(variants, count);
    return 0;
}
#endif
