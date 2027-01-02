#define _POSIX_C_SOURCE 200809L
#include <assert.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

typedef uint32_t scan(const int32_t *, size_t, int32_t, uint64_t *, size_t);
extern scan longest, reference, packed, batched, staged, stride, doubling;

#ifdef __AVX2__
extern scan avx2, triple;
#define SIMD_SCAN avx2,triple,
#define SIMD_NAME "AVX2C","TripleC",
#else
#define SIMD_SCAN
#define SIMD_NAME
#endif

#ifdef SEARCH
#include "build/variants.h"
#endif

static unsigned checked;

static int compare(scan *fn, const int32_t *input, size_t n, int32_t threshold, size_t capacity) {
    ++checked;
    uint64_t a[3] = {93, 94, 95}, b[3] = {93, 94, 95};
    return reference(input,n,threshold,a,capacity) == fn(input,n,threshold,b,capacity) &&
           memcmp(a,b,sizeof(a)) == 0;
}

static uint64_t now(void) {
    struct timespec ts;
    assert(clock_gettime(CLOCK_MONOTONIC, &ts) == 0);
    return (uint64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}

static int verify(scan *fn, int32_t *input) {
    checked = 0;
    for (unsigned mask=0; mask<4096; ++mask) {
        for (unsigned i=0; i<12; ++i)
            input[i] = mask & (1u<<i) ? INT32_MAX : INT32_MIN;
        if (!compare(fn,input,12,0,2)) return 0;
    }
    // Put every 16-bit pattern on its own and across a 64-lane seam.
    // Qualifying neighbors on both sides force joins to honor the carry.
    for (int i=0; i<128; ++i)
        input[i] = i>=48 && i<80 ? 1 : -1;
    for (unsigned mask=0; mask<65536; ++mask) {
        for (unsigned i=0; i<16; ++i)
            input[56+i] = mask & (1u<<i) ? 0 : -1;
        if (!compare(fn,input+56,16,0,2)) return 0;
        if (!compare(fn,input,128,0,3)) return 0;
    }
    // Two equal runs at every alignment and length. Keep the first.
    for (unsigned start=0; start<64; ++start) {
        for (unsigned length=1; length<=64; ++length) {
            for (unsigned i=0; i<256; ++i) {
                unsigned pos = i % 128;
                input[i] = pos>=start && pos<start+length ? INT32_MAX : INT32_MIN;
            }
            if (!compare(fn,input,256,INT32_MAX,2)) return 0;
        }
    }
    for (int i=0; i<1024; ++i)
        input[i] = ((i*991 + i*i*173) % 1009) - 504;
    for (int n=0; n<=1024; ++n) {
        if (!compare(fn,input,n,0,2)) return 0;
        if (!compare(fn,input,n,input[0],3)) return 0;
        if (!compare(fn,input,n,INT32_MIN,1)) return 0;
        if (!compare(fn,input,n,INT32_MAX,2)) return 0;
    }
#ifdef SEARCH
    if (checked != AXI_EXPECTED_CHECKS) {
        fprintf(stderr, "Expected %llu checks, ran %u\n", AXI_EXPECTED_CHECKS, checked);
        return 0;
    }
#endif
    return 1;
}

enum { balanced, sparse, dense, clustered, distributions };
typedef struct {
    int32_t data[1024], threshold;
    uint64_t expected[2];
} Sample;

static void fill(Sample *sample, uint32_t *state, int kind) {
    static const int32_t limits[] = {0, 26214, -26214, 123};
    sample->threshold = limits[kind];
    for (size_t i=0; i<1024; ++i) {
        *state = 1664525u * *state + 1013904223u;
        int32_t value = (int32_t)(*state >> 16) - 32768;
        // Hold each value for a random number of positions, averaging 32.
        if (kind==clustered && i && (*state >> 27)) value=sample->data[i-1];
        sample->data[i]=value;
    }
    reference(sample->data,1024,sample->threshold,sample->expected,2);
}

// Each timed call has its own output. Check all of them after the timer.
static double measure(scan *fn, const Sample *samples, size_t count, size_t calls) {
    uint64_t outputs[1024][2];
    assert(calls<=1024 && count && !(count & (count-1)));
    uint64_t start=now();
    for (size_t i=0;i<calls;++i) {
        const Sample *s=&samples[i&(count-1)];
        assert(fn(s->data,1024,s->threshold,outputs[i],2));
    }
    uint64_t ns=now()-start;
    for (size_t i=0;i<calls;++i)
        assert(!memcmp(samples[i&(count-1)].expected,outputs[i],sizeof(outputs[i])));
    return ns/(1024.0*calls);
}

#ifdef SEARCH
int main(void) {
    int32_t input[1024];
    scan *controls[] = {reference,packed,batched,staged,stride,doubling,SIMD_SCAN};
    enum { count = sizeof(candidates)/sizeof(*candidates), batches = 10,
           total = count + sizeof(controls)/sizeof(*controls), kinds = distributions+1 };
    static double samples[total][kinds][batches];
    static int accepted[total];
    for (size_t i=0; i<total; ++i) {
        scan *fn=i<count ? candidates[i].fn : controls[i-count];
        accepted[i] = verify(fn,input);
        if (!accepted[i]) {
            if (i>=count) return 1;
            fprintf(stderr, "rejected core-%d\n", candidates[i].id);
        }
    }

    // Every round includes the same C controls. Rotate the order on fresh
    // arrays, independently of the reserved replay corpus.
    Sample training[32];
    uint32_t seed=17;
    for (int t=0;t<=batches;++t) {
        for (int kind=0;kind<kinds;++kind) {
            for (int j=0;j<32;++j)
                fill(&training[j],&seed,kind==distributions ? j%distributions : kind);
            for (size_t j=0;j<total;++j) {
                size_t i=(t+kind+j)%total;
                if (!accepted[i]) continue;
                scan *fn=i<count ? candidates[i].fn : controls[i-count];
                double timing=measure(fn,training,32,1024);
                if (t) samples[i][kind][t-1]=timing;
            }
        }
    }
    for (size_t i=0;i<total;++i) {
        if (!accepted[i]) continue;
        // Negative IDs identify controls. They cannot become candidates.
        printf("%d", i<count ? candidates[i].id : -(int)(i-count+1));
        for (int k=0;k<kinds;++k)
            for (int t=0;t<batches;++t) printf(" %.8f",samples[i][k][t]);
        puts("");
    }
}
#else
int main(int argc, char **argv) {
    int32_t input[1024];
    assert(verify(longest,input));
    assert(verify(packed,input));
    assert(verify(batched,input));
    assert(verify(staged,input));
    assert(verify(stride,input));
    assert(verify(doubling,input));
#ifdef __AVX2__
    assert(verify(avx2,input));
    assert(verify(triple,input));
#endif
    printf("Axi and C matched on %u cases per implementation\n",checked);
    if (argc==1) return 0;
    assert(argc==2 && (!strcmp(argv[1],"--bench") || !strcmp(argv[1],"--profiles")));
#ifdef REPLAY
    extern scan original;
    assert(verify(original,input));
    scan *variants[] = {reference,packed,batched,staged,stride,doubling,SIMD_SCAN longest,original};
    const char *names[] = {"C","PackedC","BatchedC","StagedC","StrideC","DoublingC",SIMD_NAME "Axi","Direct"};
#else
    scan *variants[] = {reference,packed,batched,staged,stride,doubling,SIMD_SCAN longest};
    const char *names[] = {"C","PackedC","BatchedC","StagedC","StrideC","DoublingC",SIMD_NAME "Direct"};
#endif
    const int count = sizeof(variants)/sizeof(*variants);
    const int profiles = !strcmp(argv[1],"--profiles");
    const char *labels[] = {"balanced","sparse","dense","clustered","mixed"};
    Sample samples[32];
    uint32_t state=991;
    fill(samples,&state,balanced);
    for (int kind=0;kind<=(profiles ? distributions : 0);kind++) {
        if (profiles) {
            printf("profile %s\n",labels[kind]);
            state=20270102u;
        }
        for (int t=0;t<=10;t++) {
            if (profiles) {
                for (int i=0;i<32;++i)
                    fill(&samples[i],&state,kind==distributions ? i%distributions : kind);
            }
            for (int j=0;j<count;j++) {
                int v = (t+j)%count;
                double timing=measure(variants[v],samples,profiles ? 32 : 1,1024);
                if (t) printf("%s %.8f\n",names[v],timing);
            }
        }
    }
}
#endif
