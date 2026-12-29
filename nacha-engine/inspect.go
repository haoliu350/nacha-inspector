package engine

import (
	"strings"
	"unicode/utf16"

	"github.com/moov-io/ach"
)

// Columns are one-based and inclusive within the logical record.
type Field struct {
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Raw   string `json:"raw"`
}
type Record struct {
	Reason  string  `json:"reason,omitempty"`
	Format  string  `json:"format,omitempty"`
	Details []Field `json:"details,omitempty"`
	Warning string  `json:"warning,omitempty"`
	Line    int     `json:"line"`
	Column  int     `json:"column"`
	Kind    string  `json:"kind"`
	Layout  string  `json:"layout"`
	Fields  []Field `json:"fields"`
}
type fieldEnd struct {
	name string
	end  int
}

var layouts = map[string][]fieldEnd{
	"iatReturn": {{"recordType", 1}, {"addendaType", 3}, {"reason", 6}, {"originalTrace", 21}, {"dateOfDeath", 27}, {"originalDFI", 35}, {"originalAmount", 45}, {"information", 79}, {"trace", 94}},
	"popEntry":  {{"recordType", 1}, {"transactionCode", 3}, {"rdfi", 11}, {"checkDigit", 12}, {"account", 29}, {"amount", 39}, {"checkSerial", 48}, {"terminalCity", 52}, {"terminalState", 54}, {"name", 76}, {"discretionaryData", 78}, {"addendaIndicator", 79}, {"trace", 94}},
	"shrEntry":  {{"recordType", 1}, {"transactionCode", 3}, {"rdfi", 11}, {"checkDigit", 12}, {"account", 29}, {"amount", 39}, {"cardExpiration", 43}, {"documentReference", 54}, {"cardAccount", 76}, {"discretionaryData", 78}, {"addendaIndicator", 79}, {"trace", 94}},
	"trcEntry":  {{"recordType", 1}, {"transactionCode", 3}, {"rdfi", 11}, {"checkDigit", 12}, {"account", 29}, {"amount", 39}, {"individualId", 54}, {"processControl", 60}, {"itemResearchNumber", 76}, {"itemTypeIndicator", 78}, {"addendaIndicator", 79}, {"trace", 94}},
	"fileHeader": {
		{"recordType", 1},
		{"priority", 3},
		{"destination", 13},
		{"origin", 23},
		{"date", 29},
		{"time", 33},
		{"modifier", 34},
		{"recordSize", 37},
		{"blockingFactor", 39},
		{"format", 40},
		{"destinationName", 63},
		{"originName", 86},
		{"reference", 94},
	},
	"batchHeader": {
		{"recordType", 1},
		{"serviceClass", 4},
		{"companyName", 20},
		{"discretionaryData", 40},
		{"companyId", 50},
		{"sec", 53},
		{"description", 63},
		{"descriptiveDate", 69},
		{"effectiveDate", 75},
		{"settlementDate", 78},
		{"status", 79},
		{"odfi", 87},
		{"batchNumber", 94},
	},
	"entry": {
		{"recordType", 1},
		{"transactionCode", 3},
		{"rdfi", 11},
		{"checkDigit", 12},
		{"account", 29},
		{"amount", 39},
		{"individualId", 54},
		{"name", 76},
		{"discretionaryData", 78},
		{"addendaIndicator", 79},
		{"trace", 94},
	},
	"return": {
		{"recordType", 1},
		{"addendaType", 3},
		{"reason", 6},
		{"originalTrace", 21},
		{"dateOfDeath", 27},
		{"originalDFI", 35},
		{"information", 79},
		{"trace", 94},
	},
	"noc": {
		{"recordType", 1},
		{"addendaType", 3},
		{"changeCode", 6},
		{"originalTrace", 21},
		{"reserved", 27},
		{"originalDFI", 35},
		{"correctedData", 64},
		{"reserved", 79},
		{"trace", 94},
	},
	"batchControl": {
		{"recordType", 1},
		{"serviceClass", 4},
		{"entryAddendaCount", 10},
		{"hash", 20},
		{"debit", 32},
		{"credit", 44},
		{"companyId", 54},
		{"authentication", 73},
		{"reserved", 79},
		{"odfi", 87},
		{"batchNumber", 94},
	},
	"fileControl": {
		{"recordType", 1},
		{"batchCount", 7},
		{"blockCount", 13},
		{"entryAddendaCount", 21},
		{"hash", 31},
		{"debit", 43},
		{"credit", 55},
		{"reserved", 94},
	},
	"padding": {
		{"padding", 94},
	},
	"addenda05": {
		{"recordType", 1},
		{"addendaType", 3},
		{"paymentInformation", 83},
		{"sequenceNumber", 87},
		{"entrySequence", 94},
	},
	"cieEntry": {
		{"recordType", 1},
		{"transactionCode", 3},
		{"rdfi", 11},
		{"checkDigit", 12},
		{"account", 29},
		{"amount", 39},
		{"name", 54},
		{"individualId", 76},
		{"discretionaryData", 78},
		{"addendaIndicator", 79},
		{"trace", 94},
	},
	"ctxEntry": {
		{"recordType", 1},
		{"transactionCode", 3},
		{"rdfi", 11},
		{"checkDigit", 12},
		{"account", 29},
		{"amount", 39},
		{"individualId", 54},
		{"addendaCount", 58},
		{"receivingCompany", 74},
		{"reserved", 76},
		{"discretionaryData", 78},
		{"addendaIndicator", 79},
		{"trace", 94},
	},
	"advEntry": {
		{"recordType", 1},
		{"transactionCode", 3},
		{"rdfi", 11},
		{"checkDigit", 12},
		{"account", 27},
		{"amount", 39},
		{"adviceRouting", 48},
		{"fileId", 53},
		{"operatorData", 54},
		{"name", 76},
		{"discretionaryData", 78},
		{"addendaIndicator", 79},
		{"operatorRouting", 87},
		{"julianDay", 90},
		{"sequenceNumber", 94},
	},
	"advFileControl": {
		{"recordType", 1},
		{"batchCount", 7},
		{"blockCount", 13},
		{"entryAddendaCount", 21},
		{"hash", 31},
		{"debit", 51},
		{"credit", 71},
		{"reserved", 94},
	},
	"genericAddenda": {
		{"recordType", 1},
		{"addendaType", 3},
		{"information", 94},
	},
	"iatNoc": {
		{"recordType", 1},
		{"addendaType", 3},
		{"changeCode", 6},
		{"originalTrace", 21},
		{"reserved", 27},
		{"originalDFI", 35},
		{"correctedData", 70},
		{"reserved", 79},
		{"trace", 94},
	},
	"iatBatchHeader": {
		{"recordType", 1},
		{"serviceClass", 4},
		{"iatIndicator", 20},
		{"foreignExchangeIndicator", 22},
		{"foreignExchangeReferenceIndicator", 23},
		{"foreignExchangeReference", 38},
		{"isoDestinationCountryCode", 40},
		{"originatorIdentification", 50},
		{"sec", 53},
		{"description", 63},
		{"isoOriginatingCurrencyCode", 66},
		{"isoDestinationCurrencyCode", 69},
		{"effectiveEntryDate", 75},
		{"settlementDate", 78},
		{"status", 79},
		{"odfi", 87},
		{"batchNumber", 94},
	},
	"iatEntry": {
		{"recordType", 1},
		{"transactionCode", 3},
		{"rdfi", 11},
		{"checkDigit", 12},
		{"addendaRecords", 16},
		{"reserved", 29},
		{"amount", 39},
		{"account", 74},
		{"reserved", 76},
		{"ofacScreening", 77},
		{"secondaryOfacScreeningIndicator", 78},
		{"addendaIndicator", 79},
		{"trace", 94},
	},
	"advBatchControl": {
		{"recordType", 1},
		{"serviceClass", 4},
		{"entryAddendaCount", 10},
		{"hash", 20},
		{"debit", 40},
		{"credit", 60},
		{"operatorData", 79},
		{"odfi", 87},
		{"batchNumber", 94},
	},
	"refused": {
		{"recordType", 1},
		{"addendaType", 3},
		{"refusedChangeCode", 6},
		{"originalTrace", 21},
		{"reserved", 27},
		{"originalDFI", 35},
		{"correctedData", 64},
		{"changeCode", 67},
		{"traceSequenceNumber", 74},
		{"reserved", 79},
		{"trace", 94},
	},
	"dishonored": {
		{"recordType", 1},
		{"addendaType", 3},
		{"dishonoredReturnReasonCode", 6},
		{"originalEntryTraceNumber", 21},
		{"reserved", 27},
		{"originalReceivingDFIIdentification", 35},
		{"reserved", 38},
		{"returnTraceNumber", 53},
		{"returnSettlementDate", 56},
		{"returnReasonCode", 58},
		{"addendaInformation", 79},
		{"trace", 94},
	},
	"contested": {
		{"recordType", 1},
		{"addendaType", 3},
		{"contestedReturnCode", 6},
		{"originalEntryTraceNumber", 21},
		{"dateOriginalEntryReturned", 27},
		{"originalReceivingDFIIdentification", 35},
		{"originalSettlementDate", 38},
		{"returnTraceNumber", 53},
		{"returnSettlementDate", 56},
		{"returnReasonCode", 58},
		{"dishonoredReturnTraceNumber", 73},
		{"dishonoredReturnSettlementDate", 76},
		{"dishonoredReturnReasonCode", 78},
		{"reserved", 79},
		{"trace", 94},
	},
	"addenda02": {
		{"recordType", 1},
		{"addendaType", 3},
		{"referenceOne", 10},
		{"referenceTwo", 13},
		{"terminalIdentificationCode", 19},
		{"transactionSerialNumber", 25},
		{"transactionDate", 29},
		{"authorizationCodeOrExpireDate", 35},
		{"terminalLocation", 62},
		{"terminalCity", 77},
		{"terminalState", 79},
		{"trace", 94},
	},
	"addenda10": {
		{"recordType", 1},
		{"addendaType", 3},
		{"transactionTypeCode", 6},
		{"foreignPaymentAmount", 24},
		{"foreignTraceNumber", 46},
		{"name", 81},
		{"reserved", 87},
		{"entrySequence", 94},
	},
	"addenda11": {
		{"recordType", 1},
		{"addendaType", 3},
		{"originatorName", 38},
		{"originatorStreetAddress", 73},
		{"reserved", 87},
		{"entrySequence", 94},
	},
	"addenda12": {
		{"recordType", 1},
		{"addendaType", 3},
		{"originatorCityStateProvince", 38},
		{"originatorCountryPostalCode", 73},
		{"originatorDateOfBirth", 83},
		{"reserved", 87},
		{"entrySequence", 94},
	},
	"addenda13": {
		{"recordType", 1},
		{"addendaType", 3},
		{"odfiName", 38},
		{"odfiIdNumberQualifier", 40},
		{"odfi", 74},
		{"odfiBranchCountryCode", 77},
		{"reserved", 87},
		{"entrySequence", 94},
	},
	"addenda14": {
		{"recordType", 1},
		{"addendaType", 3},
		{"rdfiName", 38},
		{"rdfiIdNumberQualifier", 40},
		{"rdfi", 74},
		{"rdfiBranchCountryCode", 77},
		{"reserved", 87},
		{"entrySequence", 94},
	},
	"addenda15": {
		{"recordType", 1},
		{"addendaType", 3},
		{"receiverIdNumber", 18},
		{"receiverStreetAddress", 53},
		{"reserved", 87},
		{"entrySequence", 94},
	},
	"addenda16": {
		{"recordType", 1},
		{"addendaType", 3},
		{"receiverCityStateProvince", 38},
		{"receiverCountryPostalCode", 73},
		{"receiverDateOfBirth", 83},
		{"reserved", 87},
		{"entrySequence", 94},
	},
	"addenda17": {
		{"recordType", 1},
		{"addendaType", 3},
		{"paymentRelatedInformation", 83},
		{"sequenceNumber", 87},
		{"entrySequence", 94},
	},
	"addenda18": {
		{"recordType", 1},
		{"addendaType", 3},
		{"foreignCorrespondentBankName", 38},
		{"foreignCorrespondentBankIdNumberQualifier", 40},
		{"foreignCorrespondentBankIdNumber", 74},
		{"foreignCorrespondentBankBranchCountryCode", 77},
		{"reserved", 83},
		{"sequenceNumber", 87},
		{"entrySequence", 94},
	},
}

