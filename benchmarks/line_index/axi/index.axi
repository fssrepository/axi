module index

// Index LF-separated text. A failure leaves every output slot unchanged.
fn line_index(text: []u8, output: [mut]u64) -> u64 {
    var pos: u64 = 0
    while pos < len(text) && text[pos] != 0 { pos++ }
    if pos != len(text) { return 0xffffffffffffffff }

    var starts: [owned]u64
    var count: u64 = 0
    pos = 0
    while pos < len(text) {
        if count == len(output) { return 0xffffffffffffffff }
        if count == len(starts) {
            var next: u64 = 8
            if count > 0 { next = count * 2 }
            if !grow(starts, next) { return 0xffffffffffffffff }
        }
        starts[count] = pos
        count++
        while pos < len(text) && text[pos] != 10 { pos++ }
        if pos < len(text) { pos++ }
    }
    for i := u64(0); i < count; i++ {
        output[i] = starts[i]
    }
    return count
}
