#ifndef AXI_MAP_U32_CONTRACT_H
#define AXI_MAP_U32_CONTRACT_H

#include <stddef.h>
#include <stdint.h>

// Revision 1. Lengths and output capacity are counts of uint32_t elements.
// The caller supplies live, aligned buffers with truthful extents.
// Return zero on success or one on rejection, without partial writes.
typedef int map_function(const uint32_t *left, size_t left_count,
                         const uint32_t *right, size_t right_count,
                         uint32_t *output, size_t capacity);

#endif
