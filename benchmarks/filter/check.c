#define _POSIX_C_SOURCE 200809L
#include <assert.h>
#include <float.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

typedef double scan(const float *, size_t, float);
extern scan reference, masked, packed, packed8, fixed;
enum { N = 4096, SETS = 16, CASES = 4101 + 254 * 64 * 3 + 3 };
static float input[SETS][N];
static double expected[SETS];

static int same(double a, double b) {
    return memcmp(&a, &b, sizeof a) == 0;
}

static void prepare(uint32_t state) {
    for (int k = 0; k < SETS; ++k) {
        for (size_t i = 0; i < N; ++i) {
            state = state * 1664525u + 1013904223u;
            input[k][i] = ((int)(state >> 8) - 8388608) * 0x1p-22f;
        }
        expected[k] = reference(input[k], N, 0.125f);
    }
}

static int verify(scan *fn) {
    // These results follow directly from the contract, independent of C.
    const float special[] = {NAN, -INFINITY, -0.0f, 0.0f, FLT_TRUE_MIN, 1, 2, INFINITY};
    const float cancellation[] = {0x1p54f, 1.0f, -0x1p54f, 2.0f};
    if (!same(fn(NULL, 0, 0), 0.0) ||
        !same(fn(special, 8, NAN), 0.0) ||
        !same(fn(special, 8, 1), INFINITY) ||
        !same(fn(special, 5, 0), (double)FLT_TRUE_MIN) ||
        !same(fn(cancellation, 4, -INFINITY), 2.0)) return 0;
    // A speculative four-lane sum of these values can round differently.
    // The span check must discard it and restart at the first element.
    float restart[128] = {0x1p54f, 1, 1, 1, 1, 1, 1, 1};
    if (!same(fn(restart, 128, 0.5f), 0x1p54)) return 0;
    int checked = 6;
    // Exercise every normal threshold exponent, vector tails, and values
    // just below, at and above the exclusive exponent bound.
    for (uint32_t e = 1; e < 255; ++e) {
        uint32_t bits = e << 23;
        float limit;
        memcpy(&limit, &bits, sizeof limit);
        for (int n = 4; n < 68; ++n) {
            uint32_t bound = e + 29 - (n < 8 ? 2 : n < 16 ? 3 : n < 32 ? 4 : n < 64 ? 5 : 6);
            for (int delta = -1; delta <= 1; ++delta) {
                float data[68];
                for (int i = 0; i < n; ++i) {
                    uint32_t v = bits + (uint32_t)i;
                    memcpy(&data[i], &v, sizeof v);
                }
                uint32_t edge = ((bound > 255 ? 255 : bound) << 23) + delta;
                memcpy(&data[n / 2], &edge, sizeof edge);
                if (!same(fn(data, n, limit), reference(data, n, limit))) return 0;
                ++checked;
            }
        }
    }
    // Maximal fixed-point terms cover every lane in two complete blocks.
    for (unsigned delta = 0; delta <= 1; ++delta) {
        float block[257];
        for (size_t j = 0; j < 257; ++j) block[j] = 0x1.fffffep4f;
        if (delta) block[255] = 32;
        if (!same(fn(block, 257, 1), reference(block, 257, 1))) return 0;
        ++checked;
    }
    float samples[N];
    for (size_t i = 0; i < N; ++i) {
        uint32_t bits = (uint32_t)i * 2654435761u;
        memcpy(&samples[i], &bits, sizeof bits);
    }
    for (size_t n = 1; n <= N; ++n) {
        float threshold = samples[n/2];
        if (!same(fn(samples, n, threshold), reference(samples, n, threshold))) return 0;
    }
    assert(checked + N == CASES);
    return 1;
}

static uint64_t now(void) {
    struct timespec ts;
    assert(clock_gettime(CLOCK_MONOTONIC, &ts) == 0);
    return (uint64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}

static double measure(scan *fn) {
    double output[SETS];
    uint64_t start = now();
    for (int k = 0; k < SETS; ++k) output[k] = fn(input[k], N, 0.125f);
    uint64_t ns = now() - start;
    assert(!memcmp(expected, output, sizeof output));
    return (double)ns / (N * SETS);
}

#ifdef SEARCH
#include "build/variants.h"
int main(void) {
    prepare(83);
    enum { COUNT = sizeof candidates / sizeof *candidates };
    int passed[COUNT];
    // Checks use private inputs. Finish every worker before starting clocks.
    #pragma omp parallel for schedule(dynamic)
    for (int i = 0; i < COUNT; ++i) passed[i] = verify(candidates[i].fn);
    for (int i = 0; i < COUNT; ++i) {
        scan *fn = candidates[i].fn;
        if (!passed[i]) continue;
        measure(fn);
        printf("%d", candidates[i].id);
        for (int t = 0; t < 10; ++t) printf(" %.8f", measure(fn));
        puts("");
    }
}
#else
extern scan above, original;
int main(int argc, char **argv) {
    const struct { const char *name; scan *fn; } variants[] = {
        {"C", reference}, {"MaskedC", masked}, {"PackedC", packed},
#ifdef __AVX2__
        {"AVX2C", packed8}, {"FixedC", fixed},
#endif
#ifdef REPLAY
        {"Direct", original}, {"Selected", above}
#else
        {"Direct", above}
#endif
    };
    const int count = sizeof variants / sizeof *variants;
    prepare(391);
    for (int i = 0; i < count; ++i) assert(verify(variants[i].fn));
    printf("Ordered sums checked bit-for-bit on %d cases per implementation\n", CASES);
    if (argc == 1) return 0;
    assert(argc == 2 && !strcmp(argv[1], "--bench"));
    for (int t = 0; t <= 10; ++t) {
        double totals[sizeof variants / sizeof *variants] = {0};
        for (int round = 0; round < 2 * count; ++round) {
            for (int j = 0; j < count; ++j) {
                int i = (j + round + t) % count;
                totals[i] += measure(variants[i].fn);
            }
        }
        if (t) {
            for (int i = 0; i < count; ++i) printf("%s %.6f\n", variants[i].name, totals[i] / count / 2);
        }
    }
}
#endif
