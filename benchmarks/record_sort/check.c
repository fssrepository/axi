#define _POSIX_C_SOURCE 200809L
#include "c/sort.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

enum { N = 64, BATCH = 128, LIMIT = 1025, CASES = 3284 + 8 * 12 };
static Row input[BATCH][N], expected[BATCH][N], work[BATCH][N];

static Row row(int32_t key, uint32_t i) {
    return (Row){key, i, 0xabcdef0123456789ULL ^ ((uint64_t)i << 34) ^ (uint32_t)key};
}

// Independent of the sorting algorithm. Strictly increasing original indices
// within each key, plus unchanged records, exclude omissions and duplicates.
static int valid(const Row *before, const Row *after, size_t n) {
    for (size_t i = 0; i < n; ++i) {
        size_t id = after[i].original;
        if (id >= n || memcmp(&before[id], &after[i], sizeof(Row))) return 0;
        if (i && (after[i-1].key > after[i].key ||
                  (after[i-1].key == after[i].key && after[i-1].original >= id))) return 0;
    }
    return 1;
}

static int check(scan *fn, const Row *src, size_t n) {
    Row a[LIMIT+2], b[LIMIT+2];
    size_t bytes = (n + 2) * sizeof(Row);
    memset(a, 0xa5, bytes);
    memcpy(a+1, src, n * sizeof(Row));
    memcpy(b, a, bytes);
    reference(b+1, n);
    fn(a+1, n);
    return !memcmp(a, b, bytes) && valid(src, a+1, n);
}

static size_t verify(scan *fn) {
    Row src[LIMIT];
    size_t count = 0;
    fn(NULL, 0);
    for (unsigned n = 0, patterns = 1; n <= 7; ++n, patterns *= 3) {
        for (unsigned pattern = 0; pattern < patterns; ++pattern) {
            unsigned digits = pattern;
            for (unsigned i = 0; i < n; ++i, digits /= 3)
                src[i] = row((int)(digits % 3) - 1, i);
            if (!check(fn, src, n)) return 0;
            ++count;
        }
    }
    for (int kind = 0; kind < 4; ++kind) {
        for (int i = 0; i < N; ++i) {
            int32_t keys[] = {i, -i, 0, i % 2 ? INT32_MIN : INT32_MAX};
            src[i] = row(keys[kind], i);
        }
        if (!check(fn, src, N)) return 0;
        ++count;
    }
    const unsigned sizes[] = {31, 32, 33, 63, 64, 65, 1024, 1025};
    for (size_t s = 0; s < sizeof sizes / sizeof *sizes; ++s) {
        unsigned n = sizes[s];
        for (int kind = 0; kind < 12; ++kind) {
            for (unsigned i = 0; i < n; ++i) {
                int k = (int)((i * 13) % 31);
                int32_t keys[] = {
                    INT32_MIN + k, INT32_MAX - k, k - 15, (int)(n - i),
                    i % 2 ? 0 : 255, i % 2 ? 0 : 256,
                    i == n - 1 ? -5 : (int)i / 8, i % 2 ? INT32_MIN : INT32_MAX,
                    i == n - 1 ? -32 : k, i == n - 1 ? 31 : k,
                    i == n - 1 ? -33 : k, i == n - 1 ? 32 : k
                };
                src[i] = row(keys[kind], i);
            }
            if (!check(fn, src, n)) return 0;
            ++count;
        }
    }
    return count;
}

static void prepare(uint32_t state) {
    for (int k = 0; k < BATCH; ++k) {
        for (unsigned i = 0; i < N; ++i) {
            state = state * 1664525u + 1013904223u;
            input[k][i] = row((int)(state >> 27) - 16, i);
        }
        memcpy(expected[k], input[k], sizeof input[k]);
        reference(expected[k], N);
        assert(valid(input[k], expected[k], N));
    }
}

static uint64_t now(void) {
    struct timespec ts;
    assert(clock_gettime(CLOCK_MONOTONIC, &ts) == 0);
    return (uint64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}

static double measure(scan *fn) {
    memcpy(work, input, sizeof work);
    uint64_t start = now();
    for (int k = 0; k < BATCH; ++k) fn(work[k], N);
    uint64_t elapsed = now() - start;
    assert(!memcmp(expected, work, sizeof work));
    return (double)elapsed / (N * BATCH);
}

#ifdef SEARCH
#include "build/variants.h"
int main(void) {
    prepare(42);
    enum { COUNT = sizeof candidates / sizeof *candidates };
    double samples[COUNT][10];
    int passed[COUNT];
    for (int i = 0; i < COUNT; ++i) {
        passed[i] = verify(candidates[i].fn) == AXI_EXPECTED_CHECKS;
        if (passed[i]) measure(candidates[i].fn);
    }
    for (int t = 0; t < 10; ++t) {
        for (int j = 0; j < COUNT; ++j) {
            int i = (j + t * 37) % COUNT;
            if (passed[i]) samples[i][t] = measure(candidates[i].fn);
        }
    }
    for (int i = 0; i < COUNT; ++i) {
        if (!passed[i]) continue;
        printf("%d", candidates[i].id);
        for (int t = 0; t < 10; ++t) printf(" %.8f", samples[i][t]);
        puts("");
    }
}
#else
extern scan stable_sort, original;
int main(int argc, char **argv) {
#ifdef REPLAY
    scan *variants[] = {reference, counting, windowed, paired, original, stable_sort};
#else
    scan *variants[] = {reference, counting, windowed, paired, stable_sort};
#endif
    const char *names[] = {"C", "CountingC", "WindowC", "PairedC", "Direct", "Selected"};
    const int count = sizeof variants / sizeof *variants;
    prepare(173);
    for (int i = 0; i < count; ++i) assert(verify(variants[i]) == CASES);
    printf("Stable order, fields and bounds checked on %d cases per implementation\n", CASES);
    if (argc == 1) return 0;
    assert(argc == 2 && !strcmp(argv[1], "--bench"));
    enum { ROUNDS = 24 };
    for (int t = 0; t <= 10; ++t) {
        double totals[sizeof variants / sizeof *variants] = {0};
        for (int round = 0; round < ROUNDS; ++round) {
            for (int j = 0; j < count; ++j) {
                int i = (j + round + t) % count;
                totals[i] += measure(variants[i]);
            }
        }
        if (t) {
            for (int i = 0; i < count; ++i) printf("%s %.6f\n", names[i], totals[i] / ROUNDS);
        }
    }
}
#endif
