module blocks

type Cursor struct { bytes: u64; count: u64 }

// Retain a possible start just after the last LF until EOF is known.
fn scan_block(text: []u8, offsets: [mut]u64, state: Cursor) -> Cursor {
    var pos: u64
    while pos < len(text) && text[pos] != 0 { pos++ }
    if pos != len(text) {
        state.count = 0xffffffffffffffff
        return state
    }
    pos = 0
    while pos < len(text) {
        while pos < len(text) && text[pos] != 10 { pos++ }
        if pos < len(text) { pos++ }
        if text[pos - 1] == 10 {
            offsets[state.count] = state.bytes + pos
            state.count++
        }
    }
    state.bytes += len(text)
    return state
}
