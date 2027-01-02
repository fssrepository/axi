#include <stddef.h>
#include <stdint.h>

typedef struct {
    int32_t key;
    uint32_t original;
    uint64_t payload;
} Row;

_Static_assert(sizeof(Row) == 16 && _Alignof(Row) == 8 &&
               offsetof(Row, original) == 4 && offsetof(Row, payload) == 8, "Row layout");

typedef void scan(Row *, size_t);
extern scan reference, counting, windowed, paired;
