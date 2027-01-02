program ledger

type Amounts struct {
    credits: u64
    debits: u64
}

type Totals struct {
    amounts: Amounts
    entries: u64
}

fn tally(values: []i32, state: Totals, update: fn(Totals, i32) -> Totals) -> Totals {
    for i := u64(0); i < len(values); i++ {
        state = update(state, values[i])
    }
    return state
}
