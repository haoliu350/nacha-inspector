// Run from nacha-engine. Builds a synthetic load fixture from Moov's example layouts.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"github.com/moov-io/ach"
	"os"
	"strconv"
	"strings"
	"time"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func read(name string) []string {
	b, e := os.ReadFile(name)
	check(e)
	return strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n")
}
func num(s string) int                         { v, e := strconv.Atoi(s); check(e); return v }
func put(s string, start int, t string) string { return s[:start] + t + s[start+len(t):] }

type totals struct{ count, hash, debit, credit int }

func (v totals) fields() string {
	return fmt.Sprintf("%010d%012d%012d", v.hash%10000000000, v.debit, v.credit)
}
func (v totals) footer(batches, lines int) string {
	return fmt.Sprintf("9%06d%06d%08d%s%39s\n", batches, (lines+10)/10, v.count, v.fields(), "")
}

const examples = "../ach/examples/testdata/"

var header = read("samples/100-returns.ach")[0]
var inbound = []string{"ppd-debit", "ccd-debit", "ctx-debit", "atx-read", "ack-read", "cie-credit", "dne-read", "enr-read", "web-credit", "trx-debit", "mte-read", "pos-debit", "shr-debit", "ppd-credit", "ccd-debit"}
var replies = []string{"arc-debit", "boc-debit", "pop-debit", "rck-debit", "tel-debit", "trc-debit", "xck-debit", "ctx-debit", "ppd-debit", "ccd-debit", "web-credit", "ppd-debit"}

