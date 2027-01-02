#ifndef AXI_MAP_U32_GUARD_H
#define AXI_MAP_U32_GUARD_H

#include "contract.h"

// The benchmark targets a flat address space. Compare distances rather
// than forming pointers past either end or ordering unrelated C pointers.
static int overlaps(uintptr_t a, uintptr_t b, size_t bytes) {
    return (a < b ? b - a : a - b) < bytes;
}

static inline int valid_buffers(const uint32_t *left, size_t n,
                                const uint32_t *right, size_t right_count,
                                uint32_t *output, size_t capacity) {
    if (n != right_count || n > capacity || n > SIZE_MAX / sizeof(uint32_t))
        return 0;
    if (n == 0)
        return 1;
    if (!left || !right || !output)
        return 0;

    const size_t bytes = n * sizeof(uint32_t);
    const uintptr_t a = (uintptr_t)left;
    const uintptr_t b = (uintptr_t)right;
    const uintptr_t dst = (uintptr_t)output;
    const uintptr_t last_start = UINTPTR_MAX - (bytes - 1);
    if (a > last_start || b > last_start || dst > last_start ||
        overlaps(a, dst, bytes) || overlaps(b, dst, bytes))
        return 0;
    return 1;
}

#endif
