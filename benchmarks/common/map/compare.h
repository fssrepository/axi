#include "../runner.h"
#include <stdio.h>
#include <string.h>

extern map_function c_optimized, scalar, sse2_tail, sse2_mask, sse2_negate, MAP_SYMBOL;
static const struct variant variants[] = {
    {"c_optimized", c_optimized},
#ifdef REPLAY
    {"selected", MAP_SYMBOL},
#else
    {"scalar", scalar},
    {"sse2-tail", sse2_tail},
#ifdef MASK_RECIPES
    {"sse2-mask", sse2_mask},
    {"sse2-negate", sse2_negate},
#endif
#endif
};

int main(int argc, char **argv) {
    if (argc > 1 && strcmp(argv[1], "--bench") != 0)
        return 2;
    const size_t count = sizeof(variants) / sizeof(*variants);
    struct variant active[sizeof(variants) / sizeof(*variants)];
    size_t selected = 0;
    for (size_t i = 0; i < count; ++i) {
        int include = argc <= 2 || i == 0;
        for (int j = 2; j < argc; ++j)
            include |= strcmp(argv[j], variants[i].name) == 0;
        if (!include)
            continue;
        check_contract(variants[i].run);
        active[selected++] = variants[i];
        fprintf(stderr, "%s passed map revision 1\n", variants[i].name);
    }
    if (argc > 1)
        measure(active, selected);
    return 0;
}
