program frequencies

type Histogram struct {
    bins: [256]u64
}

fn histogram(data: []u8) -> Histogram {
    var counts: Histogram
    for i := u64(0); i < len(data); i++ {
        counts.bins[data[i]]++
    }
    return counts
}
