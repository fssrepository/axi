map difference(current:u32[n], stored:u32[n]) -> unique u32[n]
mask = xor.bits(current, stored)
