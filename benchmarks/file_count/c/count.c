#define _POSIX_C_SOURCE 200809L
#include "count.h"
#include <errno.h>
#include <emmintrin.h>
#include <fcntl.h>
#include <string.h>
#include <unistd.h>

static uint64_t count_packed(const uint8_t *block, size_t size, bool batch) {
    const __m128i lf = _mm_set1_epi8('\n');
    const __m128i zero = _mm_setzero_si128();
    __m128i sums = zero;
    size_t i = 0;
    for (; batch && i + 2048 <= size; i += 2048) {
        __m128i partial[4] = {zero, zero, zero, zero};
        for (size_t j = 0; j < 2048; j += 64) {
            for (size_t k = 0; k < 4; ++k) {
                __m128i bytes = _mm_loadu_si128((const __m128i *)(block + i + j + k * 16));
                partial[k] = _mm_sub_epi8(partial[k], _mm_cmpeq_epi8(bytes, lf));
            }
        }
        __m128i lanes = _mm_add_epi8(_mm_add_epi8(partial[0], partial[1]),
                                     _mm_add_epi8(partial[2], partial[3]));
        sums = _mm_add_epi64(sums, _mm_sad_epu8(lanes, zero));
    }
    for (; i + 64 <= size; i += 64) {
        __m128i lanes = zero;
        for (size_t j = 0; j < 64; j += 16) {
            __m128i bytes = _mm_loadu_si128((const __m128i *)(block + i + j));
            lanes = _mm_sub_epi8(lanes, _mm_cmpeq_epi8(bytes, lf));
        }
        sums = _mm_add_epi64(sums, _mm_sad_epu8(lanes, zero));
    }
    uint64_t count = (uint64_t)_mm_cvtsi128_si64(sums)
                   + (uint64_t)_mm_cvtsi128_si64(_mm_srli_si128(sums, 8));
    for (; i < size; ++i) count += block[i] == '\n';
    return count;
}

static inline int64_t count_path(const uint8_t *path, size_t length, int mode) {
    if (length > 4095) return -ENAMETOOLONG;
    char name[4096];
    if (length) memcpy(name, path, length);
    if (memchr(name, 0, length)) return -EINVAL;
    name[length] = 0;
    int fd = open(name, O_RDONLY | O_CLOEXEC);
    if (fd < 0) return -errno;
    uint64_t count = 0;
    uint8_t block[16384];
    int error = 0;
    for (;;) {
        ssize_t got = read(fd, block, sizeof block);
        if (got < 0 && errno == EINTR) continue;
        if (got < 0) {
            error = errno;
            break;
        }
        if (!got) break;
        if (mode) count += count_packed(block, (size_t)got, mode == 2);
        else for (ssize_t i = 0; i < got; ++i) count += block[i] == '\n';
        if (count > INT64_MAX) {
            error = EOVERFLOW;
            break;
        }
    }
    if (close(fd) && !error) error = errno;
    return error ? -(int64_t)error : (int64_t)count;
}

int64_t reference(const uint8_t *path, size_t length) {
    return count_path(path, length, 0);
}

int64_t packed(const uint8_t *path, size_t length) {
    return count_path(path, length, 1);
}

int64_t batched(const uint8_t *path, size_t length) {
    return count_path(path, length, 2);
}
