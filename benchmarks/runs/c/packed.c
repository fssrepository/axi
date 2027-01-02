#include <immintrin.h>
#include <stddef.h>
#include <stdint.h>

// Same signed SIMD comparison and first-on-tie policy as the packed
// Axi alternative. The scalar C implementation remains the oracle.
static inline __attribute__((always_inline)) uint32_t scan_blocks(
        const int32_t *values, size_t n, int32_t threshold,
        uint64_t *result, size_t capacity, size_t width, int wide, size_t cutoff) {
    if (capacity < 2) return 0;
    const __m128i limit = _mm_set1_epi32(threshold);
    size_t i = 0, current = 0, best = 0, start = 0;
    for (; n - i >= width; i += width) {
        uint64_t fail = 0;
#ifdef __AVX2__
        if (wide) {
            const __m256i threshold8 = _mm256_set1_epi32(threshold);
            const __m256i order = _mm256_setr_epi32(0,4,1,5,2,6,3,7);
            for (size_t base=0; base<64; base+=32) {
                __m256i cmp[4];
                for (size_t j=0; j<4; ++j) {
                    __m256i v = _mm256_loadu_si256((const __m256i *)(values+i+base+8*j));
                    cmp[j] = _mm256_cmpgt_epi32(threshold8,v);
                }
                __m256i lo = _mm256_packs_epi32(cmp[0],cmp[1]);
                __m256i hi = _mm256_packs_epi32(cmp[2],cmp[3]);
                __m256i bytes = _mm256_permutevar8x32_epi32(_mm256_packs_epi16(lo,hi),order);
                fail |= (uint64_t)(uint32_t)_mm256_movemask_epi8(bytes) << base;
            }
        } else
#else
        (void)wide;
#endif
        for (size_t base=0; base<width; base+=16) {
            __m128i cmp[4];
            for (size_t j = 0; j < 4; ++j) {
                __m128i v = _mm_loadu_si128((const __m128i *)(values + i + base + 4*j));
                cmp[j] = _mm_cmpgt_epi32(limit,v);
            }
            __m128i lo = _mm_packs_epi32(cmp[0],cmp[1]);
            __m128i hi = _mm_packs_epi32(cmp[2],cmp[3]);
            fail |= (uint64_t)_mm_movemask_epi8(_mm_packs_epi16(lo,hi)) << base;
        }
        size_t length = current + (fail ? (size_t)__builtin_ctzll(fail) : width);
        if (length > best) {
            start = i - current;
            best = length;
        }
        if (!fail) {
            current = length;
            continue;
        }
        current = (size_t)__builtin_clzll(fail) - (64 - width);
        uint64_t mask = fail ^ (width == 64 ? UINT64_MAX : 65535u);
        if (best >= width - 1 || !mask) continue;
        uint64_t last;
        length = 0;
        if (cutoff == 32 || cutoff == 3) {
            size_t k = 1;
            if (cutoff == 3) {
                uint64_t pairs = mask & (mask >> 1);
                if (pairs & (pairs >> 1)) {
                    mask = pairs;
                    k = 2;
                } else if (best >= 2) continue;
            }
            for (; k<32; k*=2) {
                uint64_t twice = mask & (mask >> k);
                if (!twice) break;
                mask = twice;
            }
            if (k==32) {
                size_t first = (size_t)__builtin_ctzll(mask);
                size_t final = 63u - (size_t)__builtin_clzll(mask);
                length = 32 + final - first;
                if (length>best) {
                    start = i+first;
                    best = length;
                }
                continue;
            }
            if (best>=2*k-1) continue;
            length = k-1;
        } else if (cutoff == 0) {
            uint64_t eight = mask & (mask >> 1);
            eight &= eight >> 2;
            eight &= eight >> 4;
            if (eight) {
                mask = eight;
                length = 7;
                while ((eight &= eight >> 8) != 0) {
                    mask = eight;
                    length += 8;
                }
            } else if (best >= 7) continue;
        } else if (width == 64 && best >= cutoff) {
            mask &= mask >> 1;
            mask &= mask >> 2;
            mask &= mask >> (cutoff - 3);
            if (!mask) continue;
            length = cutoff;
        }
        do {
            last = mask;
            ++length;
            mask &= mask >> 1;
        } while (mask);
        if (length > best) {
            start = i + (size_t)__builtin_ctzll(last);
            best = length;
        }
    }
    for (; i < n; ++i) {
        current = values[i] >= threshold ? current + 1 : 0;
        if (current > best) {
            start = i + 1 - current;
            best = current;
        }
    }
    result[0] = start;
    result[1] = best;
    return 1;
}

uint32_t packed(const int32_t *values, size_t n, int32_t threshold,
                uint64_t *result, size_t capacity) {
    return scan_blocks(values, n, threshold, result, capacity, 16, 0, 7);
}

uint32_t batched(const int32_t *values, size_t n, int32_t threshold,
                uint64_t *result, size_t capacity) {
    return scan_blocks(values, n, threshold, result, capacity, 64, 0, 7);
}

#ifdef __AVX2__
uint32_t avx2(const int32_t *values, size_t n, int32_t threshold,
              uint64_t *result, size_t capacity) {
    return scan_blocks(values, n, threshold, result, capacity, 64, 1, 7);
}
#endif

uint32_t staged(const int32_t *values, size_t n, int32_t threshold,
                uint64_t *result, size_t capacity) {
#ifdef __AVX2__
    return scan_blocks(values, n, threshold, result, capacity, 64, 1, 6);
#else
    return scan_blocks(values, n, threshold, result, capacity, 64, 0, 6);
#endif
}

uint32_t stride(const int32_t *values, size_t n, int32_t threshold,
                uint64_t *result, size_t capacity) {
#ifdef __AVX2__
    return scan_blocks(values, n, threshold, result, capacity, 64, 1, 0);
#else
    return scan_blocks(values, n, threshold, result, capacity, 64, 0, 0);
#endif
}

uint32_t doubling(const int32_t *values, size_t n, int32_t threshold,
                  uint64_t *result, size_t capacity) {
#ifdef __AVX2__
    return scan_blocks(values, n, threshold, result, capacity, 64, 1, 32);
#else
    return scan_blocks(values, n, threshold, result, capacity, 64, 0, 32);
#endif
}

#ifdef __AVX2__
uint32_t triple(const int32_t *values, size_t n, int32_t threshold,
                uint64_t *result, size_t capacity) {
    return scan_blocks(values, n, threshold, result, capacity, 64, 1, 3);
}
#endif
