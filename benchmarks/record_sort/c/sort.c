#include "sort.h"

void reference(Row *rows, size_t n) {
    size_t i = 1;
    while (i < n && rows[i - 1].key <= rows[i].key) ++i;
    for (; i < n; ++i) {
        Row item = rows[i];
        size_t j = i;
        while (j && rows[j - 1].key > item.key) {
            rows[j] = rows[j - 1];
            --j;
        }
        rows[j] = item;
    }
}

// Give C the same guarded algorithm as the optimized Axi version.
static inline void distribute(Row *rows, size_t n, bool window, bool paired) {
    if (n < 32 || n > 1024 || (paired && n % 2)) {
        reference(rows, n);
        return;
    }
    size_t i = 1;
    while (i < n && rows[i - 1].key <= rows[i].key) ++i;
    if (i == n) return;
    int64_t lo = rows[0].key, hi = lo;
    if (window) {
        lo -= 32;
        hi += 31;
    } else {
        for (i = 1; i < n; ++i) {
            if (rows[i].key < lo) lo = rows[i].key;
            if (rows[i].key > hi) hi = rows[i].key;
        }
    }
    if (hi - lo >= 256) { reference(rows, n); return; }
    size_t next[window ? 64 : 256];
    Row sorted[1024];
    size_t range = (size_t)(hi - lo) + 1;
    for (i = 0; i < range; ++i) next[i] = 0;
    const size_t step = paired ? 2 : 1;
    for (i = 0; i < n; i += step) {
        size_t a = (size_t)(rows[i].key - lo);
        size_t b = paired ? (size_t)(rows[i + 1].key - lo) : 0;
        if (window && (a | b) >= range) {
            reference(rows, n);
            return;
        }
        ++next[a];
        if (paired) ++next[b];
    }
    size_t position = 0;
    for (i = 0; i < range; ++i) {
        size_t count = next[i];
        next[i] = position;
        position += count;
    }
    for (i = 0; i < n; i += step)
        for (size_t j = i; j < i + step; ++j) sorted[next[rows[j].key - lo]++] = rows[j];
    for (i = 0; i < n; ++i) rows[i] = sorted[i];
}

void counting(Row *rows, size_t n) { distribute(rows, n, false, false); }
void windowed(Row *rows, size_t n) { distribute(rows, n, true, false); }
void paired(Row *rows, size_t n) { distribute(rows, n, true, true); }
