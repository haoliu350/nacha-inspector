package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/moov-io/ach"
)

// Plan describes synthetic test data. A blank optional field requests a fresh
// value for each expanded batch or transaction.
type Plan struct {
	UseGeneratorHeader bool

	Origin, Destination, OriginName, DestinationName, Date, Modifier string
	Batches                                                          []BatchPlan
}
type BatchPlan struct {
	SettlementDate                                              string
	SECs                                                        []string // In selection order. SEC remains supported for single-code templates.
	Repeat                                                      int
	Kind, SEC, Company, CompanyID, Description, ODFI, Effective string
	Entries                                                     []EntryPlan
}
type EntryPlan struct {
	IndividualID                    string
	TransactionCodes                map[string]int `json:"transactionCodes,omitempty"`
	ChangeCode                      string         // For COR copies of a combined return and NOC rule.
	Repeat                          int
	Code, RDFI, Account, Name, Memo string
	AmountCents                     *int
}

var printable = regexp.MustCompile("^[ -~]*$")
var companyID = regexp.MustCompile("^[a-zA-Z0-9]{9,10}$")
var modifier = regexp.MustCompile("^[A-Z0-9]$")

// Keep explicit CLI headers available for existing test plans.
var generatorHeader = map[string]string{
	"origin": "691000134", "originName": "ASF APPLICATION SUPERVI",
	"destination": "065000090", "destinationName": "CAPITAL ONE, NATIONAL A", "modifier": "A",
}

func fullRouting(s string) string {
	if len(s) == 8 {
		if digit := ach.CalculateCheckDigit(s); digit >= 0 {
			return s + fmt.Sprint(digit)
		}
	}
	return s
}

func routing(s string) bool {
	return len(s) == 9 && s != "000000000" && ach.CheckRoutingNumber(s) == nil
}
func fits(s string, n int) bool {
	return len(s) <= n && strings.TrimSpace(s) == s && printable.MatchString(s)
}
func fallback(s, def string) string {
	if s != "" {
		return s
	}
	return def
}

func (b BatchPlan) codes() []string {
	if len(b.SECs) > 0 {
		return b.SECs
	}
	return []string{b.SEC}
}

func terminalSEC(sec string) bool {
	return sec == "POS" || sec == "MTE" || sec == "SHR"
}

func (b BatchPlan) checkCodes() error {
	codes := b.codes()
	if b.SEC != "" && len(b.SECs) > 0 {
		return errors.New("specify sec or secs, not both")
	}
	if b.Repeat < len(codes) {
		return errors.New("batch count must cover every selected SEC code")
	}
	for j, code := range codes {
		if slices.Contains(codes[:j], code) {
			return errors.New("duplicate SEC code")
		}
		if b.Kind == "reversal" {
			if code == "ENR" {
				return errors.New("ENR requires AUTOENROLL and cannot use REVERSAL")
			}
			if payment05(code) || terminalSEC(code) || noAddenda(code) || code == "IAT" {
				continue
			}
		}
		switch code {
		case "PPD", "CCD", "CTX", "ARC", "ATX", "BOC", "CIE", "DNE", "ENR", "IAT", "POP", "RCK", "TEL", "TRC", "TRX", "WEB", "XCK", "POS", "MTE", "SHR":
			if b.Kind == "payment" || b.Kind == "return" {
				continue
			}
		case "ADV", "ACK":
			if b.Kind == "payment" {
				continue
			}
		case "COR":
			if b.Kind == "noc" || (b.Kind == "return" && len(codes) > 1) {
				continue
			}
		}
		return errors.New("incompatible SEC code")
	}
	return nil
}

