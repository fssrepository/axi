#include "ledger.h"

Totals reference(const int32_t *values, size_t count, Totals state, update *apply) {
    for (size_t i = 0; i < count; ++i)
        state = apply(state, values[i]);
    return state;
}
