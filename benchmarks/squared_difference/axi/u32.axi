import metrics

map error_u32(observed:u32[n], expected:u32[n]) -> unique u32[n]
    error = metrics.squared_difference_u32(observed, expected)
