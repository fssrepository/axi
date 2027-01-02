#include <stdint.h>
#include <stdlib.h>
#include <string.h>

uint64_t reference(const unsigned char *text, size_t length, uint64_t *output, size_t slots) {
    if (length && memchr(text, 0, length)) return UINT64_MAX;
    uint64_t *starts = NULL;
    size_t count = 0, capacity = 0;
    for (size_t pos = 0; pos < length;) {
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
        const unsigned char *end = memchr(text + pos, '\n', length - pos);
        if (!end) break;
        pos = (size_t)(end - text) + 1;
    }
    if (count) memcpy(output, starts, count * sizeof *starts);
    free(starts);
    return count;
fail:
    free(starts);
    return UINT64_MAX;
}
