#include <immintrin.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

// Give the C compiler the same branch-free option as the Axi backend.
double masked(const float *samples, size_t count, float threshold) {
    double sum = 0.0;
    for (size_t i = 0; i < count; ++i) {
        float value = samples[i];
        uint32_t bits;
        memcpy(&bits, &value, sizeof bits);
        bits &= -(uint32_t)(value > threshold);
        memcpy(&value, &bits, sizeof value);
        sum += (double)value;
    }
    return sum;
}

// A bound of zero requests the scalar path. For valid inputs this returns
// the exclusive upper limit for an exactly representable packed sum.
static float upper_bound(size_t count, float threshold) {
    if (count < 4 || count >= (1u << 29)) return 0;
    unsigned bits;
    memcpy(&bits, &threshold, sizeof bits);
    unsigned e = bits >> 23;
    if (e == 0 || e >= 255) return 0;
    unsigned k = 63 - __builtin_clzl(count);
    if (e + 29 - k > 255) return 0;
    bits = (e + 29 - k) << 23;
    float bound;
    memcpy(&bound, &bits, sizeof bits);
    return bound;
}

double packed(const float *samples, size_t count, float threshold) {
    float limit = upper_bound(count, threshold);
    if (!limit) return masked(samples, count, threshold);
    __m128 maximum = _mm_setzero_ps(), floor = _mm_set1_ps(threshold);
    __m128d low = _mm_setzero_pd(), high = low;
    size_t i = 0;
    for (; i + 4 <= count; i += 4) {
        __m128 x = _mm_loadu_ps(samples + i);
        x = _mm_and_ps(x, _mm_cmpgt_ps(x, floor));
        maximum = _mm_max_ps(maximum, x);
        low = _mm_add_pd(low, _mm_cvtps_pd(x));
        high = _mm_add_pd(high, _mm_cvtps_pd(_mm_movehl_ps(x, x)));
    }
    if (_mm_movemask_ps(_mm_cmpge_ps(maximum, _mm_set1_ps(limit))))
        return masked(samples, count, threshold);
    low = _mm_add_pd(low, high);
    double sum = low[0] + low[1];
    for (; i < count; ++i)
        if (samples[i] > threshold) sum += samples[i];
    return sum;
}

#ifdef __AVX2__
double packed8(const float *samples, size_t count, float threshold) {
    float limit = upper_bound(count, threshold);
    if (!limit) return masked(samples, count, threshold);
    __m256 maximum = _mm256_setzero_ps(), floor = _mm256_set1_ps(threshold);
    __m256d low = _mm256_setzero_pd(), high = low;
    size_t i = 0;
    for (; i + 8 <= count; i += 8) {
        __m256 x = _mm256_loadu_ps(samples + i);
        x = _mm256_and_ps(x, _mm256_cmp_ps(x, floor, _CMP_GT_OQ));
        maximum = _mm256_castsi256_ps(_mm256_max_epu32(
            _mm256_castps_si256(maximum), _mm256_castps_si256(x)));
        low = _mm256_add_pd(low, _mm256_cvtps_pd(_mm256_castps256_ps128(x)));
        high = _mm256_add_pd(high, _mm256_cvtps_pd(_mm256_extractf128_ps(x, 1)));
    }
    if (_mm256_movemask_ps(_mm256_cmp_ps(maximum, _mm256_set1_ps(limit), _CMP_GE_OQ)))
        return masked(samples, count, threshold);
    low = _mm256_add_pd(low, high);
    double sum = low[0] + low[1] + low[2] + low[3];
    for (; i < count; ++i)
        if (samples[i] > threshold) sum += samples[i];
    return sum;
}

// Express at most sixteen terms per lane in units of the threshold's
// least significant bit. Check the exponent span before using the sum.
double fixed(const float *samples, size_t count, float threshold) {
    uint32_t e;
    memcpy(&e, &threshold, sizeof e);
    e >>= 23;
    if (!e || e > 250 || count >= (1u << 25) || count < 128)
        return masked(samples, count, threshold);
    __m256i top = _mm256_setzero_si256(), base = _mm256_set1_epi32(e);
    __m256i total = top;
    __m256 floor = _mm256_set1_ps(threshold);
    size_t i = 0;
    for (; i + 128 <= count; i += 128) {
        __m256i sub = _mm256_setzero_si256();
        for (size_t j = 0; j < 128; j += 8) {
            __m256 x = _mm256_loadu_ps(samples + i + j);
            __m256i bits = _mm256_castps_si256(_mm256_and_ps(x, _mm256_cmp_ps(x, floor, _CMP_GT_OQ)));
            top = _mm256_max_epu32(bits, top);
            __m256i shift = _mm256_sub_epi32(_mm256_srli_epi32(bits, 23), base);
            __m256i mant = _mm256_or_si256(_mm256_and_si256(bits, _mm256_set1_epi32(0x7fffff)),
                                         _mm256_set1_epi32(1 << 23));
            sub = _mm256_add_epi32(sub, _mm256_sllv_epi32(mant, shift));
        }
        __m256i high = _mm256_srli_epi64(sub, 32);
        __m256i low = _mm256_and_si256(sub, _mm256_set1_epi64x(0xffffffff));
        total = _mm256_add_epi64(total, _mm256_add_epi64(low, high));
    }
    __m256i limit = _mm256_set1_epi32(((e + 5) << 23) - 1);
    if (_mm256_movemask_epi8(_mm256_cmpgt_epi32(top, limit)))
        return masked(samples, count, threshold);
    uint64_t scale_bits = (uint64_t)(e + 873) << 52;
    double scale;
    memcpy(&scale, &scale_bits, sizeof scale);
    double sum = scale * (double)(total[0] + total[1] + total[2] + total[3]);
    for (; i < count; ++i)
        if (samples[i] > threshold) sum += samples[i];
    return sum;
}
#endif
