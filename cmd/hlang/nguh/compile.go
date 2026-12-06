package nguh

import (
	"bytes"
	"fmt"
	"io"

	"github.com/eaburns/peggy/peg"
	"github.com/go-interpreter/wagon/wasm/leb128"
)

// Section is a WebAssembly binary section.
type Section struct {
	Kind uint32
	Len  uint32
	Data bytes.Buffer
}

// WebAssembly section types
const (
	SectionTypeType   = 0x01
	SectionTypeImport = 0x02
	SectionTypeFunc   = 0x03
	SectionTypeMemory = 0x05
	SectionTypeExport = 0x07
	SectionTypeCode   = 0x0a
	SectionTypeData   = 0x0b
)

// Commit turns a section into WebAssembly bytecode
func (s *Section) Commit(out io.Writer) error {
	if s.Len != uint32(s.Data.Len()) {
		s.Len = uint32(s.Data.Len())
	}

	if _, err := leb128.WriteVarUint32(out, s.Kind); err != nil {
		return err
	}
	if _, err := leb128.WriteVarUint32(out, s.Len); err != nil {
		return err
	}

	if _, err := io.Copy(out, &s.Data); err != nil {
		return err
	}

	return nil
}

const (
	ExportFunc  = 0x60
	WASMi32Type = 0x7f
)

func Compile(tree *peg.Node) ([]byte, error) {
	funcBuf := bytes.NewBuffer([]byte{
		0x01,       // 1 local declaration
		0x03, 0x7f, // 3 i32 values - (local i32 i32 i32)
		0x41, 0x0a, // i32.const 10 '\n'
		0x21, 0x00, // local.set 0
		0x41, 0xe8, 0x00, // i32.const 104 - 'h'
		0x21, 0x01, // local.set 1
		0x41, 0x27, // i32.const 39 '
		0x21, 0x02, // local.set 2
	})

	for _, node := range instructions(tree) {
		if err := compileOneNode(funcBuf, node); err != nil {
			return nil, err
		}
	}

	// finally print newline
	funcBuf.Write([]byte{
		0x20, 0x00, // local.get 0
		0x10, 0x00, // call 0
		0x01, 0x01, // two padding NOPs to get a single `h` binary to be 69 bytes.
		0x0b, // end of function
	})

	return compileModule(funcBuf.Bytes(), nil)
}

// compileModule emits the legacy character import when output is nil, or the
// bulk output import and its backing data segment otherwise.
func compileModule(body, output []byte) ([]byte, error) {
	out := bytes.NewBuffer([]byte{
		// WebAssembly binary header / magic numbers
		0x00, 0x61, 0x73, 0x6d, // \0asm wasm magic number
		0x01, 0x00, 0x00, 0x00, // version 1
	})

	typeS := &Section{Kind: SectionTypeType}
	typeS.Data.WriteByte(0x02) // two function types
	if output != nil {
		typeS.Data.Write([]byte{ExportFunc, 0x02, WASMi32Type, WASMi32Type, 0x00})
	} else {
		typeS.Data.Write([]byte{ExportFunc, 0x01, WASMi32Type, 0x00})
	}
	typeS.Data.Write([]byte{ExportFunc, 0x00, 0x00}) // entry point, () -> ()

	if err := typeS.Commit(out); err != nil {
		return nil, fmt.Errorf("can't write type section: %v", err)
	}

	importS := &Section{Kind: SectionTypeImport}
	importS.Data.Write([]byte{0x01, 0x01, 'h'}) // one import from module "h"
	if output != nil {
		importS.Data.WriteByte(0x05)
		importS.Data.WriteString("write")
	} else {
		importS.Data.Write([]byte{0x01, 'h'})
	}
	importS.Data.Write([]byte{0x00, 0x00}) // function import, type 0

	if err := importS.Commit(out); err != nil {
		return nil, fmt.Errorf("can't write import section: %v", err)
	}

	funcS := &Section{Kind: SectionTypeFunc}
	funcS.Data.Write([]byte{
		0x01, // function 1
		0x01, // type 1
	})

	if err := funcS.Commit(out); err != nil {
		return nil, fmt.Errorf("can't write func section: %v", err)
	}

	exportS := &Section{Kind: SectionTypeExport}
	if output != nil {
		const pageSize = 65536
		pages := (uint64(len(output)) + pageSize - 1) / pageSize
		memoryS := &Section{Kind: SectionTypeMemory}
		memoryS.Data.Write([]byte{0x01, 0x00}) // one memory, minimum size only
		leb128.WriteVarUint32(&memoryS.Data, uint32(pages))
		if err := memoryS.Commit(out); err != nil {
			return nil, fmt.Errorf("can't write memory section: %w", err)
		}
		exportS.Data.WriteByte(0x02)
	} else {
		exportS.Data.WriteByte(0x01)
	}
	exportS.Data.Write([]byte{0x01, 'h', 0x00, 0x01}) // "h", function 1
	if output != nil {
		exportS.Data.WriteByte(0x06)
		exportS.Data.WriteString("memory")
		exportS.Data.Write([]byte{0x02, 0x00}) // memory 0
	}

	if err := exportS.Commit(out); err != nil {
		return nil, fmt.Errorf("can't write export section: %v", err)
	}

	codeS := &Section{Kind: SectionTypeCode}
	codeS.Data.WriteByte(0x01) // one function body
	leb128.WriteVarUint32(&codeS.Data, uint32(len(body)))
	codeS.Data.Write(body)
	if err := codeS.Commit(out); err != nil {
		return nil, fmt.Errorf("can't write code section: %w", err)
	}

	if output != nil {
		dataS := &Section{Kind: SectionTypeData}
		dataS.Data.Write([]byte{0x01, 0x00, 0x41, 0x00, 0x0b}) // one active segment at offset zero
		leb128.WriteVarUint32(&dataS.Data, uint32(len(output)))
		dataS.Data.Write(output)
		if err := dataS.Commit(out); err != nil {
			return nil, fmt.Errorf("can't write data section: %w", err)
		}
	}

	return out.Bytes(), nil
}

func instructions(tree *peg.Node) []*peg.Node {
	if len(tree.Kids) == 0 {
		return []*peg.Node{tree}
	}
	return tree.Kids
}

func compileOneNode(out io.Writer, node *peg.Node) error {
	switch node.Text {
	case "h":
		if _, err := out.Write([]byte{
			0x20, 0x01, // local.get 1
			0x10, 0x00, // call 0
		}); err != nil {
			return err
		}
	case "'":
		if _, err := out.Write([]byte{
			0x20, 0x02, // local.get 2
			0x10, 0x00, // call 0
		}); err != nil {
			return err
		}
	default:
		return invalidInstruction(node)
	}

	return nil
}

func invalidInstruction(node *peg.Node) error {
	return fmt.Errorf("h: le vi lerfu zo %q cu gentoldra", node.Text)
}
