#include "../../common/runner.h"

// The signed 64-bit difference is exact for every pair of u32 inputs.
uint32_t expected_value(uint32_t a, uint32_t b) {
    int64_t delta = (int64_t)a - b;
    return (uint32_t)(delta < 0 ? -delta : delta);
}

#define MAP_SYMBOL abs_diff
#define MASK_RECIPES
#include "../../common/map/compare.h"
