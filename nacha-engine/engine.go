// Package engine builds and inspects synthetic ACH response files.
package engine

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/moov-io/ach"
)

type Rules struct {
	Code         string `json:"code"`
	Count        int    `json:"count"`
	OriginalODFI string `json:"originalODFI"`
	OriginalRDFI string `json:"originalRDFI"`
	CompanyID    string `json:"companyId"`
	CompanyName  string `json:"companyName"`
	AmountCents  int    `json:"amountCents"`
	Date         string `json:"date"`
}

func (r Rules) check() error {
	if r.Count < 1 || r.Count > 100000 {
		return errors.New("count must be 1–100000")
	}
	switch r.Code {
	case "R01":
		if r.AmountCents < 1 || r.AmountCents > 9999999999 || int64(r.AmountCents)*int64(r.Count) > 999999999999 {
			return errors.New("R01 needs a positive amount fitting the entry and control fields")
		}
	case "C01":
		if r.AmountCents != 0 {
			return errors.New("C01 requires zero amount")
		}
	default:
		return errors.New("supported codes are R01 and C01")
	}
	for role, n := range map[string]string{"originalODFI": r.OriginalODFI, "originalRDFI": r.OriginalRDFI} {
		if err := ach.CheckRoutingNumber(n); err != nil {
			return fmt.Errorf("%s: %w", role, err)
		}
		if n == "000000000" {
			return fmt.Errorf("%s cannot be all zeros", role)
		}
	}
	if !regexp.MustCompile("^[A-Za-z0-9]{10}$").MatchString(r.CompanyID) || !regexp.MustCompile("^[A-Za-z0-9 &.-]{1,16}$").MatchString(r.CompanyName) || strings.TrimSpace(r.CompanyName) != r.CompanyName {
		return errors.New("use a 10-character alphanumeric companyId and a 1–16 character companyName without outer spaces")
	}
	_, err := time.Parse(time.DateOnly, r.Date)
	return err
}

func Generate(r Rules) ([]byte, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	d, _ := time.Parse(time.DateOnly, r.Date)
	h := ach.NewFileHeader()
	// Direct test response: the original receiving bank sends back to the original originator's bank.
	h.ImmediateDestination = r.OriginalODFI
	h.ImmediateOrigin = r.OriginalRDFI
	h.ImmediateDestinationName = "TEST ORIGINAL ODFI"
	h.ImmediateOriginName = "TEST ORIGINAL RDFI"
	h.FileCreationDate = d.Format("060102")
	h.FileCreationTime = "1200"
	h.ReferenceCode = "TESTONLY"
	bh := ach.NewBatchHeader()
	bh.CompanyName = r.CompanyName
	bh.CompanyIdentification = r.CompanyID
	bh.ODFIIdentification = r.OriginalRDFI[:8]
	bh.EffectiveEntryDate = h.FileCreationDate
	bh.ServiceClassCode = ach.DebitsOnly
	var b ach.Batcher
	if r.Code == "R01" {
		bh.StandardEntryClassCode = ach.PPD
		bh.CompanyEntryDescription = "TESTDEBIT"
		b = ach.NewBatchPPD(bh)
	} else {
		h.FileIDModifier = "B"
		bh.StandardEntryClassCode = ach.COR
		bh.CompanyEntryDescription = "CORRECT"
		b = ach.NewBatchCOR(bh)
	}
	for i := 1; i <= r.Count; i++ {
		e := ach.NewEntryDetail()
		e.TransactionCode = ach.CheckingReturnNOCDebit
		e.SetRDFI(r.OriginalODFI)
		e.Amount = r.AmountCents
		e.DFIAccountNumber = fmt.Sprintf("TEST%010d", i)
		e.IdentificationNumber = fmt.Sprintf("ID%07d", i)
		e.IndividualName = fmt.Sprintf("TEST USER %07d", i)
		e.AddendaRecordIndicator = 1
		original := fmt.Sprintf("%s%07d", r.OriginalODFI[:8], i)
		if r.Code == "R01" {
			a := ach.NewAddenda99()
			a.ReturnCode = r.Code
			a.OriginalTrace = original
			a.OriginalDFI = r.OriginalRDFI[:8]
			e.Category = ach.CategoryReturn
			e.Addenda99 = a
		} else {
			a := ach.NewAddenda98()
			a.ChangeCode = r.Code
			a.OriginalTrace = original
			a.OriginalDFI = r.OriginalRDFI[:8]
			a.CorrectedData = fmt.Sprintf("FIX%010d", i)
			e.Category = ach.CategoryNOC
			e.Addenda98 = a
		}
		// SetTraceNumber also fills the attached addenda. Reserve separate sequence ranges.
		base := 1000000
		if r.Code == "C01" {
			base = 2000000
		}
		e.SetTraceNumber(bh.ODFIIdentification, base+i)
		b.AddEntry(e)
	}
	if err := b.Create(); err != nil {
		return nil, fmt.Errorf("batch: %w", err)
	}
	f := ach.NewFile().SetHeader(h)
	f.AddBatch(b)
	if err := f.Create(); err != nil {
		return nil, err
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := ach.NewWriter(&out).Write(f); err != nil {
		return nil, err
	}
	if _, err := Parse(out.Bytes()); err != nil {
		return nil, fmt.Errorf("round trip: %w", err)
	}
	if err := verify(out.Bytes(), r); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func Parse(data []byte) (*ach.File, error) {
	f, err := ach.NewReader(bytes.NewReader(data)).Read()
	if err != nil {
		return nil, err
	}
	return &f, f.Validate()
}
