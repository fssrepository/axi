#include "runner.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define CHECK(condition) do { \
    if (!(condition)) { \
        fprintf(stderr, "%s:%d: %s failed\n", __FILE__, __LINE__, #condition); \
        exit(EXIT_FAILURE); \
    } \
} while (0)

static void check_examples(map_function *run) {
    uint32_t a[] = {1, UINT32_MAX, 7};
    uint32_t b[] = {2, 1, 0};
    uint32_t out[] = {99, 99, 99, 99};
    CHECK(run(a, 3, b, 3, out, 4) == 0);
    CHECK(out[0] == expected_value(1, 2) && out[1] == expected_value(UINT32_MAX, 1) &&
          out[2] == expected_value(7, 0) && out[3] == 99);
    CHECK(run(NULL, 0, NULL, 0, NULL, 0) == 0);

    // Input aliasing is legal, including partial overlap and adjacency to output.
    uint32_t shared[] = {3, 5, 8, 0, 0};
    CHECK(run(shared, 2, shared, 2, out, 2) == 0);
    CHECK(out[0] == expected_value(3, 3) && out[1] == expected_value(5, 5));
    CHECK(run(shared, 2, shared + 1, 2, shared + 3, 2) == 0);
    CHECK(shared[3] == expected_value(3, 5) && shared[4] == expected_value(5, 8));
}

static void check_rejections(map_function *run) {
    uint32_t data[] = {4, 8, 15, 16, 23, 42, 3, 9, 7, 1, 2, 3};
    uint32_t snapshot[sizeof(data) / sizeof(*data)];
    memcpy(snapshot, data, sizeof(data));
    uint32_t *a = data + 1, *b = data + 5, *out = data + 9;
    const size_t oversized = SIZE_MAX / sizeof(*data) + 1;
    const size_t wraps = SIZE_MAX / sizeof(*data);

    #define REJECT(...) do { \
        CHECK(run(__VA_ARGS__) == 1); \
        CHECK(memcmp(data, snapshot, sizeof(data)) == 0); \
    } while (0)
    REJECT(a, 3, b, 2, out, 3);
    REJECT(a, 0, b, 3, out, 3);
    REJECT(a, 3, b, 3, out, 2);
    REJECT(NULL, 3, b, 3, out, 3);
    REJECT(a, 3, NULL, 3, out, 3);
    REJECT(a, 3, b, 3, NULL, 3);
    REJECT(a, 3, b, 3, a, 3);
    REJECT(a, 3, b, 3, b, 3);
    REJECT(a, 3, b, 3, a + 1, 3);
    REJECT(a, 3, b, 3, b - 1, 3);
    REJECT(a, oversized, b, oversized, out, oversized);
    REJECT(a, wraps, b, wraps, out, wraps);
    #undef REJECT
}

static void check_boundaries(map_function *run) {
    enum { max_length = 257 };
    uint32_t a[max_length], b[max_length], out[max_length + 2];
    for (size_t n = 0; n <= max_length; ++n) {
        for (size_t i = 0; i < n; ++i) {
            a[i] = UINT32_MAX - (uint32_t)i;
            b[i] = (uint32_t)(i * i);
        }
        memset(out, 0xa5, sizeof(out));
        CHECK(run(a, n, b, n, out + 1, n) == 0);
        CHECK(out[0] == 0xa5a5a5a5 && out[n + 1] == 0xa5a5a5a5);
        for (size_t i = 0; i < n; ++i) {
            CHECK(a[i] == UINT32_MAX - i && b[i] == i * i);
            CHECK(out[i + 1] == expected_value(a[i], b[i]));
        }
    }
}

void check_contract(map_function *run) {
    check_examples(run);
    check_rejections(run);
    check_boundaries(run);
}
