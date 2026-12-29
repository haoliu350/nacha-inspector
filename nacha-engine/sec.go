package engine

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/moov-io/ach"
)

func noAddenda(sec string) bool {
	switch sec {
	case "ARC", "BOC", "POP", "RCK", "TEL", "TRC", "XCK":
		return true
	}
	return false
}

func payment05(sec string) bool {
	switch sec {
	case "PPD", "CCD", "CTX", "CIE", "ACK", "ATX", "DNE", "ENR", "TRX", "WEB":
		return true
	}
	return false
}

func (b BatchPlan) description() string {
	if b.Kind == "reversal" {
		return "REVERSAL"
	}
	switch b.SEC {
	case "RCK":
		return "REDEPCHECK"
	case "ENR":
		return "AUTOENROLL"
	}
	return fallback(b.Description, fmt.Sprintf("TEST%06d", rand.IntN(1000000)))
}

// The selected direction applies to flexible SEC codes. Other batches
// require their own direction or zero-dollar remittance/prenote code.
func (b BatchPlan) defaultTransaction(code string) int {
	if b.SEC == "ADV" {
		if code == "27" {
			return 82
		}
		return 81
	}
	if b.Kind == "noc" {
		return ach.CheckingReturnNOCDebit
	}
	if b.Kind == "return" {
		switch b.SEC {
		case "CIE", "DNE", "ENR", "ATX", "ACK":
			return ach.CheckingReturnNOCCredit
		}
		return ach.CheckingReturnNOCDebit
	}
	switch b.SEC {
	case "ACK", "ATX":
		return ach.CheckingZeroDollarRemittanceCredit
	case "DNE", "ENR":
		return ach.CheckingPrenoteCredit
	case "CIE":
		if b.Kind == "reversal" {
			return ach.CheckingDebit
		}
		return ach.CheckingCredit
	case "ARC", "BOC", "POP", "RCK", "TEL", "TRC", "TRX", "XCK":
		if b.Kind == "reversal" {
			return ach.CheckingCredit
		}
		return ach.CheckingDebit
	}
	if code == "27" {
		return ach.CheckingDebit
	}
	return ach.CheckingCredit
}

func (b BatchPlan) serviceClass() int {
	credit, debit := false, false
	for _, r := range b.Entries {
		if isCredit(b.transaction(r)) {
			credit = true
		} else {
			debit = true
		}
	}
	if credit && debit {
		return ach.MixedDebitsAndCredits
	}
	if credit {
		return ach.CreditsOnly
	}
	return ach.DebitsOnly
}

func specialEntry(e *ach.EntryDetail, b BatchPlan, original string, i int) {
	switch b.SEC {
	case "ACK", "ATX":
		e.Amount = 0
		e.SetOriginalTraceNumber(original)
	case "DNE", "ENR":
		e.Amount = 0
	case "ARC", "BOC", "RCK":
		e.SetCheckSerialNumber(fmt.Sprintf("%09d", i))
	case "POP":
		e.SetPOPCheckSerialNumber(fmt.Sprintf("%09d", i))
		e.SetPOPTerminalCity("SEAT")
		e.SetPOPTerminalState("WA")
	case "TRC", "XCK":
		e.SetCheckSerialNumber(fmt.Sprintf("%09d", i))
		e.SetProcessControlField("CHECK1")
		e.SetItemResearchNumber(fmt.Sprintf("%010d", i))
		e.SetItemTypeIndicator("01")
	case "TRX":
		e.SetItemTypeIndicator("01")
	case "WEB", "TEL":
		e.DiscretionaryData = "S"
	}
}

func advice(e *ach.EntryDetail, b *ach.BatchHeader, d time.Time, i int) *ach.ADVEntryDetail {
	a := ach.NewADVEntryDetail()
	a.TransactionCode = e.TransactionCode
	a.SetRDFI(e.RDFIIdentification + e.CheckDigit)
	a.DFIAccountNumber = e.DFIAccountNumber
	a.Amount = e.Amount
	a.AdviceRoutingNumber = b.ODFIIdentification + fmt.Sprint(ach.CalculateCheckDigit(b.ODFIIdentification))
	a.FileIdentification = "11131"
	a.IndividualName = e.IndividualName
	a.ACHOperatorRoutingNumber = b.ODFIIdentification
	a.JulianDay = d.YearDay()
	a.SequenceNumber = i
	return a
}

