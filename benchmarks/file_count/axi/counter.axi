module counter

fn newlines(data: []u8) -> u64 {
    var count: u64
    var i: u64
    while i < len(data) {
        if data[i] == 10 { count++ }
        i++
    }
    return count
}

// A negative result preserves the first Linux error.
fn count_file(path: []u8) -> i64 {
    var input: File
    status := openRead(input, path)
    if status < 0 { return i64(status) }
    var block: [16384]u8
    var total: u64
    while true {
        got := readBytes(input, block)
        if got == -4 { continue }
        if got < 0 { return got }
        if got == 0 { break }
        total += newlines(block[:u64(got)])
        if total > 0x7fffffffffffffff { return -75 }
    }
    status = closeFile(input)
    if status < 0 { return i64(status) }
    return i64(total)
}
