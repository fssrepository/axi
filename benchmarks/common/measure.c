#define _POSIX_C_SOURCE 200809L
#include "runner.h"

#include <stdio.h>
#include <stdlib.h>
#include <time.h>

enum { max_elements = 1 << 20, target_elements = 1 << 23, trials = 12 };
static const size_t lengths[] = {8, 9, 1024, 65536, max_elements};
_Alignas(64) static uint32_t left[max_elements], right[max_elements];
_Alignas(64) static uint32_t output[max_elements + 1];

static uint32_t input_a(size_t i) {
    return (uint32_t)i * UINT32_C(2654435761);
}

static uint32_t input_b(size_t i) {
    return (uint32_t)i * UINT32_C(1013904223) + UINT32_C(314159);
}

static uint64_t now_ns(void) {
    struct timespec ts;
    if (clock_gettime(CLOCK_MONOTONIC, &ts) != 0) {
        perror("clock_gettime");
        exit(EXIT_FAILURE);
    }
    return (uint64_t)ts.tv_sec * UINT64_C(1000000000) + ts.tv_nsec;
}

static double sample(const struct variant *variant, size_t n, size_t calls) {
    for (size_t i = 0; i < n; ++i)
        output[i] = ~expected_value(left[i], right[i]);
    output[n] = 0xabcdef01;

    // Separate translation units and no LTO keep every call observable.
    int status = 0;
    uint64_t start = now_ns();
    for (size_t i = 0; i < calls; ++i)
        status |= variant->run(left, n, right, n, output, n);
    uint64_t elapsed = now_ns() - start;

    if (status || output[n] != 0xabcdef01) {
        fprintf(stderr, "%s rejected or overran length %zu\n", variant->name, n);
        exit(EXIT_FAILURE);
    }
    for (size_t i = 0; i < n; ++i) {
        uint32_t expected = expected_value(input_a(i), input_b(i));
        if (output[i] != expected || left[i] != input_a(i) || right[i] != input_b(i)) {
            fprintf(stderr, "%s failed at index %zu of %zu\n", variant->name, i, n);
            exit(EXIT_FAILURE);
        }
    }
    return (double)elapsed / (n * calls);
}

static int compare(const void *a, const void *b) {
    double x = *(const double *)a, y = *(const double *)b;
    return (x > y) - (x < y);
}

void measure(const struct variant *variants, size_t count) {
    double timings[count][trials];
    for (size_t i = 0; i < max_elements; ++i) {
        left[i] = input_a(i);
        right[i] = input_b(i);
    }

    puts("length,variant,calls_per_trial,trial_count,min_ns_per_element,"
         "median_ns_per_element,max_ns_per_element,million_elements_per_second");
    for (size_t k = 0; k < sizeof(lengths) / sizeof(*lengths); ++k) {
        const size_t n = lengths[k];
        const size_t calls = target_elements / n;
        for (size_t v = 0; v < count; ++v)
            sample(&variants[v], n, calls);
        for (size_t t = 0; t < trials; ++t) {
            for (size_t i = 0; i < count; ++i) {
                size_t v = (t + i) % count;
                timings[v][t] = sample(&variants[v], n, calls);
            }
        }
        for (size_t v = 0; v < count; ++v) {
            double *values = timings[v];
            qsort(values, trials, sizeof(double), compare);
            double median = (values[(trials - 1) / 2] + values[trials / 2]) / 2;
            printf("%zu,%s,%zu,%d,%.5f,%.5f,%.5f,%.2f\n", n, variants[v].name,
                   calls, trials, values[0], median, values[trials - 1], 1000 / median);
        }
    }
}
