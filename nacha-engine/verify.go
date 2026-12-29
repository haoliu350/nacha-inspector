package engine

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Verify serialized fields independently of the Moov object model.
func verify(data []byte, r Rules) error {
	lines := strings.Split(strings.TrimSuffix(string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))), "\n"), "\n")
	blocks := (2*r.Count + 4 + 9) / 10
	if len(lines) != blocks*10 {
		return fmt.Errorf("unexpected record count %d", len(lines))
	}
	for i, s := range lines {
		if len(s) != 94 {
			return fmt.Errorf("record %d width %d", i+1, len(s))
		}
	}
	sec, prefix, base := "PPD", "799R01", 1000000
	if r.Code == "C01" {
		sec, prefix, base = "COR", "798C01", 2000000
	}
	h, b := lines[0], lines[1]
	if h[:3] != "101" || h[4:13] != r.OriginalODFI || h[14:23] != r.OriginalRDFI || b[:4] != "5225" || b[40:50] != r.CompanyID || b[50:53] != sec || b[79:87] != r.OriginalRDFI[:8] {
		return fmt.Errorf("header mismatch")
	}
	for i := 1; i <= r.Count; i++ {
		e, a := lines[2*i], lines[2*i+1]
		trace := fmt.Sprintf("%s%07d", r.OriginalRDFI[:8], base+i)
		if e[:12] != "626"+r.OriginalODFI || e[29:39] != fmt.Sprintf("%010d", r.AmountCents) || e[78:] != "1"+trace || a[:6] != prefix || a[6:21] != fmt.Sprintf("%s%07d", r.OriginalODFI[:8], i) || a[27:35] != r.OriginalRDFI[:8] || a[79:] != trace {
			return fmt.Errorf("entry/addenda mismatch at entry %d", i)
		}
		if r.Code == "C01" && strings.TrimSpace(a[35:64]) != fmt.Sprintf("FIX%010d", i) {
			return fmt.Errorf("wrong correction at entry %d", i)
		}
	}
	id, _ := strconv.Atoi(r.OriginalODFI[:8])
	hash := int64(id) * int64(r.Count) % 10000000000
	totals := fmt.Sprintf("%010d%012d%012d", hash, int64(r.AmountCents)*int64(r.Count), 0)
	k := 2*r.Count + 2
	if lines[k][:44] != fmt.Sprintf("8225%06d", 2*r.Count)+totals || lines[k+1][:55] != fmt.Sprintf("9000001%06d%08d", blocks, 2*r.Count)+totals {
		return fmt.Errorf("control totals mismatch")
	}
	for _, p := range lines[k+2:] {
		if p != strings.Repeat("9", 94) {
			return fmt.Errorf("invalid padding")
		}
	}
	return nil
}
