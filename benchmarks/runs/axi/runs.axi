program runs
import predicates

type Run struct {
    start: u64
    count: u64
}

fn longest(values: []i32, threshold: i32, result: [mut]u64) -> u32 {
    if len(result) < 2 {
        return 0
    }
    var best: Run
    var current: u64 = 0
    var i: u64 = 0
    while i < len(values) {
        if qualifies(values[i], threshold) {
            current++
            if current > best.count {
                best.count = current
                best.start = i + 1 - current
            }
        } else {
            current = 0
        }
        i++
    }
    result[0] = best.start
    result[1] = best.count
    return 1
}
