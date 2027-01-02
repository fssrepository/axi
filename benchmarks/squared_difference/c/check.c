#include <assert.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

extern int error_u32(const uint32_t *, size_t, const uint32_t *, size_t, uint32_t *, size_t);
extern int error_f32(const float *, size_t, const float *, size_t, float *, size_t);

static uint32_t squared_u32(uint32_t a, uint32_t b) {
    uint32_t delta = a - b;
    return (uint32_t)((uint64_t)delta * delta);
}

static float squared_f32(float a, float b) {
    float delta = a - b;
    return delta * delta;
}

int main(void) {
    enum { length = 257 };
    uint32_t a[length], b[length], out[length + 2];
    float x[length], y[length], result[length + 2];
    for (unsigned i = 0; i < length; ++i) {
        a[i] = UINT32_MAX - i * 0x11223345u;
        b[i] = i * 0xaaff11bbu;
        x[i] = (float)a[i] / 13.0f;
        y[i] = (float)b[i] / 7.0f;
    }
    a[1] = 0; b[1] = 1;
    x[0] = -0.0f; y[0] = 0.0f;
    x[1] = 1.0f; y[1] = 0x1.fffffep-1f;
    for (size_t n = 0; n <= length; ++n) {
        for (size_t i = 0; i < length + 2; ++i) {
            out[i] = 99;
            result[i] = -1.0f;
        }
        assert(error_u32(a, n, b, n + 1, out + 1, n) == 1);
        assert(error_f32(x, n, y, n + 1, result + 1, n) == 1);
        assert(out[1] == 99 && result[1] == -1.0f);
        assert(error_u32(a, n, b, n, out + 1, n) == 0);
        assert(error_f32(x, n, y, n, result + 1, n) == 0);
        assert(out[0] == 99 && out[n+1] == 99);
        assert(result[0] == -1.0f && result[n+1] == -1.0f);
        for (size_t i = 0; i < n; ++i) {
            float expected = squared_f32(x[i], y[i]);
            assert(out[i+1] == squared_u32(a[i], b[i]));
            assert(memcmp(&expected, &result[i+1], sizeof expected) == 0);
        }
    }
}
