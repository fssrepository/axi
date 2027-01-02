module records

type Row struct {
    key: i32
    original: u32
    payload: u64
}

fn sorted_prefix(rows: []Row) -> u64 {
    if len(rows) == 0 { return 0 }
    var i: u64 = 1
    while i < len(rows) && rows[i - 1].key <= rows[i].key {
        i++
    }
    return i
}
