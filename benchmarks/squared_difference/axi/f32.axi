import metrics

map error_f32(observed:f32[n], expected:f32[n]) -> unique f32[n]
    error = metrics.squared_difference_f32(observed, expected)
