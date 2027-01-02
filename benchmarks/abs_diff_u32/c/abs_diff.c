#include "../../common/guard.h"

map_function c_optimized;

int c_optimized(const uint32_t *left, size_t n,
                const uint32_t *right, size_t right_count,
                uint32_t *output, size_t capacity) {
    if (!valid_buffers(left, n, right, right_count, output, capacity))
        return 1;
    for (size_t i = 0; i < n; ++i) {
        const uint32_t x = left[i], y = right[i];
        output[i] = x < y ? y - x : x - y;
    }
    return 0;
}
