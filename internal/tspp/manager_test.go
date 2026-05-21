package tspp

import "testing"

func TestParseTSPOutput(t *testing.T) {
	output := `ID   State      Output               E-Level  Times                Command
1    running    /tmp/out.log         0        0:01                 bash -lc echo hello
2    finished   /tmp/other.log       0        0:00 05/21/2026      python task.py --flag \
  --next value
`

	header, rows := parseTSPOutput(output)
	if header == "" {
		t.Fatal("expected header")
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].ID != "1" || rows[0].State != "> running" {
		t.Fatalf("unexpected first row: %+v", rows[0])
	}
	if rows[1].Command != "python task.py --flag \\\n  --next value" {
		t.Fatalf("unexpected multi-line command: %q", rows[1].Command)
	}
}

func TestParseTSPOutputWithSparseColumns(t *testing.T) {
	output := `ID   State      Output               E-Level  Times(r/u/s)   Command [run=1/1]
0    running    /tmp/ts-out.log                         fpinfer --input foo --bar baz
1    queued     (file)                                  sleep 5
`

	_, rows := parseTSPOutput(output)
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].Command != "fpinfer --input foo --bar baz" {
		t.Fatalf("unexpected running command: %q", rows[0].Command)
	}
	if rows[1].Command != "sleep 5" {
		t.Fatalf("unexpected queued command: %q", rows[1].Command)
	}
}

func TestWrapByWidth(t *testing.T) {
	lines := wrapByWidth("abcdef", 3)
	if len(lines) != 2 || lines[0] != "abc" || lines[1] != "def" {
		t.Fatalf("unexpected wrap result: %#v", lines)
	}
}
