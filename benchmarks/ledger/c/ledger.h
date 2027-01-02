#ifndef AXI_LEDGER_H
#define AXI_LEDGER_H
#include <stddef.h>
#include <stdint.h>

typedef struct { uint64_t credits, debits; } Amounts;
typedef struct { Amounts amounts; uint64_t entries; } Totals;
static_assert(sizeof(Totals) == 24 && offsetof(Totals, entries) == 16);
typedef Totals update(Totals, int32_t);
typedef Totals scan(const int32_t *, size_t, Totals, update *);
extern scan reference, tally;
#endif
