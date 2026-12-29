package engine

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/moov-io/ach"
)

// The UI and generator share this table. Amounts are in cents.
type transactionOption struct {
	Code  int    `json:"code"`
	Label string `json:"label"`
	Min   int    `json:"min"`
	Max   int    `json:"max"`
}

var adviceLabels = map[int]string{
	ach.CreditForDebitsOriginated:     "Credit for debits originated",
	ach.DebitForCreditsOriginated:     "Debit for credits originated",
	ach.CreditForCreditsReceived:      "Credit for credits received",
	ach.DebitForDebitsReceived:        "Debit for debits received",
	ach.CreditForCreditsRejected:      "Credit for rejected credits",
	ach.DebitForDebitsRejectedBatches: "Debit for rejected debits",
	ach.CreditSummary:                 "Credit summary", ach.DebitSummary: "Debit summary",
}
var accountLabels = map[int]string{2: "Checking", 3: "Savings", 4: "General ledger", 5: "Loan"}
var actionLabels = map[int]string{1: "credit return / NOC", 2: "credit", 3: "credit prenote", 4: "zero-dollar credit remittance", 5: "debit reversal", 6: "debit return / NOC", 7: "debit", 8: "debit prenote", 9: "zero-dollar debit remittance"}

func isCredit(code int) bool {
	if _, ok := adviceLabels[code]; ok {
		return code%2 == 1
	}
	return (&ach.EntryDetail{TransactionCode: code}).CreditOrDebit() == "C"
}

// Apply category constraints before the SEC checks. Some Moov batch
// validators accept a direction without distinguishing forward and reply codes.
func transactionRule(kind, sec string, code int) (transactionOption, bool) {
	opt := transactionOption{Code: code, Min: 1, Max: 9999999999}
	if ach.StandardTransactionCode(code) != nil {
		return opt, false
	}
	if label, adv := adviceLabels[code]; adv || sec == "ADV" {
		opt.Label = label
		return opt, adv && sec == "ADV" && kind == "payment"
	}
	digit := code % 10
	reply := kind == "return" || kind == "noc"
	if reply != (digit == 1 || digit == 6) || code == ach.LoanDebit && kind != "reversal" {
		return opt, false
	}
	opt.Label = accountLabels[code/10] + " " + actionLabels[digit]
	if reply && sec != "MTE" {
		opt.Min = 0
	} // Returned prenotes can be zero.
	if kind == "noc" || digit == 3 || digit == 8 || digit == 4 || digit == 9 {
		opt.Min, opt.Max = 0, 0
	}
	if digit == 4 || digit == 9 {
		if sec != "CCD" && sec != "CTX" && sec != "IAT" && sec != "ACK" && sec != "ATX" {
			return opt, false
		}
	}
	switch sec {
	case "COR":
		return opt, kind == "noc"
	case "ACK", "ATX":
		opt.Min, opt.Max = 0, 0
		if reply {
			return opt, sec == "ATX" && (code == 21 || code == 31)
		}
		return opt, code == 24 || code == 34
	case "DNE", "ENR":
		opt.Min, opt.Max = 0, 0
		if reply {
			return opt, code == 21 || code == 31
		}
		return opt, code == 23 || code == 33
	case "MTE":
		return opt, opt.Max > 0
	case "CIE":
		return opt, isCredit(code) != (kind == "reversal")
	case "ARC", "BOC", "POP", "RCK", "TEL", "TRC", "TRX", "XCK":
		if opt.Max > 0 {
			switch sec {
			case "RCK", "XCK":
				opt.Max = 250000
			case "ARC", "BOC", "POP":
				opt.Max = 2500000
			}
		}
		return opt, isCredit(code) == (kind == "reversal")
	}
	return opt, true
}

func transactionCatalog() map[string]map[string][]transactionOption {
	catalog := map[string]map[string][]transactionOption{}
	for _, kind := range []string{"payment", "reversal", "return", "noc"} {
		catalog[kind] = map[string][]transactionOption{}
		for _, sec := range []string{"ACK", "ADV", "ARC", "ATX", "BOC", "CCD", "CIE", "COR", "CTX", "DNE", "ENR", "IAT", "MTE", "POP", "POS", "PPD", "RCK", "SHR", "TEL", "TRC", "TRX", "WEB", "XCK"} {
			b := BatchPlan{Kind: kind, SEC: sec, Repeat: 1}
			if b.checkCodes() != nil {
				continue
			}
			preferred := b.defaultTransaction("22")
			for code := 10; code <= 99; code++ {
				if opt, ok := transactionRule(kind, sec, code); ok {
					options := catalog[kind][sec]
					if code == preferred {
						options = slices.Insert(options, 0, opt)
					} else {
						options = append(options, opt)
					}
					catalog[kind][sec] = options
				}
			}
		}
	}
	return catalog
}

func GeneratorCodes() map[string]any {
	reasons := ReasonCodes()
	return map[string]any{"fileHeader": generatorHeader, "return": reasons["return"], "noc": reasons["noc"], "transactions": transactionCatalog()}
}

func (b BatchPlan) transaction(r EntryPlan) int {
	if r.TransactionCodes != nil {
		return r.TransactionCodes[b.SEC]
	}
	// Old templates used 22/27 as a direction preference across multiple SECs.
	if b.Kind == "return" || b.Kind == "noc" || r.Code == "22" || r.Code == "27" {
		return b.defaultTransaction(r.Code)
	}
	code, _ := strconv.Atoi(r.Code)
	return code
}

func (b BatchPlan) checkTransactions(r EntryPlan) error {
	codes := b.codes()
	if r.TransactionCodes != nil && len(r.TransactionCodes) != len(codes) {
		return fmt.Errorf("choose a transaction code for each SEC")
	}
	needsAmount := false
	for _, sec := range codes {
		copy := b
		copy.SEC = sec
		if sec == "COR" {
			copy.Kind = "noc"
		}
		code := copy.transaction(r)
		rule, ok := transactionRule(copy.Kind, sec, code)
		if !ok {
			return fmt.Errorf("transaction code %d is unavailable for %s %s", code, sec, copy.Kind)
		}
		if rule.Max == 0 {
			continue
		}
		needsAmount = true
		if v := r.AmountCents; v != nil && (*v < rule.Min || *v > rule.Max) {
			return fmt.Errorf("%s code %d requires $%.2f–$%.2f", sec, code, float64(rule.Min)/100, float64(rule.Max)/100)
		}
	}
	if !needsAmount && r.AmountCents != nil && *r.AmountCents != 0 {
		return fmt.Errorf("selected transaction codes require a zero amount")
	}
	return nil
}
