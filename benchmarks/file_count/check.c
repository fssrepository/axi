#define _POSIX_C_SOURCE 200809L
#include "c/count.h"
#include <assert.h>
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

enum { length = 1 << 20, iterations = 8 };
static char path[] = "build/lines-XXXXXX";
static uint8_t data[length];
static const size_t path_len = sizeof path - 1;
static int64_t expected;
static int fd;

static void fill(uint32_t seed) {
    fd = mkstemp(path);
    assert(fd >= 0);
    for (size_t i = 0; i < length; ++i) {
        seed = 1664525u * seed + 1013904223u;
        data[i] = (seed >> 28) == 1 ? '\n' : (uint8_t)(seed >> 16);
        expected += data[i] == '\n';
    }
}

static void prepare(size_t size) {
    assert(!ftruncate(fd, 0));
    assert(pwrite(fd, data, size, 0) == (ssize_t)size);
}

static int verify(scan *fn) {
    const uint8_t *name = (const uint8_t *)path;
    if (fn(NULL, 0) != -ENOENT || fn(name, path_len + 1) != -EINVAL ||
        fn(data, 4096) != -ENAMETOOLONG || fn((const uint8_t *)".", 1) != -EISDIR)
        return 0;
    for (size_t n = 0; n <= 128; ++n) {
        prepare(n);
        if (fn(name, path_len) != reference(name, path_len)) return 0;
    }
    const size_t sizes[] = {2047, 2048, 2049, 16383, 16384, 16385, 32767, 32768, 32769, length};
    for (size_t i = 0; i < sizeof sizes / sizeof *sizes; ++i) {
        prepare(sizes[i]);
        if (fn(name, path_len) != reference(name, path_len)) return 0;
    }
    return fn(name, path_len) == expected;
}

static uint64_t now(void) {
    struct timespec t;
    assert(!clock_gettime(CLOCK_MONOTONIC, &t));
    return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

static double sample(scan *fn) {
    uint64_t start = now();
    for (int i = 0; i < iterations; ++i)
        assert(fn((const uint8_t *)path, path_len) == expected);
    return (now() - start) / (double)(length * iterations);
}

static void cleanup(void) {
    assert(!close(fd));
    assert(!unlink(path));
}

#ifdef SEARCH
#include "build/variants.h"
int main(void) {
    fill(17);
    for (size_t i = 0; i < sizeof candidates / sizeof *candidates; ++i) {
        scan *fn = candidates[i].fn;
        if (!verify(fn)) continue;
        printf("%d", candidates[i].id);
        sample(fn);
        for (int t = 0; t < 10; ++t) printf(" %.8f", sample(fn));
        puts("");
    }
    cleanup();
}
#else
int main(int argc, char **argv) {
    fill(991);
    assert(verify(count_file));
    assert(verify(packed));
    assert(verify(batched));
#ifdef REPLAY
    extern scan original;
    assert(verify(original));
    scan *variants[] = {reference, packed, batched, original, count_file};
    const char *names[] = {"C", "PackedC", "BatchedC", "Direct", "Selected"};
#else
    scan *variants[] = {reference, packed, batched, count_file};
    const char *names[] = {"C", "PackedC", "BatchedC", "Direct"};
#endif
    puts("File count checked on 144 cases per implementation");
    if (argc > 1) {
        assert(argc == 2 && !strcmp(argv[1], "--bench"));
        const int count = sizeof variants / sizeof *variants;
        for (int t = 0; t <= 10; ++t) {
            for (int i = 0; i < count; ++i) {
                int v = (i + t) % count;
                double timing = sample(variants[v]);
                if (t) printf("%s %.8f\n", names[v], timing);
            }
        }
    }
    cleanup();
}
#endif
