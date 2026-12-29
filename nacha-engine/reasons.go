package engine

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/moov-io/ach"
)

// ReasonCodes is exported at extension build time from the same Moov checkout
// used to validate and serialize the generated entries.
func ReasonCodes() map[string]map[string]string {
	returns, changes := map[string]string{}, map[string]string{}
	for i := 0; i < 100; i++ {
		if r := ach.LookupReturnCode(fmt.Sprintf("R%02d", i)); r != nil {
			returns[r.Code] = r.Reason
		}
		if c := ach.LookupChangeCode(fmt.Sprintf("C%02d", i)); c != nil {
			changes[c.Code] = c.Reason
		}
	}
	return map[string]map[string]string{"return": returns, "noc": changes}
}

func returnCategory(code string) string {
	if ach.IsDishonoredReturnCode(code) {
		return ach.CategoryDishonoredReturn
	}
	if ach.IsContestedReturnCode(code) {
		return ach.CategoryDishonoredReturnContested
	}
	return ach.CategoryReturn
}

func attachReturn(e *ach.EntryDetail, code, original, odfi string, d time.Time) {
	e.Category = returnCategory(code)
	// Links to earlier events are synthetic, in distinct trace ranges.
	returned := odfi + "2" + original[9:]
	day := d.Format("002")
	switch e.Category {
	case ach.CategoryDishonoredReturn:
		a := ach.NewAddenda99Dishonored()
		a.DishonoredReturnReasonCode = code
		a.OriginalEntryTraceNumber = original
		a.OriginalReceivingDFIIdentification = odfi
		a.ReturnTraceNumber = returned
		a.ReturnSettlementDate = day
		a.ReturnReasonCode = "01"
		if code == "R69" {
			a.AddendaInformation = "01"
		}
		e.Addenda99Dishonored = a
	case ach.CategoryDishonoredReturnContested:
		a := ach.NewAddenda99Contested()
		a.ContestedReturnCode = code
		a.OriginalEntryTraceNumber = original
		a.DateOriginalEntryReturned = d.Format("060102")
		a.OriginalReceivingDFIIdentification = odfi
		a.OriginalSettlementDate = day
		a.ReturnTraceNumber = returned
		a.ReturnSettlementDate = day
		a.ReturnReasonCode = "01"
		a.DishonoredReturnTraceNumber = original[:8] + "3" + original[9:]
		a.DishonoredReturnSettlementDate = day
		a.DishonoredReturnReasonCode = map[string]string{"R71": "61", "R72": "68", "R73": "68", "R74": "69", "R75": "67", "R76": "69", "R77": "62"}[code]
		e.Addenda99Contested = a
	default:
		a := ach.NewAddenda99()
		a.ReturnCode, a.OriginalTrace, a.OriginalDFI = code, original, odfi
		if code == "R14" || code == "R15" {
			a.DateOfDeath = d.Format("060102")
		}
		e.Addenda99 = a
	}
}

func attachChange(e *ach.EntryDetail, code, original, odfi string) {
	e.Category = ach.CategoryNOC
	fixed := fmt.Sprintf("FIX%09d", rand.IntN(1000000000))
	if ach.IsRefusedChangeCode(code) {
		a := ach.NewAddenda98Refused()
		a.RefusedChangeCode, a.OriginalTrace, a.OriginalDFI = code, original, odfi
		a.ChangeCode, a.CorrectedData, a.TraceSequenceNumber = "C01", fixed, original[8:]
		e.Addenda98Refused = a
		return
	}
	route := "031300012"
	if odfi == route[:8] {
		route = "021000021"
	}
	a := ach.NewAddenda98()
	a.ChangeCode, a.OriginalTrace, a.OriginalDFI = code, original, odfi
	switch code {
	case "C08":
		a.CorrectedData = route
	case "C13":
		a.CorrectedData = "TEST ADDENDA FORMAT"
	case "C14":
		a.CorrectedData = "IAT"
	default:
		a.CorrectedData = ach.WriteCorrectionData(code, &ach.CorrectedData{RoutingNumber: route, AccountNumber: fixed, Name: "TEST RECEIVER", TransactionCode: 37, Identification: "ID" + original[8:]})
	}
	e.Addenda98 = a
}