func main() {
	start := time.Now()
	scale := 10000
	if len(os.Args) > 1 && os.Args[1] == "smoke" {
		scale = 3
	}
	target := "../load-test/inbound-2m.ach"
	if scale == 3 {
		target = "../load-test/smoke.ach"
	}
	tmp, err := os.CreateTemp("../load-test", "generating-*")
	check(err)
	defer os.Remove(tmp.Name())
	w := bufio.NewWriterSize(tmp, 1<<20)
	write := func(s string) { _, e := w.WriteString(s); check(e) }
	write(header + "\n")
	lines, id, batches := 1, 0, 0
	var total totals
	batch := func(name, kind string, n int, reverse bool) {
		batches++
		source := examples + name + ".ach"
		if kind == "iat" {
			source = "../ach/test/testdata/iat-addenda99.ach"
		}
		if kind == "noc" {
			source = "samples/100-nocs.ach"
		}
		t := read(source)
		h, e := t[1], t[2]
		sec := h[50:53]
		h = put(h, 87, fmt.Sprintf("%07d", batches))
		if kind != "iat" {
			h = put(h, 4, "LOAD TEST ONLY  ")
		}
		if reverse {
			h = put(h, 53, "REVERSAL  ")
		}
		if kind == "return" || kind == "noc" {
			h = put(h, 1, "225")
			h = put(h, 79, "02100002")
			e = put(e, 1, "26031300012")
		}
		var buf bytes.Buffer
		add := func(s string) {
			if len(s) != 94 {
				panic(fmt.Sprintf("width %d %s", len(s), sec))
			}
			buf.WriteString(s)
			buf.WriteByte(10)
		}
		add(h)
		var v totals
		for i := 0; i < n; i++ {
			id++
			seq := fmt.Sprintf("%07d", id)
			trace := h[79:87] + seq
			row := e[:78] + "1" + trace
			amount := 0
			if num(row[29:39]) != 0 {
				amount = 100 + id%9900
			}
			if kind == "iat" {
				amount = 100000
			} else {
				row = put(row, 12, fmt.Sprintf("TEST%013d", id))
			}
			row = put(row, 29, fmt.Sprintf("%010d", amount))
			if sec == "ATX" || sec == "ACK" {
				row = put(row, 39, "03130001"+seq)
			}
			if kind == "forward" && sec == "PPD" && !reverse && i%101 == 0 {
				row = put(row, 1, "28")
				row = put(row, 29, "0000000000")
				amount = 0
			}
			count := 1
			if sec == "CTX" || sec == "ATX" || sec == "TRX" {
				count = 1 + i%3
				if i == 0 && (batches == 3 || batches == 4) {
					count = 9999
				}
				row = put(row, 54, fmt.Sprintf("%04d", count))
			}
			add(row)
			v.count++
			v.hash += num(row[3:11])
			if row[2] < '5' {
				v.credit += amount
			} else {
				v.debit += amount
			}
			switch kind {
			case "iat":
				for k := 3; k <= 9; k++ {
					add(t[k][:87] + seq)
				}
				add("799R03" + "12104288" + seq + "      " + h[79:87] + row[29:39] + strings.Repeat(" ", 34) + trace)
				v.count += 8
			case "return":
				reason := []string{"R01", "R02", "R03", "R04", "R09", "R16"}[i%6]
				add("799" + reason + "03130001" + seq + "      " + h[79:87] + strings.Repeat(" ", 44) + trace)
				v.count++
			case "noc":
				corrected := []string{fmt.Sprintf("FIX%010d", id), "121042882", "121042882 TESTACCOUNT", "TEST NAME", "27", fmt.Sprintf("%-17s27", "TESTACCOUNT"), fmt.Sprintf("121042882%-17s27", "TESTACCOUNT"), "TESTID"}
				code := []string{"C01", "C02", "C03", "C04", "C05", "C06", "C07", "C09"}[i%8]
				add("798" + code + "03130001" + seq + "      " + h[79:87] + fmt.Sprintf("%-44s", corrected[i%8]) + trace)
				v.count++
			default:
				if sec == "MTE" || sec == "POS" || sec == "SHR" {
					add(t[3][:79] + trace)
					v.count++
					continue
				}
				for j := 1; j <= count; j++ {
					info := "INVOICE " + seq + " * TEST | ~ ^ &"
					switch sec {
					case "DNE":
						info = "DATE OF DEATH*082824*CUSTOMER SSN*000000000*AMOUNT*123.45\\"
					case "ENR":
						info = "22*03130001*2*TESTACCOUNT*000000000*TEST*USER*1\\"
					case "CCD":
						if i%3 == 0 {
							info = fmt.Sprintf("TXP*000000000*TEST*261231*S*%d\\", amount)
						}
					case "CTX":
						info = fmt.Sprintf("REF*TN*%s*%d~|^&<>", seq, j)
					}
					add(fmt.Sprintf("705%-80s%04d%s", info, j, seq))
					v.count++
				}
			}
		}
		company := h[40:50]
		if kind == "iat" {
			company = strings.Repeat(" ", 10)
		}
		add(fmt.Sprintf("8%s%06d%s%s%25s%s", h[1:4], v.count, v.fields(), company, "", h[79:]))
		// Validate each batch within its own complete file before appending.
		one := header + "\n" + buf.String() + v.footer(1, v.count+3)
		one += strings.Repeat(strings.Repeat("9", 94)+"\n", (10-(v.count+4)%10)%10)
		file, err := ach.NewReader(strings.NewReader(one)).Read()
		if err == nil {
			err = file.Validate()
		}
		if err != nil {
			panic(fmt.Sprintf("%d %s %s %s", batches, sec, kind, err.Error()[:min(300, len(err.Error()))]))
		}
		write(buf.String())
		lines += v.count + 2
		total.count += v.count
		total.hash += v.hash
		total.debit += v.debit
		total.credit += v.credit
	}
	for k := 0; k < 10; k++ {
		for i, name := range inbound {
			batch(name, "forward", scale, i == 13)
		}
	}
	for k := 0; k < 25; k++ {
		n := scale
		if k == 24 {
			n--
		}
		batch(replies[k%len(replies)], "return", n, false)
	}
	for k := 0; k < 25; k++ {
		batch("cor", "noc", scale, false)
	}
	batch("iat", "iat", 1, false)
	write(total.footer(batches, lines))
	lines++
	for lines%10 != 0 {
		write(strings.Repeat("9", 94) + "\n")
		lines++
	}
	check(w.Flush())
	check(tmp.Close())
	check(os.Link(tmp.Name(), target))
	fmt.Printf("%s: %d entries, %d batches, %d records, %d bytes, generated and batch-validated in %s\n", target, id, batches, lines, lines*95, time.Since(start))
}
