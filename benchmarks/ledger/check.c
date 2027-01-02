#define _POSIX_C_SOURCE 200809L
#include "c/ledger.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

enum { length = 1024, iterations = 64 };
static int32_t data[length];
static const Totals initial = {{UINT64_MAX - 5, 100}, 8};
static size_t calls;
static int wrong_order;

static Totals post(Totals t, int32_t amount) {
    if (amount < 0) t.amounts.debits += (uint64_t)-(int64_t)amount;
    else t.amounts.credits += (uint32_t)amount;
    ++t.entries;
    return t;
}

static Totals running(Totals t, int32_t amount) {
    if (calls >= length || data[calls] != amount) wrong_order = 1;
    ++calls;
    t.amounts.credits = t.amounts.credits * 31 + (uint32_t)amount;
    t.amounts.debits ^= t.amounts.credits;
    return t;
}

static int equal(Totals a, Totals b) {
    return a.amounts.credits == b.amounts.credits && a.amounts.debits == b.amounts.debits && a.entries == b.entries;
}

static void fill(uint32_t seed) {
    for (size_t i = 0; i < length; ++i) {
        seed = 1664525u * seed + 1013904223u;
        data[i] = (int32_t)seed;
    }
    data[0] = INT32_MIN;
    data[1] = INT32_MAX;
    data[2] = 0;
}

static int verify(scan *fn) {
    for (size_t n = 0; n <= length; ++n) {
        const int32_t *input = n ? data : NULL;
        Totals expected = reference(input,n,initial,post);
        if (!equal(expected,fn(input,n,initial,post))) return 0;
        calls = 0;
        wrong_order = 0;
        expected = reference(input,n,initial,running);
        calls = 0;
        if (!equal(expected,fn(input,n,initial,running)) || calls != n || wrong_order) return 0;
    }
    return 1;
}

static uint64_t now(void) {
    struct timespec t;
    assert(clock_gettime(CLOCK_MONOTONIC, &t) == 0);
    return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

static double sample(scan *fn) {
    Totals expected = reference(data,length,initial,post);
    uint64_t start = now();
    for (int i = 0; i < iterations; ++i)
        assert(equal(fn(data,length,initial,post),expected));
    return (now()-start)/(double)(length*iterations);
}

#ifdef SEARCH
#include "build/variants.h"
int main(void) {
    fill(17);
    for (size_t i=0; i<sizeof candidates / sizeof *candidates; ++i) {
        scan *fn=candidates[i].fn;
        if (!verify(fn)) continue;
        printf("%d", candidates[i].id);
        sample(fn);
        for (int t=0;t<10;++t) printf(" %.8f",sample(fn));
        puts("");
    }
}
#else
int main(int argc, char **argv) {
    fill(991);
    assert(verify(tally));
#ifdef REPLAY
    extern scan original;
    assert(verify(original));
    scan *variants[]={reference,original,tally};
    const char *names[]={"C","Direct","Selected"};
#else
    scan *variants[]={reference,tally};
    const char *names[]={"C","Direct"};
#endif
    puts("Ledger checked on 2050 cases per implementation");
    if (argc==1) return 0;
    assert(argc==2 && !strcmp(argv[1],"--bench"));
    const int count=sizeof variants/sizeof *variants;
    for (int t=0;t<=10;++t) {
        for (int i=0;i<count;++i) {
            int v=(i+t)%count;
            double timing=sample(variants[v]);
            if (t) printf("%s %.8f\n",names[v],timing);
        }
    }
}
#endif
