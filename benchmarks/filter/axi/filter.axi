program filter

fn above(samples: []f32, threshold: f32) -> f64 {
    var sum: f64 = 0.0
    var i: u64 = 0
    while i < len(samples) {
        if samples[i] > threshold {
            sum += f64(samples[i])
        }
        i++
    }
    return sum
}
