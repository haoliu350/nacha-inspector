package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func template(t *testing.T, code string) Rules {
	t.Helper()
	data, err := os.ReadFile("templates/" + code + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var r Rules
	if err = json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestSamples(t *testing.T) {
	for code, name := range map[string]string{"R01": "returns", "C01": "nocs"} {
		t.Run(code, func(t *testing.T) {
			r := template(t, code)
			got, err := Generate(r)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile("samples/100-" + name + ".ach")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, data) {
				t.Fatal("sample differs from template")
			}
			f, err := Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			c := f.Control
			if c.BatchCount != 1 || c.BlockCount != 21 || c.EntryAddendaCount != 200 || c.EntryHash != 313000100 || c.TotalDebitEntryDollarAmountInFile != 100*r.AmountCents || c.TotalCreditEntryDollarAmountInFile != 0 {
				t.Fatal("wrong controls")
			}
			entries := f.Batches[0].GetEntries()
			if len(entries) != 100 {
				t.Fatal("wrong entry count")
			}
			for i, e := range entries {
				if code == "R01" && (e.Addenda99 == nil || e.Addenda99.ReturnCode != "R01" || e.Amount != 2500 || e.Addenda98 != nil) {
					t.Fatalf("bad return %d", i)
				}
				if code == "C01" && (e.Addenda98 == nil || e.Addenda98.ChangeCode != "C01" || e.Amount != 0 || e.Addenda98.CorrectedData == e.DFIAccountNumber || e.Addenda99 != nil) {
					t.Fatalf("bad NOC %d", i)
				}
			}
			records := Positions(data)
			if len(records) != 210 {
				t.Fatal("wrong record count")
			}
			for i, rec := range records {
				if rec.Layout == "raw" || rec.Line != i+1 || rec.Column != 1 {
					t.Fatalf("bad layout at %d", i)
				}
				pos := 1
				for _, f := range rec.Fields {
					if f.Start != pos || len(f.Raw) != f.End-f.Start+1 {
						t.Fatal("field mismatch")
					}
					pos = f.End + 1
				}
				if pos != 95 {
					t.Fatal("incomplete layout")
				}
			}
			// Make the first amount disagree with the control totals.
			bad := bytes.Replace(data, []byte("TEST0000000001   000000"), []byte("TEST0000000001   100000"), 1)
			if _, err := Parse(bad); err == nil {
				t.Fatal("accepted corrupted amount")
			}
			if verify(bad, r) == nil {
				t.Fatal("independent verification missed modified amount")
			}
		})
	}
}
func TestPositions(t *testing.T) {
	r := template(t, "R01")
	r.Count = 3 // one complete block without padding
	data, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, sep := range []string{"", "\r\n"} {
		records := Positions(bytes.ReplaceAll(data, []byte("\n"), []byte(sep)))
		entry := records[2]
		amount := entry.Fields[5]
		if amount.Start != 30 || amount.End != 39 || amount.Raw != "0000002500" {
			t.Fatal(amount)
		}
		if sep == "" && (entry.Column != 189 || entry.Line != 1) {
			t.Fatal("wrong contiguous offset")
		}
		if sep != "" && (entry.Column != 1 || entry.Line != 3) {
			t.Fatal("wrong CRLF offset")
		}
	}
}
func TestInvalidRules(t *testing.T) {
	for _, edit := range []func(*Rules){
		func(r *Rules) { r.Count = 0 }, func(r *Rules) { r.Code = "C01" }, func(r *Rules) { r.AmountCents = -1 },
		func(r *Rules) { r.OriginalODFI = "031300013" }, func(r *Rules) { r.CompanyName = "OVERLONG COMPANY NAME" },
		func(r *Rules) { r.Count = 100000; r.AmountCents = 9999999999 }, func(r *Rules) { r.Code = "R99" },
	} {
		r := template(t, "R01")
		edit(&r)
		if _, err := Generate(r); err == nil {
			t.Fatal("accepted invalid template")
		}
	}
}
