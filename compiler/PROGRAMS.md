# Axi program units

An Axi program can carry state across iterations. The [longest run](../benchmarks/runs/README.md) is a complete example with a C caller. An Axi map remains the specialized form for independent array elements.

```text
program counts

fn positive(values: []i32) -> u64 {
    var count: u64 = 0
    var i: u64 = 0
    while i < len(values) {
        if values[i] > 0 {
            count++
        }
        i++
    }
    return count
}
```

## Language rules in this prototype

- Start the entry with `program name`. Each `import name` before the declarations includes one regular sibling file `name.axi` starting with `module name`. List every part in the entry. Program declarations share a namespace. A name collision is an error. This differs from qualified exports in map libraries.
- Functions can call later functions and recurse. Omit the result type for a procedure. A value-returning function needs an explicit return on all paths. The current checker conservatively assumes a loop can finish.
- Integers are `i8`, `i16`, `i32`, `i64`, `u8`, `u16`, `u32` and `u64`. Declare locals with `var i: u64 = 0` or infer from a value with `i := u64(0)`. Uninitialized declarations start at zero. Names have block scope and cannot shadow other live bindings.
- Arrays use `var slots: [8]u32`. Local records use `type Pair struct { left: i32; right: i32 }` and `var pair: Pair`. Access fields with a dot. Fields can hold fixed-width integers, floating-point values, another named record or a fixed array of these types. Forward references are allowed. The compiler rejects direct and indirect cycles by value. Arrays and slices can also hold records. For example, `var a: [4]Pair` starts zeroed. Use `a[i].left` for one field and `pair = a[i]` to copy a whole record of the same named type. A read-only slice forbids both field stores and whole-record stores.
- Embed an array with `type Row struct { bins: [256]u64 }`. The elements belong to the record and copying the record copies them. Use `row.bins[i]`, `len(row.bins)`, or pass `row.bins` or `row.bins[start:end]` to a slice parameter. A view and its enclosing record array share one borrow root. The compiler conservatively rejects two views from that root when either is mutable. A returned temporary allows only reads. Whole-array assignment, slice fields and owned fields remain unsupported.
- On Linux x86-64 fields appear in declaration order. Scalars align to their width in bytes. A nested record aligns to its own alignment and occupies its full padded size. The record alignment is the largest field alignment. Round the total size up to that alignment for array indexing. AIM reports record size and alignment, field offsets, and element counts for array fields. Each array uses its element alignment and padded stride. The [stable sorter](../benchmarks/record_sort/README.md) shares this layout with C and passes a record slice to another module.
- A slice parameter `[]i32` grants read access. Write access requires `[mut]i32`. Local arrays can supply either. Passing a read-only view to a mutable parameter is an error. A call cannot pass the same variable twice if either parameter is mutable. Separate foreign arguments still rely on the caller's alias guarantees.
- `len` yields `u64`. Constant indices outside a local array fail checking. Dynamic accesses require an index check or an established bound. A `u8` index always fits an array of at least 256 elements. A `u16` index needs 65,536 elements for the same guarantee. The compiler checks the initial index of a recognized backwards record shift and guards each decrement against zero. Out-of-bounds indices trap. Earlier stores remain visible. Explicitly check capacities before writing when a function promises atomic rejection.
- Use `f32` and `f64` for binary32 and binary64. Floating literals default to `f64` without an expected type. Use explicit conversions such as `f64(samples[i])`. The compiler supports separate addition, subtraction, multiplication and division, plus comparisons. With a NaN operand only `!=` returns true. The caller supplies round-to-nearest, ties-to-even, gradual underflow and masked exceptions. Status flags are outside the contract.
- Conversion to an integer truncates toward zero and traps on NaN, infinity or an unrepresentable result. Check source semantics when porting. For example, [Rust casts](https://doc.rust-lang.org/reference/expressions/operator-expr.html#numeric-cast) saturate out-of-range values and map NaN to zero. A port relying on this needs explicit handling. [Go conversions](https://go.dev/ref/spec#Conversions_between_numeric_types) also illustrate how an explicit precision change can affect rounding.
- Integer arithmetic includes `+`, `-`, `*`, `/`, `%`, bit operations `& | ^ << >>` and unary complement `^x`. Addition, subtraction and multiplication wrap to the result width. Right shift sign-extends signed operands. Out-of-range shifts trap. Division truncates toward zero. Division by zero and signed 64-bit minimum divided by −1 trap on x86-64. Smaller signed quotients narrow to their declared width.
- Binary operands have the same type. Integer literals take the expected type or default to `i64`. Put a typed operand first or convert explicitly. For example, `u32(x)` narrows a value. Out-of-range literal initializers fail checking. Comparisons and logical operators produce `u32` zero or one. Conditions accept nonzero integers. `&&` and `||` short-circuit.
- Use `if`, `else`, `while`, `for`, `break`, `continue` and `return`. Simple assignments, compound assignments, increment and decrement are statements. The frontend reuses Go's expression parser, precedence and automatic semicolon insertion. Use parentheses for mixed shift, bit and arithmetic expressions when porting C. Axi type checking and native code generation run in the compiler.

## Records by value

A function can take a record by value and return a record of the same or another declared type. The caller retains its original value. A field assignment affects the callee's copy. Type names must agree even when the fields have identical layouts.

```text
type Cursor struct { bytes: u64; count: u64 }

fn advance(state: Cursor, size: u64) -> Cursor {
    state.bytes += size
    return state
}

fn example() -> u64 {
    var start: Cursor
    next := advance(start, 4096)
    return advance(next, 3).bytes
}
```

Typed initializers can copy a local, indexed element or call result. A direct call result also supports type inference with `:=`. Nested calls and returned fields are evaluated once. A returned temporary is read-only. The [block scanner](../benchmarks/line_index/axi/blocks.axi) carries both the absolute position and the number of line starts across reads. The proof query lists copied parameters and the record result.

On Linux x86-64 a record of up to 16 bytes uses one or two register slots. Each eight-byte part uses a floating-point register when all its fields are floating point. A part containing an integer uses an integer register. For nested fields the compiler uses the byte offset in the outer record. The [C23 tests](program/record_value_test.go) cover an inner pair of floats split across two register classes and a padded 32-byte array element. A partial final part reads only bytes inside the record. When the register banks lack room for the entire argument, the caller copies it to the stack and keeps the remaining registers available for later arguments. Larger records always travel on the stack. For a result larger than 16 bytes the caller supplies the destination in RDI and the callee returns that address in RAX. See the [record](program/record_value_test.go) and [stack argument](program/stack_test.go) tests against C23.

## Typed callbacks

The [ledger](../benchmarks/ledger/README.md) accepts an update function. Each call consumes a 24-byte record and returns the state for the next entry.

```axi
fn tally(values: []i32, state: Totals, update: fn(Totals, i32) -> Totals) -> Totals {
    for i := u64(0); i < len(values); i++ {
        state = update(state, values[i])
    }
    return state
}
```

Pass a named function or forward a callback parameter. The checker matches parameter types, slice permissions and the result, including nested callback signatures. A callback cannot capture local variables, be stored in a record or be constructed from an integer. Calling a null callback traps. A foreign caller must supply a live function with the declared signature and respect storage and aliasing rules.

AIM reports indirect calls and named function references separately. The proof report lists callback parameters and assumptions. It leaves the behavior of foreign code to the caller. The [callback tests](program/callback_test.go) exercise both C callers and standalone Axi.

## Owned buffers and borrowed ranges

```text
fn first(data: []u8) -> u8 {
    if len(data) == 0 { return 0 }
    return data[0]
}

fn example() -> u8 {
    var bytes: [owned]u8
    if !grow(bytes, 64) { return 0 }
    bytes[12] = 42
    return first(bytes[12:13])
}
```

A local `[owned]T` starts empty and has one owner. It can contain numeric values or records. Use `grow(buffer, minimum)` directly as the condition of an `if` or loop, optionally preceded by `!`. Test the result before using the enlarged range. Passing an existing length or a smaller value succeeds without shrinking. A larger request allocates that many elements, preserves the old prefix and zeroes the added bytes. Byte sizes exceeding the signed address range and failed allocations leave the old buffer intact. Callers must also check arithmetic used to compute the requested count.

The owner cannot be copied, returned or resized through a borrowed view. Calls accept `data[start:end]`, `data[:end]`, `data[start:]` or `data[:]`. Bounds are unsigned 64-bit element indices. Both endpoints are evaluated once, left to right. Invalid ranges trap before the call. Two slices of the same variable still conflict if either is mutable, even if they look disjoint. An owner is released on ordinary block exit, return, break or continue when that edge leaves its scope. A trap terminates execution without stack unwinding.

## Linux byte streams

The [offsets command](../benchmarks/line_index/README.md) defines `fn main() -> i32`. In standalone mode the compiler supplies the entry code, allocator and byte streams. A C host can link the assembly version to its own startup code and library functions.

| Operation | Contract |
|---|---|
| `readBytes(fd, data)` | An `i32` descriptor and a mutable byte view. Returns an `i64` count, zero at EOF for a nonempty request, or a negative error. |
| `writeBytes(fd, data)` | An `i32` descriptor and a readable byte view. Returns an `i64` count or a negative error. |

Both may transfer fewer bytes than requested. The caller retains the descriptor. Standalone programs use Linux system calls through the [common runtime](common). Hosted assembly calls libc. AIM and `-emit proof` record stream calls and owned storage per function. These are trusted library boundaries. General external declarations remain open.

## Owned files

A local `var input: File` starts closed. Only the declaring scope owns the descriptor. The compiler rejects copying, returning or casting a handle, passing it to user functions and discarding the result of a file operation. The [file counter](../benchmarks/file_count/axi/counter.axi) shows how to retry an interrupted read and propagate the first error.

```axi
fn first_block(path: []u8, data: [mut]u8) -> i64 {
    var input: File
    status := openRead(input, path)
    if status < 0 { return i64(status) }
    n := readBytes(input, data)
    if n < 0 { return n }
    status = closeFile(input)
    if status < 0 { return i64(status) }
    return n
}
```

| Operation | Success |
|---|---|
| `openRead(input, path)` | Opens an existing path read-only and returns zero as `i32`. |
| `createFile(output, path)` | Creates a new write-only file exclusively with mode 0600 subject to umask. Returns zero as `i32`. Existing files are preserved. |
| `readBytes(input, data)`, `writeBytes(output, data)` | Returns the `i64` transfer count. The byte view rules above apply. |
| `closeFile(input)` | Closes the owner and returns zero as `i32`. The owner can be opened again. |

These operations return negative Linux error numbers. Paths are byte views of up to 4,095 bytes without a terminator. The runtime rejects embedded NUL, copies the path into private storage and requests close-on-exec. Opening an occupied owner returns `-16`. Reading, writing or closing a closed owner returns `-9`. A close attempt consumes the descriptor even on error.

Normal scope exit, return, break and continue close remaining live owners in reverse declaration order. Automatic cleanup discards close errors. Call `closeFile` explicitly when the result matters. Traps do not unwind. Hosted and standalone builds both use the [Linux helper](common/linux_amd64/files.s). AIM and the proof report list owners and operations. These records describe checked restrictions and runtime assumptions. They do not prove that the program handles every error correctly.

## Native boundary and evidence

All functions use the x86-64 System V calling convention. A slice occupies a pointer and a 64-bit count, in that order. The first six integer words and eight floating-point arguments have independent register banks. Excess arguments use stack slots. A slice can straddle the register and stack boundary. Scalar floating results use XMM0. Small record results use up to two registers drawn from RAX, RDX, XMM0 and XMM1. The caller must provide live storage with valid addresses, truthful counts and no conflicting mutable aliases. The compiler limits the local frame and the stack argument area to 64 KiB each. It does not bound recursion or total stack use.

Use `axic -o output source.axi` for a standalone Linux x86-64 binary. With assembly output, `axic` emits GNU assembly. Assemble with `as --64` or link with GCC. The object contains an unloaded `.axi.aim` section. `-emit aim` reports signatures, calls, conservative slice accesses, frame sizes, loops and selected optimizations. Calls describe source dependencies even after inlining. The `graph_id` for programs conservatively identifies the expanded source including imported bodies. Ordinary builds use `core-0`, with costs unknown. A matching snapshot enables an explicit measured selection. `-emit explain` on the source reports the alternative trials.

## Inferred length bounds

The [longest run](../benchmarks/runs/axi/runs.axi) starts with `if len(result) < 2 { return 0 }`. Every path reaching the two writes in that block therefore has room for indices 0 and 1. The proof expires at block exit. A branch that can fall through keeps the checks. The loop condition `i < len(values)` covers `values[i]` when the only change to the index is a final step after the access. An earlier possible write to `i` keeps the check. Inspect these three source facts with `build/axic -emit proof axi/runs.axi` in the benchmark directory.

Run `make cli` in [file_count](../benchmarks/file_count/README.md) and inspect `build/axic -emit proof build/file-count`. The `newlines` function carries `result_bound` with the property `0 <= result <= len(data)` and the matched byte 10. The compiler derives this property from the checked loop, without a separate proof file. It applies to normal returns. It makes no claim that opening the file will succeed.

| Rule in AIM | Required source shape |
|---|---|
| `byte-count/v1` | Two zero-initialized `u64` locals, a forward `while` or `for` loop over a byte slice with one conditional counter increment per byte and an unchanged return of that counter. |
| `length/v1` | Return the length of the slice parameter. |
| `forward/v1` | Return a known bounded function applied directly to the same parameter. |
| `remaining/v1` | Return the length minus a known bounded result on that parameter. |

Each rule currently requires a single slice parameter and a `u64` result. The `from` field identifies the supporting function. In a one-sided slice such as `data[:newlines(data)]` the compiler uses the bound to omit the endpoint check. It evaluates the call once. A suffix such as `data[newlines(data):]` uses the same rule. A different input, an indirect call or an unproved expression keeps the runtime check. The count can equal the full length, so `data[newlines(data)]` still needs its index check.

The [composition tests](program/proof_test.go) exercise forward references and changed implementations. The rules are recomputed from source before emission. Reading metadata from an object only displays the recorded claims. Hosted programs must link calls to the functions the compiler checked.

## Inspect the evidence

Run `build/axic -emit proof axi/filter.axi` from the [filter benchmark](../benchmarks/filter/README.md) after `make check`. Use `build/axic -emit proof build/selected.o` after replay to inspect the chosen implementation. Reading an object or exported AIM record reports its embedded claims. It does not reverify the machine instructions.

| Bounds evidence | Meaning |
|---|---|
| `static` | A literal fits a fixed array, or a true `i < len(a)` condition dominates the access with the same unchanged `u64` index. The test can be an `if` or loop condition. |
| `runtime` | Check before the access. A possible write to the index in the body invalidates the shortcut, even inside another branch. |
| `guarded` | A recognized shift, reduction, byte scan or prefix copy checks the range for a group of accesses. |

An optimized [byte count](../benchmarks/file_count/README.md) can report a `count_guard`. Four independent counters each see at most 32 matches per byte lane before merging. The maximum of 128 fits in eight bits. Remaining complete vectors and individual bytes stay inside the slice.

A [longest run](../benchmarks/runs/README.md) selection can report a `run_guard`. The compiler requires a pure signed threshold predicate, a reset on failure, a single increment on success and a strict comparison for updating the best run. Packed variants carry the suffix through complete groups and finish the tail one element at a time. The report describes the lowering and keeps the original source bounds for inspection.

A selected [packed offset loop](../benchmarks/line_index/README.md#packed-offsets) reports an `offset_guard`. It processes full 64-byte blocks while the output count is below every applicable limit. Capacity changes return control to the source loop. The original per-access checks remain available on the scalar path.

The report identifies read-only parameters, caller obligations, numeric guards and the scope of any sampled validation. Lines refer to the expanded program. The compiler still reports `equivalence: unproven`. Bounds alone cannot establish that sorting is stable or a numerical optimization is correct for every input.

General references, ownership transfer, a broader standard library and complete effect proofs remain open.
