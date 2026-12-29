package engine

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/moov-io/ach"
	"github.com/moov-io/ach/addenda"
)

// Keep the surrounding 80-character payment field intact, including spaces
// and delimiters. Subfields are additional, overlapping source ranges.
func (r *Record) paymentDetails(sec string) {
	if len(r.Fields) < 3 {
		return
	}
	payment := r.Fields[2]
	if err := ach.ValidateAlphanumeric(payment.Raw); err != nil {
		for i, ch := range []rune(payment.Raw) {
			if ach.ValidateAlphanumeric(string(ch)) != nil {
				r.Warning = fmt.Sprintf("Moov does not accept U+%04X at column %d in payment information.", ch, payment.Start+i)
				break
			}
		}
	}
	if sec != "DNE" && sec != "ENR" && strings.HasPrefix(payment.Raw, addenda.TXPPrefix) {
		sec = "TXP"
	}
	if sec != "DNE" && sec != "ENR" && sec != "TXP" {
		return
	}
	text := strings.TrimRight(payment.Raw, " ")
	add := ach.NewAddenda05()
	add.PaymentRelatedInformation = text
	parts := strings.Split(strings.TrimSuffix(text, "\\"), "*")
	var names []string
	var err error
	switch sec {
	case "TXP":
		var txp *addenda.TXP
		txp, err = addenda.ParseTXP(text)
		if err == nil {
			names = make([]string, len(parts))
			copy(names, []string{"", "taxpayerId", "taxType", "taxPeriod"})
			i := 4
			for range txp.TaxAmounts {
				names[i], names[i+1] = "amountType", "taxAmount"
				i += 2
			}
			if txp.TaxpayerVerification != "" {
				for ; i < len(parts); i++ {
					if parts[i] == txp.TaxpayerVerification {
						names[i] = "taxpayerVerification"
						break
					}
				}
			}
		}
	case "DNE":
		_, err = ach.ParseDNEPaymentInformation(add)
		names = []string{"", "dateOfDeath", "", "customerSSN", "", "paymentAmount"}
		if err == nil {
			for i, label := range map[int]string{0: "DATEOFDEATH", 2: "CUSTOMERSSN", 4: "AMOUNT"} {
				if strings.Join(strings.Fields(parts[i]), "") != label {
					err = fmt.Errorf("unexpected DNE label")
				}
			}
		}
	case "ENR":
		_, err = ach.ParseENRPaymentInformation(add)
		names = []string{"transactionCode", "rdfi", "checkDigit", "account", "individualId", "surname", "givenName", "classification"}
		if err == nil && strings.EqualFold(parts[7], "B") {
			names[5], names[6] = "businessName", "businessNameContinued"
		}
	}
	if err != nil || len(parts) != len(names) {
		r.Warning = strings.TrimSpace(r.Warning + " Cannot decode " + sec + " payment information. Showing original text.")
		return
	}
	r.Format = sec
	start := payment.Start
	for i, part := range parts {
		width := utf8.RuneCountInString(part)
		if names[i] != "" && width > 0 {
			r.Details = append(r.Details, Field{names[i], start, start + width - 1, part})
		}
		start += width + 1
	}
}

func entryName(sec, name string) string {
	switch name {
	case "individualId":
		switch sec {
		case "ACK", "ATX":
			return "originalTrace"
		case "ARC", "BOC", "RCK":
			return "checkSerial"
		}
	case "name":
		if sec == "CCD" || sec == "ACK" {
			return "receivingCompany"
		}
	case "discretionaryData":
		if sec == "WEB" || sec == "TEL" {
			return "paymentType"
		}
	}
	return name
}

// Compound corrections can use fixed-width or space-delimited representations.
// Use Moov's interpretation and only expose spans found in the original text.
func (r *Record) corrections(line string) {
	a := ach.NewAddenda98()
	a.Parse(line)
	switch a.ChangeCode {
	case "C03", "C06", "C07":
	default:
		return
	}
	data := a.ParseCorrectedData()
	if data == nil {
		return
	}
	raw := r.Fields[6].Raw
	pos := r.Fields[6].Start
	var details []Field
	fields := []struct{ name, value string }{{"routingNumber", data.RoutingNumber}, {"account", data.AccountNumber}}
	if data.TransactionCode != 0 {
		fields = append(fields, struct{ name, value string }{"transactionCode", fmt.Sprintf("%02d", data.TransactionCode)})
	}
	for _, f := range fields {
		if f.value == "" {
			continue
		}
		offset := strings.Index(raw, f.value)
		if offset < 0 {
			return
		}
		pos += utf8.RuneCountInString(raw[:offset])
		width := utf8.RuneCountInString(f.value)
		details = append(details, Field{f.name, pos, pos + width - 1, f.value})
		raw = raw[offset+len(f.value):]
		pos += width
	}
	if len(details) > 1 {
		r.Details = details
		r.Format = "NOC"
	}
}
