#include <stddef.h>

double reference(const float *samples, size_t count, float threshold) {
    double sum = 0.0;
    for (size_t i = 0; i < count; ++i) {
        if (samples[i] > threshold)
            sum += (double)samples[i];
    }
    return sum;
}
