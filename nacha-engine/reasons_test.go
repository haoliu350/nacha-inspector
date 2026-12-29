package engine

import (
	"strings"
	"testing"

	"github.com/moov-io/ach"
)

func TestEveryMoovReasonRoundTrips(t *testing.T) {
	for kind, codes := range ReasonCodes() {
		for code := range codes {
			t.Run(code, func(t *testing.T) {
				p := testPlan()
				sec := "PPD"
				if kind == "noc" {
					sec = "COR"
				}
				if code >= "R80" && code <= "R85" {
					sec = "IAT"
				}
				if code >= "R40" && code <= "R47" {
					sec = "ENR"
				}
				if code >= "R50" && code <= "R53" {
					sec = "RCK"
				}
				p.Batches = []BatchPlan{{Kind: kind, SEC: sec, Repeat: 1, Entries: []EntryPlan{{Code: code, Repeat: 1}}}}
				data, err := Build(p)
				if err != nil {
					t.Fatal(err)
				}
				f, err := Parse(data)
				if err != nil {
					t.Fatal(err)
				}
				if sec == "IAT" {
					if a := f.IATBatches[0].GetEntries()[0].Addenda99; a == nil || a.ReturnCode != code {
						t.Fatal("lost IAT return")
					}
					return
				}
				e := f.Batches[0].GetEntries()[0]
				switch {
				case ach.IsRefusedChangeCode(code):
					if a := e.Addenda98Refused; a == nil || a.RefusedChangeCode != code || a.ChangeCode == "" || a.TraceNumber != e.TraceNumber {
						t.Fatal("lost refused NOC")
					}
				case kind == "noc":
					if a := e.Addenda98; a == nil || a.ChangeCode != code || strings.TrimSpace(a.CorrectedData) == "" {
						t.Fatal("lost correction")
					}
				case ach.IsDishonoredReturnCode(code):
					if a := e.Addenda99Dishonored; a == nil || a.DishonoredReturnReasonCode != code || a.ReturnTraceNumber == "" || a.TraceNumber != e.TraceNumber {
						t.Fatal("lost dishonor")
					}
				case ach.IsContestedReturnCode(code):
					if a := e.Addenda99Contested; a == nil || a.ContestedReturnCode != code || a.DishonoredReturnTraceNumber == "" || a.TraceNumber != e.TraceNumber {
						t.Fatal("lost contest")
					}
				default:
					if a := e.Addenda99; a == nil || a.ReturnCode != code {
						t.Fatal("lost return")
					}
				}
			})
		}
	}
}
