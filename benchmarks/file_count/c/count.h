#ifndef AXI_COUNT_H
#define AXI_COUNT_H
#include <stddef.h>
#include <stdint.h>

typedef int64_t scan(const uint8_t *, size_t);
extern scan count_file, reference, packed, batched;
#endif
