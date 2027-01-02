#include <stddef.h>
#include <stdint.h>

static int qualifies(int32_t value, int32_t threshold) {
    return value >= threshold;
}

// Keep the earliest run on a tie. Return [0,0] if none qualifies.
uint32_t reference(const int32_t *values, size_t n, int32_t threshold,
                   uint64_t *result, size_t capacity) {
    if (capacity < 2)
        return 0;
    size_t best = 0, start = 0;
    for (size_t i = 0; i < n;) {
        if (!qualifies(values[i], threshold)) {
            ++i;
            continue;
        }
        size_t first = i++;
        while (i < n && qualifies(values[i], threshold))
            ++i;
        if (i - first > best) {
            start = first;
            best = i - first;
        }
    }
    result[0] = start;
    result[1] = best;
    return 1;
}