func international(h *ach.BatchHeader) ach.IATBatch {
	bh := ach.NewIATBatchHeader()
	bh.ServiceClassCode = h.ServiceClassCode
	bh.ForeignExchangeIndicator = "FF"
	bh.ForeignExchangeReferenceIndicator = 3
	bh.ISODestinationCountryCode = "US"
	bh.OriginatorIdentification = h.CompanyIdentification
	bh.StandardEntryClassCode = ach.IAT
	bh.CompanyEntryDescription = h.CompanyEntryDescription
	bh.ISOOriginatingCurrencyCode = "CAD"
	bh.ISODestinationCurrencyCode = "USD"
	bh.ODFIIdentification = h.ODFIIdentification
	bh.EffectiveEntryDate = h.EffectiveEntryDate
	bh.SettlementDate = h.SettlementDate
	return ach.NewIATBatch(bh)
}

func internationalEntry(e *ach.EntryDetail, h *ach.BatchHeader, odfi, rdfi string, seq int) *ach.IATEntryDetail {
	a := ach.NewIATEntryDetail()
	a.TransactionCode = e.TransactionCode
	a.SetRDFI(rdfi)
	a.DFIAccountNumber = e.DFIAccountNumber
	a.Amount = e.Amount
	a.AddendaRecords = 7
	a.Category = ach.CategoryForward
	if e.Addenda99 != nil {
		a.AddendaRecords++
		a.Category = ach.CategoryReturn
		a.Addenda99 = e.Addenda99
		a.Addenda99.IATPaymentAmount(fmt.Sprintf("%010d", e.Amount))
	}
	a.SetTraceNumber(h.ODFIIdentification, seq)
	a.Addenda10 = ach.NewAddenda10()
	a.Addenda10.TransactionTypeCode = "ANN"
	a.Addenda10.ForeignPaymentAmount = e.Amount
	a.Addenda10.ForeignTraceNumber = fmt.Sprintf("TEST%07d", seq)
	a.Addenda10.Name = e.IndividualName
	a.Addenda10.EntryDetailSequenceNumber = seq
	a.Addenda11 = ach.NewAddenda11()
	a.Addenda11.OriginatorName = h.CompanyName
	a.Addenda11.OriginatorStreetAddress = "100 TEST STREET"
	a.Addenda11.EntryDetailSequenceNumber = seq
	a.Addenda12 = ach.NewAddenda12()
	a.Addenda12.OriginatorCityStateProvince = "TORONTO*ON\\"
	a.Addenda12.OriginatorCountryPostalCode = "CA*M5V1A1\\"
	a.Addenda12.EntryDetailSequenceNumber = seq
	a.Addenda13 = ach.NewAddenda13()
	a.Addenda13.ODFIName = "TEST ORIGIN"
	a.Addenda13.ODFIIDNumberQualifier = "01"
	a.Addenda13.ODFIIdentification = odfi
	a.Addenda13.ODFIBranchCountryCode = "CA"
	a.Addenda13.EntryDetailSequenceNumber = seq
	a.Addenda14 = ach.NewAddenda14()
	a.Addenda14.RDFIName = "TEST DESTINATION"
	a.Addenda14.RDFIIDNumberQualifier = "01"
	a.Addenda14.RDFIIdentification = rdfi
	a.Addenda14.RDFIBranchCountryCode = "US"
	a.Addenda14.EntryDetailSequenceNumber = seq
	a.Addenda15 = ach.NewAddenda15()
	a.Addenda15.ReceiverIDNumber = e.IdentificationNumber
	a.Addenda15.ReceiverStreetAddress = "200 TEST STREET"
	a.Addenda15.EntryDetailSequenceNumber = seq
	a.Addenda16 = ach.NewAddenda16()
	a.Addenda16.ReceiverCityStateProvince = "SEATTLE*WA\\"
	a.Addenda16.ReceiverCountryPostalCode = "US*98101\\"
	a.Addenda16.EntryDetailSequenceNumber = seq
	return a
}