func (p Plan) check() error {
	if !routing(p.Origin) || !routing(p.Destination) {
		return errors.New("use valid nine-digit origin and destination routing numbers")
	}
	if !fits(p.OriginName, 23) || !fits(p.DestinationName, 23) || !modifier.MatchString(p.Modifier) {
		return errors.New("check file names and file ID modifier")
	}
	if _, err := time.Parse(time.DateOnly, p.Date); err != nil {
		return errors.New("choose a creation date")
	}
	if len(p.Batches) == 0 {
		return errors.New("add at least one batch")
	}
	batches, total := 0, 0
	for i, b := range p.Batches {
		fail := func(s string) error { return fmt.Errorf("batch %d: %s", i+1, s) }
		if b.Repeat < 1 || b.Repeat > 5000-batches {
			return fail("use 1–5,000 batches per file")
		}
		batches += b.Repeat
		if err := b.checkCodes(); err != nil {
			return fail(err.Error())
		}
		codes := b.codes()
		if slices.Contains(codes, "ADV") && (len(p.Batches) != 1 || len(codes) != 1) {
			return fail("ADV needs a separate accounting advice file")
		}
		has05 := slices.ContainsFunc(codes, payment05) && (b.Kind == "payment" || b.Kind == "reversal")
		mixed := b.Kind == "return" && slices.Contains(codes, "COR")
		if b.ODFI != "" && !routing(fullRouting(b.ODFI)) {
			return fail("invalid ODFI routing number")
		}
		if _, err := time.Parse(time.DateOnly, fallback(b.Effective, p.Date)); err != nil {
			return fail("invalid effective date")
		}
		if _, err := time.Parse(time.DateOnly, fallback(b.SettlementDate, p.Date)); err != nil {
			return fail("invalid settlement date")
		}
		if !fits(b.Company, 16) || b.CompanyID != "" && !companyID.MatchString(b.CompanyID) || (b.Kind != "reversal" && !fits(b.Description, 10)) {
			return fail("check company name, 9–10 character company ID and description")
		}
		if len(b.Entries) == 0 {
			return fail("add a transaction")
		}
		for j, e := range b.Entries {
			bad := func(s string) error { return fail(fmt.Sprintf("transaction %d: %s", j+1, s)) }
			if e.Repeat < 1 || e.Repeat > (2_000_000-total)/b.Repeat {
				return bad("use 1–2,000,000 total transactions per file")
			}
			total += b.Repeat * e.Repeat
			if codes[0] == "ADV" && total > 9999 {
				return bad("ADV sequence numbers support 9,999 entries per file")
			}
			if e.RDFI != "" && !routing(fullRouting(e.RDFI)) {
				return bad("invalid RDFI routing number")
			}
			width := 22
			if slices.Contains(codes, "CTX") || slices.Contains(codes, "ATX") || slices.Contains(codes, "TRX") {
				width = 16
			}
			if slices.Contains(codes, "MTE") || slices.Contains(codes, "CIE") {
				width = 15
			}
			if slices.Contains(codes, "ADV") && len(e.Account) > 15 {
				return bad("ADV account must fit 15 characters")
			}
			idWidth := 15
			if !slices.ContainsFunc(codes, func(c string) bool { return c != "CIE" && c != "MTE" }) {
				idWidth = 22
			}
			if !fits(e.IndividualID, idWidth) || !fits(e.Account, 17) || !fits(e.Name, width) || !fits(e.Memo, 80) {
				return bad("check field widths, outer spaces and ASCII characters")
			}
			if !has05 && e.Memo != "" {
				return bad("payment information requires Addenda 05")
			}
			if mixed && ach.LookupChangeCode(e.ChangeCode) == nil {
				return bad("choose a change code for COR batches")
			}
			switch b.Kind {
			case "return":
				reason := ach.LookupReturnCode(e.Code)
				if reason == nil || reason.Code != e.Code {
					return bad("unknown Moov return code")
				}
				category := returnCategory(e.Code)
				if category != returnCategory(b.Entries[0].Code) {
					return bad("put regular, dishonored and contested returns in separate batches")
				}
				if category != ach.CategoryReturn && slices.Contains(codes, "IAT") {
					return bad("IAT cannot carry dishonored or contested returns")
				}
			case "payment", "reversal":
			// Forward transaction codes are checked per SEC below.
			case "noc":
				change := ach.LookupChangeCode(e.Code)
				if change == nil || change.Code != e.Code {
					return bad("unknown Moov change code")
				}
				if e.AmountCents != nil && *e.AmountCents != 0 {
					return bad("NOC amount must be zero")
				}
			default:
				return bad("unsupported transaction code")
			}
			if err := b.checkTransactions(e); err != nil {
				return bad(err.Error())
			}
		}
	}
	return nil
}

