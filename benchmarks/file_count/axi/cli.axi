program filecount
import counter

// Read a raw path through EOF so spaces and newlines are valid filename bytes.
fn main() -> i32 {
    var path: [4096]u8
    var size: u64
    while size < len(path) {
        n := readBytes(0, path[size:])
        if n < 0 { return 1 }
        if n == 0 { break }
        size += u64(n)
    }
    result := count_file(path[:size])
    if result < 0 { return i32(-result) }
    var digits: [21]u8
    digits[20] = 10
    var pos: u64 = 20
    while true {
        pos--
        digits[pos] = u8(result % 10) + 48
        result /= 10
        if result == 0 { break }
    }
    while pos < len(digits) {
        sent := writeBytes(1, digits[pos:])
        if sent <= 0 { return 1 }
        pos += u64(sent)
    }
    return 0
}
