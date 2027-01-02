program offsets
import blocks

fn emit_offset(value: u64) -> u32 {
    var digits: [21]u8
    digits[20] = 10
    var i: u64 = 20
    while true {
        i--
        digits[i] = u8(value % 10) + 48
        value /= 10
        if value == 0 { break }
    }
    while i < len(digits) {
        sent := writeBytes(1, digits[i:])
        if sent <= 0 { return 0 }
        i += u64(sent)
    }
    return 1
}

fn main() -> i32 {
    var text: [4096]u8
    var offsets: [owned]u64
    var state: Cursor
    while true {
        got := readBytes(0, text)
        if got < 0 { return 2 }
        if got == 0 { break }
        // Drain invalid input so a later read failure still takes precedence.
        if state.count == 0xffffffffffffffff { continue }
        size := u64(got)
        if state.bytes > u64(0x7fffffffffffffff) - size { return 1 }
        if state.count == 0 { state.count = 1 }
        needed := state.count + size
        if needed > len(offsets) {
            next := len(offsets) * 2
            if next < needed { next = needed }
            if !grow(offsets, next) { return 1 }
        }
        state = scan_block(text[:size], offsets, state)
    }
    if state.count == 0xffffffffffffffff { return 1 }
    if state.count > 0 && offsets[state.count - 1] == state.bytes { state.count-- }
    for i := u64(0); i < state.count; i++ {
        if !emit_offset(offsets[i]) { return 3 }
    }
    return 0
}
