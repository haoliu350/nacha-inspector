package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/moov-io/ach"
)

// The generator emits at most one domestic addenda, or seven IAT
// addenda plus an optional return. Counts include entry records.
func planSize(p Plan) (int, error) {
	total, lines := 0, 2
	for i, b := range p.Batches {
		n := 0
		for _, e := range b.Entries {
			n += e.Repeat
		}
		total += n * b.Repeat
		codes := b.codes()
		for j := range b.Repeat {
			sec := codes[j%len(codes)]
			records := 2
			if sec == "IAT" {
				records = 8
				if b.Kind == "return" {
					records++
				}
			} else if (noAddenda(sec) || sec == "ADV") && b.Kind != "return" {
				records = 1
			}
			if records*n > 999999 {
				return 0, fmt.Errorf("batch %d (%s): use at most %d transactions per batch or increase the batch count and reduce entries per batch", i+1, sec, 999999/records)
			}
			lines += records*n + 2
		}
	}
	if lines > 9_999_990 {
		return 0, errors.New("file exceeds 999,999 ten-record blocks including addenda")
	}
	return total, nil
}

type batchStream struct {
	w       io.Writer
	control ach.FileControl
}

// Round-trip one batch at a time through Moov. Keep the serialized
// batch intact and replace the per-part file envelope with a shared one.
func (s *batchStream) appendBatch(f *ach.File) error {
	if err := f.Create(); err != nil {
		return err
	}
	c := &s.control
	number := c.BatchCount + 1
	if len(f.Batches) > 0 {
		b := f.Batches[0]
		b.GetHeader().BatchNumber = number
		b.GetControl().BatchNumber = number
	} else {
		b := &f.IATBatches[0]
		b.GetHeader().BatchNumber = number
		b.GetControl().BatchNumber = number
	}
	var buf bytes.Buffer
	if err := ach.NewWriter(&buf).Write(f); err != nil {
		return err
	}
	parsed, err := Parse(buf.Bytes())
	if err != nil {
		return fmt.Errorf("output validation: %w", err)
	}
	part := parsed.Control
	start, end := 95, 95*(3+part.EntryAddendaCount)
	if number == 1 {
		start = 0
	}
	if end >= buf.Len() || buf.Bytes()[end] != '9' {
		return errors.New("unexpected Moov record length")
	}
	if _, err = s.w.Write(buf.Bytes()[start:end]); err != nil {
		return err
	}
	c.BatchCount = number
	c.EntryAddendaCount += part.EntryAddendaCount
	c.EntryHash = (c.EntryHash + part.EntryHash) % 10_000_000_000
	c.TotalDebitEntryDollarAmountInFile += part.TotalDebitEntryDollarAmountInFile
	c.TotalCreditEntryDollarAmountInFile += part.TotalCreditEntryDollarAmountInFile
	return nil
}

func (s *batchStream) finish() error {
	c := &s.control
	lines := 2 + c.BatchCount*2 + c.EntryAddendaCount
	c.BlockCount = (lines + 9) / 10
	if err := c.Validate(); err != nil {
		return err
	}
	_, err := io.WriteString(s.w, c.String()+"\n"+strings.Repeat(strings.Repeat("9", 94)+"\n", 10*c.BlockCount-lines))
	return err
}
