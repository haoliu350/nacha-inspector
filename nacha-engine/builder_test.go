package engine

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func testPlan() Plan {
	return Plan{Origin: "031300012", Destination: "021000021", Date: "2026-12-28", Modifier: "A", Batches: []BatchPlan{
		{Repeat: 2, Kind: "payment", SEC: "CCD", ODFI: "021000021", Entries: []EntryPlan{{Repeat: 2, Code: "27", RDFI: "031300012"}}},
		{Repeat: 1, Kind: "return", SEC: "PPD", Entries: []EntryPlan{{Repeat: 1, Code: "R01"}, {Repeat: 2, Code: "R02"}, {Repeat: 1, Code: "R03"}, {Repeat: 1, Code: "R04"}}},
		{Repeat: 1, Kind: "noc", SEC: "COR", Entries: []EntryPlan{{Repeat: 1, Code: "C01"}, {Repeat: 1, Code: "C02"}, {Repeat: 1, Code: "C03"}}},
	}}
}

func TestBuildPlan(t *testing.T) {
	p := testPlan()
	cents := 12345
	p.Batches[0].Entries[0].AmountCents = &cents
	data, err := Build(p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.Control.BatchCount != 4 || f.Control.EntryAddendaCount != 24 {
		t.Fatal("incorrect expanded controls")
	}
	for _, b := range f.Batches[:2] {
		for _, e := range b.GetEntries() {
			if e.Amount != cents || e.RDFIIdentification != "03130001" || !strings.HasPrefix(e.TraceNumber, "02100002") {
				t.Fatal("overrides lost")
			}
		}
	}
	a := f.Batches[3].GetEntries()[2].Addenda98
	c := a.ParseCorrectedData()
	if c == nil || c.AccountNumber == "" || !routing(c.RoutingNumber) {
		t.Fatal("invalid C03 correction")
	}
}

func TestInvalidPlans(t *testing.T) {
	for _, mutate := range []func(*BatchPlan){
		func(b *BatchPlan) { b.Repeat = 0 },
		func(b *BatchPlan) { b.Repeat = 5001 },
		func(b *BatchPlan) { b.Entries[0].Repeat = 1000001 },
		func(b *BatchPlan) { b.Entries[0].Code = "R02" },
		func(b *BatchPlan) { b.Entries[0].Account = strings.Repeat("a", 18) },
		func(b *BatchPlan) { b.Entries[0].AmountCents = new(int) },
		func(b *BatchPlan) { b.SEC = "COR" },
		func(b *BatchPlan) { b.ODFI = "123" },
	} {
		p := testPlan()
		mutate(&p.Batches[0])
		if data, err := Build(p); err == nil || len(data) > 0 {
			t.Fatalf("accepted invalid rule %+v", p.Batches[0])
		}
	}
}

func TestTemplateSECValidation(t *testing.T) {
	for _, codes := range [][]string{{"PPD", "CCD", "CTX"}, {"PPD", "PPD"}, {"PPD", "COR"}, {"BAD"}} {
		p := testPlan()
		p.Batches[0].SEC = ""
		p.Batches[0].SECs = codes
		if _, err := Build(p); err == nil {
			t.Fatalf("invalid SEC selection accepted %v", codes)
		}
	}
}

func TestSECFiles(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		batches, entries, returns, nocs int
	}{
		{"returns-and-nocs", 2, 200, 100, 100}, {"all-payments", 21, 42, 0, 0}, {"all-responses", 21, 42, 40, 2}, {"advice", 1, 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile("templates/" + tc.name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var p Plan
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
			data, err := Build(p)
			if err != nil {
				t.Fatal(err)
			}
			r := fixtureReport(t, data)
			if !r.Valid || r.SourceCount != 0 {
				t.Fatalf("%+v", r)
			}
			var batches, entries, returns, nocs int
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				if len(line) != 94 {
					t.Fatal("incorrect record width")
				}
				switch line[0] {
				case '5':
					batches++
				case '6':
					entries++
				case '7':
					switch line[1:3] {
					case "98":
						nocs++
					case "99":
						returns++
					}
				}
			}
			if batches != tc.batches || entries != tc.entries || returns != tc.returns || nocs != tc.nocs {
				t.Fatalf("unexpected counts %d %d %d %d", batches, entries, returns, nocs)
			}
		})
	}
}

func TestReversalDescriptionOverride(t *testing.T) {
	p := testPlan()
	p.Batches = p.Batches[:1]
	b := &p.Batches[0]
	b.Kind = "reversal"
	b.Description = "CUSTOM"
	data, err := Build(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "REVERSAL  ") != 2 {
		t.Fatal("missing reversal header override")
	}
	b.SEC = "ENR"
	if _, err := Build(p); err == nil {
		t.Fatal("ENR cannot use REVERSAL")
	}
}

func TestStreamMixedFile(t *testing.T) {
	p := testPlan()
	p.Batches = append(p.Batches, BatchPlan{Kind: "payment", SECs: []string{"IAT", "PPD", "POS", "ARC"}, Repeat: 4, Entries: []EntryPlan{{Repeat: 1, Code: "22"}}})
	p.Batches[0].Repeat = 10
	p.Batches[0].Entries[0].Repeat = 10000
	data, err := Build(p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.IATBatches) != 1 || f.Control.BatchCount != len(f.Batches)+1 || f.Control.BlockCount*950 != len(data) {
		t.Fatalf("bad streamed control: %+v", f.Control)
	}
}

func TestPlanLimits(t *testing.T) {
	p := testPlan()
	p.Batches = p.Batches[:1]
	b := &p.Batches[0]
	b.Repeat = 100
	b.Entries[0].Repeat = 20000
	if err := p.check(); err != nil {
		t.Fatal(err)
	}
	if total, err := planSize(p); total != 2_000_000 || err != nil {
		t.Fatal(total, err)
	}
	b.Entries[0].Repeat++
	if err := p.check(); err == nil {
		t.Fatal("exceeded file entry limit")
	}
	b.Repeat = 1
	b.Entries[0].Repeat = 500000
	if _, err := planSize(p); err == nil {
		t.Fatal("batch record overflow")
	}
	b.SEC = "IAT"
	b.Repeat = 20
	b.Entries[0].Repeat = 100000
	if _, err := planSize(p); err == nil {
		t.Fatal("block count overflow")
	}
}
