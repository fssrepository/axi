import squares

export fn squared_difference_u32(a:u32, b:u32) -> u32
    delta = sub.wrap(a, b)
    result = squares.square_u32(delta)

export fn squared_difference_f32(a:f32, b:f32) -> f32
    delta = sub.float(a, b)
    result = squares.square_f32(delta)