// Positions uses record-relative character positions and physical UTF-16 columns for VS Code.
func Positions(data []byte) []Record {
	var records []Record
	sec := ""
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		rest := []rune(line)
		for column := 1; len(rest) > 0; {
			// Match Moov even if the final packed record is incomplete.
			n := min(len(rest), 94)
			s := rest[:n]
			rest = rest[n:]
			if s[0] == '1' || s[0] == '5' {
				sec = ""
			}
			if s[0] == '5' && n >= 53 {
				sec = string(s[50:53])
			}
			kind, key := layout(s, sec)
			rec := Record{Line: i + 1, Column: column, Kind: kind, Layout: key}
			start := 0
			for _, f := range layouts[key] {
				if start >= n {
					break
				}
				end := min(n, f.end)
				name := f.name
				if kind == "entry" {
					name = entryName(sec, name)
				}
				rec.Fields = append(rec.Fields, Field{name, start + 1, end, string(s[start:end])})
				start = end
			}
			if start < n {
				name := "overflow"
				if start == 0 {
					name = "raw"
				}
				rec.Fields = append(rec.Fields, Field{name, start + 1, n, string(s[start:])})
			}
			if kind == "addenda" && n >= 6 {
				switch string(s[1:3]) {
				case "05":
					rec.paymentDetails(sec)
				case "98":
					if c := ach.LookupChangeCode(string(s[3:6])); c != nil {
						rec.Reason = c.Reason
					}
					if n == 94 && key != "refused" {
						rec.corrections(string(s))
					}
				case "99":
					if c := ach.LookupReturnCode(string(s[3:6])); c != nil {
						rec.Reason = c.Reason
					}
				}
			}
			records = append(records, rec)
			for _, r := range s {
				column += utf16.RuneLen(r)
			}
		}
	}
	return records
}

