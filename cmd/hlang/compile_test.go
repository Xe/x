package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"within.website/x/cmd/hlang/run"
)

func TestCompileO7(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name   string
		source string
		output string
	}
	for _, tt := range []testCase{
		{name: "h", source: "h", output: "h\n"},
		{name: "apostrophe", source: "'", output: "'\n"},
		{name: "mixed", source: "h  ' h '", output: "h'h'\n"},
		{name: "signed LEB128 boundary", source: strings.Repeat("h ", 62) + "'", output: strings.Repeat("h", 62) + "'\n"},
		{name: "exactly one memory page", source: strings.Repeat("h ", 65534) + "'", output: strings.Repeat("h", 65534) + "'\n"},
		{name: "crosses a memory page", source: strings.Repeat("h ", 65535) + "'", output: strings.Repeat("h", 65535) + "'\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			optimized, err := compile(tt.source, true)
			if err != nil {
				t.Fatal(err)
			}
			legacy, err := compile(tt.source, false)
			if err != nil {
				t.Fatal(err)
			}
			if optimized.Source != legacy.Source || optimized.AST != legacy.AST {
				t.Fatal("optimization changed the source or AST")
			}
			result, err := run.Run(optimized.Binary)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tt.output {
				t.Errorf("wrong output: got %d bytes, want %d bytes", len(result.Output), len(tt.output))
			}
		})
	}
}

func TestPlaygroundO7(t *testing.T) {
	previous := *optimize
	*optimize = true
	t.Cleanup(func() { *optimize = previous })

	const source = "h ' h"
	result := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/playground", strings.NewReader(source))
	runPlayground(result, request)
	if result.Code != http.StatusOK {
		t.Fatalf("playground returned status %d: %s", result.Code, result.Body)
	}

	var response struct {
		Program CompiledProgram `json:"prog"`
		Results run.ExecResult  `json:"res"`
	}
	if err := json.NewDecoder(result.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if got, want := response.Results.Output, "h'h\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
	optimized, err := compile(source, true)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(response.Program.Binary, optimized.Binary) {
		t.Error("playground did not return the optimized module")
	}
}
