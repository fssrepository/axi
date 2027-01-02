#define _POSIX_C_SOURCE 200809L
#include <assert.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

typedef uint64_t scan(const unsigned char *, size_t, uint64_t *, size_t);
extern scan reference, packed;
enum { N = 8192, SETS = 16, CASES = 6565 };
static unsigned char input[SETS][N];
static uint64_t expected[SETS][N], work[SETS][N], counts[SETS];

// Independent oracle. Enumerate starts by looking at the preceding byte.
static uint64_t oracle(const unsigned char *text, size_t n, uint64_t *a, size_t slots) {
    size_t count = 0;
    for (size_t i = 0; i < n; ++i) {
        if (!text[i]) return UINT64_MAX;
        if (!i || text[i-1] == '\n') ++count;
    }
    if (count > slots) return UINT64_MAX;
    count = 0;
    for (size_t i = 0; i < n; ++i)
        if (!i || text[i-1] == '\n') a[count++] = i;
    return count;
}

static int check(scan *fn, const unsigned char *s, size_t n, size_t slots) {
    uint64_t a[N+2], b[N+2];
    size_t bytes = (slots+2) * sizeof *a;
    memset(a, 0x5a, bytes);
    memcpy(b, a, bytes);
    uint64_t count = oracle(s, n, b+1, slots);
    return fn(s, n, a+1, slots) == count && !memcmp(a, b, bytes);
}

static int verify(scan *fn) {
    if (fn(NULL, 0, NULL, 0)) return 0;
    unsigned char text[N];
    size_t cases = 1;
    for (size_t n = 0, patterns = 1; n <= 7; ++n, patterns *= 3) {
        for (size_t j = 0; j < patterns; ++j) {
            size_t digits = j;
            for (size_t i = 0; i < n; ++i, digits /= 3) text[i] = "x\n"[digits%3];
            if (!check(fn,text,n,n) || !check(fn,text,n,n/2)) return 0;
            cases += 2;
        }
    }
    assert(cases + 4 == CASES);
    memset(text,'\n',N);
    if (!check(fn,text,N,N) || !check(fn,text,N,N-1)) return 0;
    memset(text,0xff,N);
    if (!check(fn,text,N,1)) return 0;
    text[N-1]=0;
    return check(fn,text,N,1);
}

static void prepare(uint32_t seed) {
    for (int j = 0; j < SETS; ++j) {
        for (int i = 0; i < N; ++i) {
            seed = seed * 1664525u + 1013904223u;
            input[j][i] = seed >> 26 ? 'x' : '\n';
        }
        counts[j] = oracle(input[j], N, expected[j], N);
    }
}

static uint64_t now(void) {
    struct timespec ts;
    assert(clock_gettime(CLOCK_MONOTONIC, &ts) == 0);
    return (uint64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}

static double measure(scan *fn) {
    uint64_t results[SETS];
    uint64_t start = now();
    for (int i = 0; i < SETS; ++i) results[i] = fn(input[i], N, work[i], N);
    uint64_t elapsed = now() - start;
    for (int i = 0; i < SETS; ++i) {
        assert(results[i] == counts[i]);
        assert(!memcmp(work[i], expected[i], counts[i] * sizeof(uint64_t)));
    }
    return (double)elapsed / (N * SETS);
}

#ifdef SEARCH
#include <omp.h>
#include "build/variants.h"
int main(void) {
    prepare(83);
    enum { COUNT = sizeof candidates / sizeof *candidates };
    int passed[COUNT];
    #pragma omp parallel for schedule(dynamic)
    for (int j = 0; j < COUNT; ++j) passed[j] = verify(candidates[j].fn);
    // Stop parallel verification workers spinning during serial timing.
    omp_pause_resource_all(omp_pause_hard);
    // A small search round can finish before the CPU has warmed up.
    // Rotate the starting point as in record_sort, including during warm-up.
    double samples[COUNT][10];
    uint64_t start = now();
    int offset = 0;
    do {
        for (int j = 0; j < COUNT; ++j) {
            int i = (j + offset) % COUNT;
            if (passed[i]) measure(candidates[i].fn);
        }
        offset = (offset + 1) % COUNT;
    } while (now() - start < 5000000);
    for (int t = 0; t < 10; ++t) {
        for (int j = 0; j < COUNT; ++j) {
            int i = (j + t * 37) % COUNT;
            if (!passed[i]) continue;
            double total = 0;
            for (int k = 0; k < 4; ++k) total += measure(candidates[i].fn);
            samples[i][t] = total / 4;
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
extern scan line_index, original;
int main(int argc, char **argv) {
#ifdef REPLAY
    scan *variants[] = {reference, packed, original, line_index};
#else
    scan *variants[] = {reference, packed, line_index};
#endif
    const char *names[] = {"C","PackedC","Direct","Selected"};
    const int count = sizeof variants / sizeof *variants;
    prepare(391);
    for (int i=0;i<count;++i) assert(verify(variants[i]));
    printf("Line offsets and untouched output checked on %d cases per implementation\n",CASES);
    if (argc==1) return 0;
    assert(argc==2 && !strcmp(argv[1],"--bench"));
    for (int t=0;t<=10;++t) {
        double totals[sizeof variants / sizeof *variants] = {0};
        for (int r=0;r<4*count;++r)
            for (int j=0;j<count;++j) {
                int i=(j+r+t)%count;
                totals[i]+=measure(variants[i]);
            }
        if (t) for (int i=0;i<count;++i) printf("%s %.6f\n",names[i],totals[i]/(4*count));
    }
}
#endif