func layout(s []rune, sec string) (string, string) {
	switch s[0] {
	case '1':
		return "fileHeader", "fileHeader"
	case '5':
		if sec == "IAT" {
			return "batchHeader", "iatBatchHeader"
		}
		return "batchHeader", "batchHeader"
	case '6':
		switch sec {
		case "IAT":
			return "entry", "iatEntry"
		case "ADV":
			return "entry", "advEntry"
		case "CIE", "MTE":
			return "entry", "cieEntry"
		case "POP":
			return "entry", "popEntry"
		case "TRC":
			return "entry", "trcEntry"
		case "SHR":
			return "entry", "shrEntry"
		case "CTX", "ATX", "TRX":
			if len(s) >= 76 && strings.TrimSpace(string(s[54:76])) == "OFFSET" {
				return "entry", "entry"
			}
			return "entry", "ctxEntry"
		}
		return "entry", "entry"
	case '7':
		if len(s) >= 3 {
			typ := string(s[1:3])
			code := string(s[3:min(len(s), 6)])
			switch typ {
			case "98":
				if ach.IsRefusedChangeCode(code) {
					return "addenda", "refused"
				}
				if sec == "IAT" {
					return "addenda", "iatNoc"
				}
				return "addenda", "noc"
			case "99":
				if ach.IsDishonoredReturnCode(code) {
					return "addenda", "dishonored"
				}
				if ach.IsContestedReturnCode(code) {
					return "addenda", "contested"
				}
				if sec == "IAT" {
					return "addenda", "iatReturn"
				}
				return "addenda", "return"
			}
			if _, ok := layouts["addenda"+typ]; ok {
				return "addenda", "addenda" + typ
			}
		}
		return "addenda", "genericAddenda"
	case '8':
		if sec == "ADV" {
			return "batchControl", "advBatchControl"
		}
		return "batchControl", "batchControl"
	case '9':
		if string(s) == strings.Repeat("9", 94) {
			return "padding", "padding"
		}
		if sec == "ADV" {
			return "fileControl", "advFileControl"
		}
		return "fileControl", "fileControl"
	}
	return "raw", "raw"
}
