fn distance(x:u32, y:u32) -> u32
    smaller = lt.u32(x, y)
    up = sub.wrap(y, x)
    down = sub.wrap(x, y)
    result = select.u32(smaller, up, down)

map abs_diff(a:u32[n], b:u32[n]) -> unique u32[n]
    out = distance(a, b)
