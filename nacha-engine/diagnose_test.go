package engine

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func fixtureReport(t *testing.T, data []byte) Report {
	t.Helper()
	r, err := Diagnose(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDiagnosticRecovery(t *testing.T) {
	data, err := os.ReadFile("samples/inspection-warnings.ach")
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range [][]byte{data, bytes.ReplaceAll(data, []byte("\n"), nil), bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))} {
		r := fixtureReport(t, input)
		if r.Valid || r.Recovery != "relaxed" || r.Count != 4 || r.Issues[0].Record != 3 || r.Issues[0].Field != "account" || r.Issues[2].Record != 101 || r.Issues[2].Field != "checkDigit" {
			t.Fatalf("%+v", r)
		}
		if _, err := Parse(input); err == nil {
			t.Fatal("strict parser accepted invalid input")
		}
	}
}

func TestStructuralAndSourceIssues(t *testing.T) {
	data, err := os.ReadFile("samples/100-nocs.ach")
	if err != nil {
		t.Fatal(err)
	}
	if r := fixtureReport(t, data); !r.Valid || r.SourceCount != 0 {
		t.Fatalf("%+v", r)
	}
	lines := strings.Split(string(data), "\n")
	if r := fixtureReport(t, []byte(strings.Join(lines[:203], "\n"))); r.Valid || r.Recovery != "partial" {
		t.Fatalf("%+v", r)
	}
	lines[2] = lines[2][:29] + strings.Repeat(" ", 10) + lines[2][39:]
	r := fixtureReport(t, []byte(strings.Join(lines, "")))
	if !r.Valid || r.SourceCount != 1 || r.SourceIssues[0].Record != 3 || r.SourceIssues[0].Column != 30 {
		t.Fatalf("%+v", r)
	}
	lines[4] = lines[4][:14] + "\x00" + lines[4][15:]
	r = fixtureReport(t, []byte(strings.Join(lines, "\r\n")))
	if r.SourceCount != 2 || r.SourceIssues[1].Column != 15 {
		t.Fatalf("%+v", r)
	}
	lines[1] = lines[1][:4] + strings.Repeat(" ", 16) + lines[1][20:]
	r = fixtureReport(t, []byte(strings.Join(lines, "\n")))
	if r.Count <= maxFindings || len(r.Issues) != maxFindings {
		t.Fatal("unbounded or missing findings")
	}
}

func TestPackedPartialRecord(t *testing.T) {
	data := []byte(strings.Repeat("9", 94) + "6short")
	rows := Positions(data)
	r := fixtureReport(t, data)
	if len(rows) != 2 || rows[1].Column != 95 || r.SourceCount != 1 || r.SourceIssues[0].Record != 2 || r.SourceIssues[0].Column != 6 {
		t.Fatalf("%+v", r)
	}
}
