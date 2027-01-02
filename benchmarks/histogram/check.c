#define _POSIX_C_SOURCE 200809L
#include "c/histogram.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

enum { length = 4096, profiles = 4, iterations = 64 };
static uint8_t data[profiles][length];
static Histogram outputs[iterations], expected[profiles];

static void fill(uint32_t seed) {
    for (size_t i = 0; i < length; ++i) {
        seed = 1664525u * seed + 1013904223u;
        data[0][i] = seed >> 24;
        data[1][i] = 255;
        data[2][i] = (uint8_t)i;
        data[3][i] = seed >> 30 ? 0 : data[0][i];
    }
    for (int p = 0; p < profiles; ++p) expected[p] = reference(data[p], length);
}

static size_t verify(scan *fn) {
    size_t checked = 0;
    for (int p = 0; p < profiles; ++p) {
        Histogram prefix = {};
        for (size_t n = 0; n <= length; ++n) {
            Histogram actual = fn(n ? data[p] : NULL, n);
            if (memcmp(&actual, &prefix, sizeof actual)) return 0;
            ++checked;
            if (n < length) ++prefix.bins[data[p][n]];
        }
    }
    return checked;
}

static uint64_t now(void) {
    struct timespec t;
    assert(clock_gettime(CLOCK_MONOTONIC, &t) == 0);
    return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

static double sample(scan *fn) {
    uint64_t start = now();
    for (int i = 0; i < iterations; ++i) outputs[i] = fn(data[i % profiles], length);
    uint64_t elapsed = now() - start;
    for (int i = 0; i < iterations; ++i)
        assert(!memcmp(&outputs[i], &expected[i % profiles], sizeof(Histogram)));
    return elapsed / (double)(length * iterations);
}

#ifdef SEARCH
#include "build/variants.h"
int main(void) {
    fill(17);
    for (size_t i = 0; i < sizeof candidates / sizeof *candidates; ++i) {
        scan *fn = candidates[i].fn;
        if (verify(fn) != AXI_EXPECTED_CHECKS) continue;
        printf("%d", candidates[i].id);
        sample(fn);
        for (int t = 0; t < 10; ++t) printf(" %.8f", sample(fn));
        puts("");
    }
}
#else
int main(int argc, char **argv) {
    fill(991);
#ifdef REPLAY
    extern scan original;
    scan *variants[] = {reference, unrolled, paired, split, original, histogram};
    const char *names[] = {"C", "UnrolledC", "PairedC", "SplitC", "Direct", "Selected"};
#else
    scan *variants[] = {reference, unrolled, paired, split, histogram};
    const char *names[] = {"C", "UnrolledC", "PairedC", "SplitC", "Direct"};
#endif
    const int count = sizeof variants / sizeof *variants;
    for (int i = 0; i < count; ++i) assert(verify(variants[i]) == profiles * (length + 1));
    printf("Histogram checked on %d cases per implementation\n", profiles * (length + 1));
    if (argc == 1) return 0;
    assert(argc == 2 && !strcmp(argv[1], "--bench"));
    for (int t = 0; t <= 10; ++t) {
        for (int i = 0; i < count; ++i) {
            int v = (i + t) % count;
            double timing = sample(variants[v]);
            if (t) printf("%s %.8f\n", names[v], timing);
        }
    }
}
#endif
