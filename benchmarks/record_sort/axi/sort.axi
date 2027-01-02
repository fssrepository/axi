program sorting
import records

fn stable_sort(rows: [mut]Row) {
    if len(rows) < 2 { return }
    var i: u64 = sorted_prefix(rows)
    var item: Row
    while i < len(rows) {
        var j: u64 = i
        item = rows[j]
        while j > 0 && rows[j - 1].key > item.key {
            rows[j] = rows[j - 1]
            j--
        }
        rows[j] = item
        i++
    }
}
