# h

https://h.christine.website

Run with optimization level 7 using `hlang -O7 -p "h ' h"`. Add
`-o program.wasm` to save the generated WebAssembly. In server mode, `-O7`
also applies to playground requests.

`-O7` computes the entire output at compile time, including the trailing
newline. The generated module exports `memory` and calls the host import
`h.write(offset: i32, length: i32)` once per invocation of its `h` export.
The default mode uses the original `h.h(character: i32)` import.
