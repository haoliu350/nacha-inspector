package engine

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/moov-io/ach"
	"github.com/moov-io/base"
)

// Record is a one-based logical record number. Zero means file-wide.
type Finding struct {
	Column  int    `json:"column,omitempty"`
	Record  int    `json:"record"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

type Report struct {
	SourceCount  int       `json:"sourceCount,omitempty"`
	SourceIssues []Finding `json:"sourceIssues,omitempty"`
	Valid        bool      `json:"valid"`
	Recovery     string    `json:"recovery,omitempty"`
	Count        int       `json:"count"`
	Issues       []Finding `json:"issues,omitempty"`
}

const maxFindings = 100

// Diagnose never mutates a parsed file or rebuilds controls. A permissive
// reread only tests readability. It cannot change the original strict result.
func Diagnose(src io.ReadSeeker) (Report, error) {
	report := Report{}
	scan := &sourceCheck{Reader: src, report: &report}
	f, readErr := ach.NewReader(scan).Read()
	err := readErr
	if err == nil {
		err = f.Validate()
	}
	if err == nil {
		report.Valid = true
		return report, nil
	}
	footer := f.Control.LineNumber
	if f.IsADV() {
		footer = f.ADVControl.LineNumber
	}
	var collect func(error)
	collect = func(e error) {
		if list, ok := e.(base.ErrorList); ok {
			for _, item := range list {
				collect(item)
			}
			return
		}
		report.Count++
		if len(report.Issues) < maxFindings {
			report.Issues = append(report.Issues, describe(e, footer))
		}
	}
	collect(err)
	if readErr != nil {
		if _, err := src.Seek(0, io.SeekStart); err != nil {
			return Report{}, err
		}
		reader := ach.NewReader(src)
		reader.SetValidation(&ach.ValidateOpts{SkipAll: true})
		_, err := reader.Read()
		report.Recovery = "relaxed"
		if err != nil {
			report.Recovery = "partial"
		}
	}
	return report, nil
}

// Map Moov field names to the inspector's layout names. Never return
// err.Error() indiscriminately: it can contain the offending account value.
var fieldAliases = map[string]string{
	"DFIAccountNumber": "account", "IndividualName": "name", "IdentificationNumber": "individualId",
	"TraceNumber": "trace", "RDFIIdentification": "rdfi", "ODFIIdentification": "odfi",
	"AddendaRecordIndicator": "addendaIndicator", "StandardEntryClassCode": "sec",
	"CompanyIdentification": "companyId", "CompanyEntryDescription": "description", "ServiceClassCode": "serviceClass",
	"ImmediateOrigin": "origin", "ImmediateDestination": "destination", "FileCreationDate": "date", "FileCreationTime": "time",
	"ImmediateOriginName": "originName", "ImmediateDestinationName": "destinationName", "FileIDModifier": "modifier",
	"TypeCode": "addendaType", "ReturnCode": "reason", "PaymentRelatedInformation": "paymentInformation",
	"TotalDebitEntryDollarAmount": "debit", "TotalCreditEntryDollarAmount": "credit",
	"TotalDebitEntryDollarAmountInFile": "debit", "TotalCreditEntryDollarAmountInFile": "credit",
	"EntryHash": "hash", "OriginatorStatusCode": "status", "EntryDetailSequenceNumber": "entrySequence",
}

func describe(err error, footer int) Finding {
	out := Finding{Message: "Moov rejected this record or its position in the file."}
	var p *base.ParseError
	if errors.As(err, &p) {
		out.Record = p.Line
	}
	var field *ach.FieldError
	var batch *ach.BatchError
	var totals ach.ErrFileCalculatedControlEquality
	var digit ach.ErrValidCheckDigit
	var length ach.RecordWrongLengthErr
	var mismatch ach.ErrBatchCalculatedControlEquality
	var equality ach.ErrBatchHeaderControlEquality
	var unknown ach.ErrUnknownRecordType
	switch {
	case errors.As(err, &field):
		out.Field = field.FieldName
		out.Message = "Invalid field value."
	case errors.As(err, &batch):
		out.Field = batch.FieldName
		out.Message = "Batch validation failed. Check the entries and batch control."
	case errors.As(err, &totals):
		out.Record = footer
		out.Field = totals.Field
		out.Message = "File control differs from the calculated total."
	}
	if name := fieldAliases[out.Field]; name != "" {
		out.Field = name
	} else if out.Field != "" {
		out.Field = strings.ToLower(out.Field[:1]) + out.Field[1:]
	}
	switch {
	case errors.As(err, &digit):
		out.Field = "checkDigit"
		out.Message = "Routing number check digit does not match."
	case errors.As(err, &length):
		out.Message = fmt.Sprintf("Expected 94 characters, found %d.", length.Length)
	case errors.As(err, &unknown):
		out.Message = "Unknown record type."
	case errors.As(err, &mismatch):
		out.Message = "Batch control differs from the calculated total."
	case errors.As(err, &equality):
		out.Message = "Batch header and control do not match."
	case errors.Is(err, ach.ErrConstructor), errors.Is(err, ach.ErrFieldRequired), errors.Is(err, ach.ErrFieldInclusion):
		out.Message = "Required field is missing or has its default value."
	case errors.Is(err, ach.ErrNonAlphanumeric):
		out.Message = "Field contains a character Moov does not accept."
	case errors.Is(err, ach.ErrNonNumeric):
		out.Message = "Expected numeric characters."
	case errors.Is(err, ach.ErrFileHeader):
		out.Message = "Missing or duplicate file header."
	case errors.Is(err, ach.ErrFileControl):
		out.Message = "Missing or duplicate file control."
	case errors.Is(err, ach.ErrFileEntryOutsideBatch):
		out.Message = "Entry outside a recognized batch."
	case errors.Is(err, ach.ErrFileAddendaOutsideEntry):
		out.Message = "Addenda outside a recognized entry."
	case errors.Is(err, ach.ErrFileAddendaOutsideBatch):
		out.Message = "Addenda outside a recognized batch."
	case errors.Is(err, ach.ErrFileBatchControlOutsideBatch):
		out.Message = "Control outside a recognized batch."
	case errors.Is(err, ach.ErrBatchAddendaIndicator):
		out.Message = "Addenda present but indicator is zero."
	case errors.Is(err, ach.ErrBatchAddendaRequired):
		out.Message = "Addenda indicator set but addenda missing."
	case errors.Is(err, ach.ErrSECCode):
		out.Message = "Unrecognized SEC code."
	case errors.Is(err, ach.ErrTransactionCode):
		out.Message = "Unrecognized transaction code."
	case errors.Is(err, ach.ErrBatchAmountZero):
		out.Message = "This batch requires a nonzero amount."
	}
	return out
}

// Check the original characters before Moov can normalize a blank numeric
// field to zero. Follow the reader's 94-rune framing, including packed files.
type sourceCheck struct {
	io.Reader
	report                             *Report
	record, column                     int
	header, entry, adv, nul, badAmount bool
	sec                                [3]byte
}

func (s *sourceCheck) warn(field, message string) {
	s.report.SourceCount++
	if len(s.report.SourceIssues) < maxFindings {
		s.report.SourceIssues = append(s.report.SourceIssues, Finding{Record: s.record, Column: s.column, Field: field, Message: message})
	}
}

func (s *sourceCheck) endLine() {
	if s.column > 0 {
		s.warn("", fmt.Sprintf("Short record ends at column %d of 94.", s.column))
		s.column = 0
	}
}

func (s *sourceCheck) Read(buf []byte) (int, error) {
	n, err := s.Reader.Read(buf)
	for _, c := range buf[:n] {
		if c == '\r' || c == '\n' {
			s.endLine()
			continue
		}
		if !utf8.RuneStart(c) {
			continue
		}
		if s.column == 0 {
			s.record++
			s.entry, s.header, s.nul, s.badAmount = c == '6', c == '5', false, false
			if s.header || c == '1' {
				s.adv = false
			}
		}
		s.column++
		if s.column == 1 {
			switch c {
			case '1', '5', '6', '7', '8', '9':
			default:
				s.warn("", "Unrecognized record type.")
			}
		}
		if s.header && s.column >= 51 && s.column <= 53 {
			s.sec[s.column-51] = c
			if s.column == 53 {
				s.adv = string(s.sec[:]) == "ADV"
			}
		}
		if s.entry && s.column <= 39 && (s.column >= 30 || s.adv && s.column >= 28) && !s.badAmount && (c < '0' || c > '9') {
			s.warn("amount", "Amount must contain digits, including zeros for a zero amount.")
			s.badAmount = true
		}
		if c == 0 && !s.nul {
			s.warn("", "Unexpected NUL character.")
			s.nul = true
		}
		if s.column == 94 {
			s.column = 0
		}
	}
	if err == io.EOF {
		s.endLine()
	}
	return n, err
}
