program queue

type Ticket struct {
    priority: i32
    sequence: u32
    customer: u64
}

// Unlike the donor's sorted-prefix scan, start with the first ticket.
fn dispatch(queue: [mut]Ticket) {
    var next: u64 = 1
    var pending: Ticket
    while next < len(queue) {
        var slot: u64 = next
        pending = queue[slot]
        while slot > 0 && queue[slot - 1].priority > pending.priority {
            queue[slot] = queue[slot - 1]
            slot--
        }
        queue[slot] = pending
        next++
    }
}
