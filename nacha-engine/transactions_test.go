package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/moov-io/ach"
)

func TestGeneratorTransactionCatalog(t *testing.T) {
	seen := map[int]bool{}
	count := 0
	for kind, bySEC := range transactionCatalog() {
		for sec, options := range bySEC {
			for _, opt := range options {
				count++
				seen[opt.Code] = true
				p := testPlan()
				code := map[string]string{"return": "R01", "noc": "C01"}[kind]
				p.Batches = []BatchPlan{{Kind: kind, SEC: sec, Repeat: 1, Entries: []EntryPlan{{Repeat: 1, Code: code, TransactionCodes: map[string]int{sec: opt.Code}}}}}
				data, err := Build(p)
				if err != nil {
					t.Errorf("%s %s %d: %v", kind, sec, opt.Code, err)
					continue
				}
				if opt.Min == 0 && opt.Max > 0 {
					p.Batches[0].Entries[0].AmountCents = new(int)
					if _, err := Build(p); err != nil {
						t.Errorf("%s %s %d rejected optional zero: %v", kind, sec, opt.Code, err)
					}
				}
				records := strings.Split(string(data), "\n")
				if records[2][1:3] != fmt.Sprint(opt.Code) {
					t.Errorf("%s %s lost %d", kind, sec, opt.Code)
				}
				if opt.Max == 0 && records[2][29:39] != "0000000000" {
					t.Errorf("%s %s %d nonzero", kind, sec, opt.Code)
				}
				class := "225"
				if isCredit(opt.Code) {
					class = "220"
				}
				if sec == "ADV" {
					class = "280"
				}
				if records[1][1:4] != class {
					t.Errorf("%s %s %d service class", kind, sec, opt.Code)
				}
			}
		}
	}
	for code := 10; code <= 99; code++ {
		if ach.StandardTransactionCode(code) == nil && !seen[code] {
			t.Errorf("missing Moov code %d", code)
		}
	}
	t.Logf("%d combinations across %d codes", count, len(seen))
}

func TestRejectInvalidTransactionPlans(t *testing.T) {
	for _, tc := range []struct {
		kind, sec    string
		code, amount int
	}{
		{"payment", "PPD", 24, 0}, {"payment", "PPD", 55, 123}, {"payment", "ACK", 22, 1},
		{"payment", "MTE", 23, 0}, {"payment", "CCD", 34, 100}, {"return", "PPD", 32, 100},
		{"payment", "CIE", 27, 500}, {"reversal", "CIE", 22, 500}, {"noc", "COR", 37, 0},
		{"payment", "ADV", 22, 100}, {"payment", "ARC", 37, 2500001}, {"payment", "RCK", 27, 250001},
	} {
		p := testPlan()
		p.Batches = []BatchPlan{{Kind: tc.kind, SEC: tc.sec, Repeat: 1, Entries: []EntryPlan{{
			Repeat: 1, Code: map[string]string{"return": "R02", "noc": "C02"}[tc.kind],
			TransactionCodes: map[string]int{tc.sec: tc.code}, AmountCents: &tc.amount,
		}}}}
		if data, err := Build(p); err == nil || len(data) > 0 {
			t.Errorf("accepted %+v", tc)
		}
	}
}
