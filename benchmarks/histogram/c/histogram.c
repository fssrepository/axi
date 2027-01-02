#include "histogram.h"

Histogram reference(const uint8_t *data, size_t n) {
    Histogram result = {};
    for (size_t i = 0; i < n; ++i) ++result.bins[data[i]];
    return result;
}

Histogram unrolled(const uint8_t *data, size_t n) {
    Histogram result = {};
    size_t i = 0;
    for (; n - i >= 8; i += 8)
        for (size_t j = 0; j < 8; ++j) ++result.bins[data[i + j]];
    for (; i < n; ++i) ++result.bins[data[i]];
    return result;
}

static inline Histogram multiple(const uint8_t *data, size_t n, size_t tables) {
    if (n < 256) return reference(data, n);
    Histogram counts[4] = {};
    size_t i = 0;
    for (; n - i >= 8; i += 8)
        for (size_t j = 0; j < 8; ++j) ++counts[j % tables].bins[data[i + j]];
    for (; i < n; ++i) ++counts[0].bins[data[i]];
    for (size_t j = 0; j < 256; ++j)
        for (size_t k = 1; k < tables; ++k) counts[0].bins[j] += counts[k].bins[j];
    return counts[0];
}

Histogram paired(const uint8_t *data, size_t n) { return multiple(data, n, 2); }
Histogram split(const uint8_t *data, size_t n) { return multiple(data, n, 4); }
