#include <stdint.h>
#include <stdlib.h>
#include <unistd.h>

typedef struct { uint64_t bytes, count; } Cursor;

static Cursor scan_block(const unsigned char *text, size_t n, uint64_t *offsets, Cursor state) {
    for (size_t i = 0; i < n; ++i) {
        if (!text[i]) {
            state.count = UINT64_MAX;
            return state;
        }
        if (text[i] == '\n') offsets[state.count++] = state.bytes + i + 1;
    }
    state.bytes += n;
    return state;
}

static int emit_offset(uint64_t value) {
    unsigned char digits[21];
    digits[20] = '\n';
    size_t i = 20;
    do {
        digits[--i] = '0' + value % 10;
        value /= 10;
    } while (value);
    while (i < sizeof digits) {
        ssize_t n = write(1, digits+i, sizeof digits-i);
        if (n <= 0) return 0;
        i += (size_t)n;
    }
    return 1;
}

int main(void) {
    unsigned char text[4096];
    Cursor state = {0};
    uint64_t *offsets = NULL;
    size_t capacity = 0;
    int status = 1;
    for (;;) {
        ssize_t got = read(0, text, sizeof text);
        if (got < 0) { status = 2; goto done; }
        if (!got) break;
        if (state.count == UINT64_MAX) continue;
        size_t n = (size_t)got;
        if (state.bytes > PTRDIFF_MAX - n) goto done;
        size_t needed = (state.count ? state.count : 1) + n;
        if (capacity < needed) {
            capacity *= 2;
            if (capacity < needed) capacity = needed;
            if (capacity > PTRDIFF_MAX / sizeof *offsets) goto done;
            uint64_t *larger = realloc(offsets, capacity * sizeof *offsets);
            if (!larger) goto done;
            offsets = larger;
        }
        if (!state.count) offsets[state.count++] = 0;
        state = scan_block(text, n, offsets, state);
    }
    if (state.count == UINT64_MAX) goto done;
    if (state.count && offsets[state.count-1] == state.bytes) --state.count;
    for (size_t i = 0; i < state.count; ++i) {
        if (!emit_offset(offsets[i])) { status = 3; goto done; }
    }
    status = 0;
done:
    free(offsets);
    return status;
}
