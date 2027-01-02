#ifndef AXI_HISTOGRAM_H
#define AXI_HISTOGRAM_H
#include <stddef.h>
#include <stdint.h>

typedef struct { uint64_t bins[256]; } Histogram;
static_assert(sizeof(Histogram) == 2048);
typedef Histogram scan(const uint8_t *, size_t);
extern scan histogram, reference, unrolled, paired, split;
#endif