func Build(p Plan) ([]byte, error) {
	var buf bytes.Buffer
	if err := WritePlan(&buf, p); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WritePlan streams large plans. Callers must discard partial output on error.
func WritePlan(w io.Writer, p Plan) error {
	now := time.Now()
	if p.UseGeneratorHeader {
		p.Origin, p.OriginName = generatorHeader["origin"], generatorHeader["originName"]
		p.Destination, p.DestinationName = generatorHeader["destination"], generatorHeader["destinationName"]
		p.Date, p.Modifier = now.Format(time.DateOnly), generatorHeader["modifier"]
	}
	if err := p.check(); err != nil {
		return err
	}
	d, _ := time.Parse(time.DateOnly, p.Date)
	h := ach.NewFileHeader()
	h.ImmediateOrigin, h.ImmediateDestination = p.Origin, p.Destination
	h.ImmediateOriginName, h.ImmediateDestinationName = p.OriginName, p.DestinationName
	h.FileCreationDate, h.FileCreationTime, h.FileIDModifier = d.Format("060102"), now.Format("1504"), p.Modifier
	h.ReferenceCode = "TESTONLY"
	f := ach.NewFile().SetHeader(h)
	size, err := planSize(p)
	if err != nil {
		return err
	}
	large := size > 100_000
	stream := batchStream{w: w, control: ach.NewFileControl()}
	seq := 0
	var credit, debit int64
	// Match Moov's domestic-before-IAT order even across streamed batches.
	for _, internationalPass := range []bool{false, true} {
		for i, template := range p.Batches {
			codes := template.codes()
			// Every copy gets exactly one SEC. Repeat counts describe total batches.
			for copyIndex := range template.Repeat {
				b := template
				b.SEC = codes[copyIndex%len(codes)]
				if (b.SEC == "IAT") != internationalPass {
					continue
				}
				if b.SEC == "COR" {
					b.Kind = "noc"
				}
				bh := ach.NewBatchHeader()
				bh.CompanyName = fallback(b.Company, fmt.Sprintf("TEST CO %07d", rand.IntN(10000000)))
				bh.CompanyIdentification = fallback(b.CompanyID, fmt.Sprintf("T%09d", rand.IntN(1000000000)))
				bh.ODFIIdentification = fallback(b.ODFI, p.Origin)[:8]
				bh.StandardEntryClassCode = b.SEC
				bh.CompanyEntryDescription = b.description()
				if b.SEC == "DNE" {
					bh.OriginatorStatusCode = 2
				}
				effective, _ := time.Parse(time.DateOnly, fallback(b.Effective, p.Date))
				bh.EffectiveEntryDate = effective.Format("060102")
				if b.SettlementDate != "" || p.UseGeneratorHeader {
					settlement, _ := time.Parse(time.DateOnly, fallback(b.SettlementDate, p.Date))
					bh.SettlementDate = settlement.Format("002")
				}
				bh.ServiceClassCode = b.serviceClass()
				var batch ach.Batcher
				var iat ach.IATBatch
				var adv *ach.BatchADV
				switch b.SEC {
				case "IAT":
					iat = international(bh)
				case "ADV":
					bh.ServiceClassCode = ach.AutomatedAccountingAdvices
					bh.OriginatorStatusCode = 0
					adv = ach.NewBatchADV(bh)
					batch = adv
				default:
					var err error
					batch, err = ach.NewBatch(bh)
					if err != nil {
						return err
					}
				}
				for _, rule := range b.Entries {
					if b.Kind == "noc" && template.Kind == "return" {
						rule.Code = rule.ChangeCode
						rule.AmountCents = nil
					}
					for range rule.Repeat {
						seq++
						e := rule.expand(b, bh.ODFIIdentification, p.Destination, seq, d)
						if isCredit(e.TransactionCode) {
							credit += int64(e.Amount)
						} else {
							debit += int64(e.Amount)
						}
						if credit > 999999999999 || debit > 999999999999 {
							return errors.New("credit or debit total exceeds 12 digits in cents")
						}
						switch b.SEC {
						case "IAT":
							iat.AddEntry(internationalEntry(e, bh, fullRouting(fallback(b.ODFI, p.Origin)), fullRouting(fallback(rule.RDFI, p.Destination)), 1000000+seq))
						case "ADV":
							adv.AddADVEntry(advice(e, bh, d, seq))
						default:
							batch.AddEntry(e)
						}
					}
				}
				if b.SEC == "IAT" {
					if err := iat.Create(); err != nil {
						return fmt.Errorf("batch %d: %w", i+1, err)
					}
					f.AddIATBatch(iat)
				} else {
					if err := batch.Create(); err != nil {
						return fmt.Errorf("batch %d: %w", i+1, err)
					}
					f.AddBatch(batch)
				}
				if large {
					if err := stream.appendBatch(f); err != nil {
						return fmt.Errorf("batch %d: %w", stream.control.BatchCount+1, err)
					}
					f = ach.NewFile().SetHeader(h)
				}
			}
		}
	}
	if large {
		return stream.finish()
	}
	if err := f.Create(); err != nil {
		return err
	}
	if err := f.Validate(); err != nil {
		return err
	}
	var out bytes.Buffer
	if err := ach.NewWriter(&out).Write(f); err != nil {
		return err
	}
	if _, err := Parse(out.Bytes()); err != nil {
		return fmt.Errorf("output validation: %w", err)
	}
	_, err = w.Write(out.Bytes())
	return err
}

func (r EntryPlan) expand(b BatchPlan, odfi, destination string, i int, date time.Time) *ach.EntryDetail {
	e := ach.NewEntryDetail()
	rdfi := fullRouting(fallback(r.RDFI, destination))
	e.SetRDFI(rdfi)
	e.DFIAccountNumber = fallback(r.Account, fmt.Sprintf("TEST%09d", rand.IntN(1000000000)))
	e.IdentificationNumber = fallback(r.IndividualID, fmt.Sprintf("ID%010d", rand.Int64N(10000000000)))
	name := fallback(r.Name, fmt.Sprintf("TEST %09d", rand.IntN(1000000000)))
	if b.SEC == "CTX" || b.SEC == "TRX" || b.SEC == "ATX" {
		e.SetCATXAddendaRecords(1)
		e.SetCATXReceivingCompany(name)
	} else {
		e.IndividualName = name
	}
	if r.AmountCents != nil {
		e.Amount = *r.AmountCents
	} else if b.Kind != "noc" {
		e.Amount = 1 + rand.IntN(500)
	}
	e.AddendaRecordIndicator = 1
	e.TransactionCode = b.transaction(r)
	if rule, _ := transactionRule(b.Kind, b.SEC, e.TransactionCode); rule.Max == 0 {
		e.Amount = 0
	}
	original := fmt.Sprintf("%s%07d", rdfi[:8], i)
	if b.SEC == "SHR" || b.SEC == "POS" {
		e.DiscretionaryData = "01"
	}
	if b.SEC == "SHR" {
		e.SetSHRCardExpirationDate("1240")
		e.SetSHRDocumentReferenceNumber(fmt.Sprintf("%011d", i))
		e.SetSHRIndividualCardAccountNumber(fmt.Sprintf("TEST%015d", i))
	}
	specialEntry(e, b, original, i)
	switch b.Kind {
	case "payment", "reversal":
		if noAddenda(b.SEC) || b.SEC == "ADV" || b.SEC == "IAT" {
			e.AddendaRecordIndicator = 0
			break
		}
		if terminalSEC(b.SEC) {
			a := ach.NewAddenda02()
			a.TerminalIdentificationCode = fmt.Sprintf("%06d", 1+rand.IntN(999999))
			a.TransactionSerialNumber = fmt.Sprintf("%06d", i%1_000_000)
			a.TransactionDate = date.Format("0102")
			a.TerminalLocation = "100 TEST STREET"
			a.TerminalCity = "SEATTLE"
			a.TerminalState = "WA"
			e.Addenda02 = a
			break
		}
		a := ach.NewAddenda05()
		a.PaymentRelatedInformation = fallback(r.Memo, fmt.Sprintf("TEST PAYMENT %09d", rand.IntN(1000000000)))
		switch b.SEC {
		case "DNE":
			a.PaymentRelatedInformation = "DATE OF DEATH*" + date.Format("010206") + "*CUSTOMER SSN*000000000*AMOUNT*123.45\\"
		case "ENR":
			a.PaymentRelatedInformation = "22*" + rdfi[:8] + "*" + rdfi[8:] + "*" + e.DFIAccountNumber + "*000000000*TEST*USER*1\\"
		}
		e.AddAddenda05(a)
	case "return":
		attachReturn(e, r.Code, original, odfi, date)
	case "noc":
		attachChange(e, r.Code, original, odfi)
	}
	e.SetTraceNumber(odfi, 1000000+i)
	return e
}
