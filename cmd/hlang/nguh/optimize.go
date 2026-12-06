package nguh

import (
	"fmt"
	"math"

	"github.com/eaburns/peggy/peg"
	"github.com/go-interpreter/wagon/wasm/leb128"
)

// CompileO7 evaluates the program's output at compile time and emits a single
// call to h.write, including the trailing newline.
func CompileO7(tree *peg.Node) ([]byte, error) {
	nodes := instructions(tree)
	outputSize := uint64(len(nodes)) + 1
	// The data section has a u32 size and adds up to ten bytes of metadata.
	if outputSize > math.MaxUint32-10 {
		return nil, fmt.Errorf("h: output is too large for a WebAssembly data section")
	}

	output := make([]byte, len(nodes)+1)
	for i, node := range nodes {
		switch node.Text {
		case "h", "'":
			output[i] = node.Text[0]
		default:
			return nil, invalidInstruction(node)
		}
	}
	output[len(nodes)] = '\n'

	body := []byte{
		0x00,       // no locals
		0x41, 0x00, // i32.const 0 (output offset)
		0x41, // i32.const (output length)
	}
	body = leb128.AppendSleb128(body, int64(int32(outputSize)))
	body = append(body, 0x10, 0x00, 0x0b) // call h.write, end
	return compileModule(body, output)
}
