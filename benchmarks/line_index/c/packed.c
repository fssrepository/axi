#include <immintrin.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

// The same 64-byte comparison as the packed Axi path. Retain the mask
// across growth, so an allocation need not restart a scan.
enum { WIDTH = 64 };
#ifdef __AVX2__
static uint64_t separators(const unsigned char *p) {
    __m256i lf = _mm256_set1_epi8('\n');
    __m256i lo = _mm256_loadu_si256((const __m256i *)p);
    __m256i hi = _mm256_loadu_si256((const __m256i *)(p+32));
    return (uint32_t)_mm256_movemask_epi8(_mm256_cmpeq_epi8(lo,lf))
         | (uint64_t)(uint32_t)_mm256_movemask_epi8(_mm256_cmpeq_epi8(hi,lf)) << 32;
}
#else
static uint64_t separators(const unsigned char *p) {
    __m128i lf = _mm_set1_epi8('\n');
    uint64_t mask = 0;
    for (int i = 0; i < WIDTH; i += 16) {
        __m128i v = _mm_loadu_si128((const __m128i *)(p+i));
        mask |= (uint64_t)_mm_movemask_epi8(_mm_cmpeq_epi8(v,lf)) << i;
    }
    return mask;
}
#endif

uint64_t packed(const unsigned char *text, size_t length, uint64_t *output, size_t slots) {
    if (length && memchr(text, 0, length)) return UINT64_MAX;
    uint64_t *starts = NULL;
    size_t count = 0, capacity = 0, pos = 0, cursor = 0;
    uint64_t mask = 0;
    while (pos < length) {
        if (count == slots) goto fail;
        if (count == capacity) {
            size_t next = count ? 2 * count : 8;
            if (next > PTRDIFF_MAX / sizeof *starts) goto fail;
            uint64_t *larger = realloc(starts, next * sizeof *starts);
            if (!larger) goto fail;
            starts = larger;
            capacity = next;
        }
        starts[count++] = pos;
        while (!mask && length - cursor >= WIDTH) {
            mask = separators(text + cursor);
            cursor += WIDTH;
        }
        if (mask) {
            pos = cursor - WIDTH + __builtin_ctzll(mask) + 1;
            mask &= mask - 1;
        } else {
            const unsigned char *end = memchr(text + cursor, '\n', length - cursor);
            if (!end) break;
            cursor = pos = (size_t)(end - text) + 1;
        }
    }
    if (count) memcpy(output, starts, count * sizeof *starts);
    free(starts);
    return count;
fail:
    free(starts);
    return UINT64_MAX;
}
