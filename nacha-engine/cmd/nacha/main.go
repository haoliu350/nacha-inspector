package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	engine "nacha-engine"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "codes" {
		return json.NewEncoder(os.Stdout).Encode(engine.GeneratorCodes())
	}
	if len(args) == 2 && args[0] == "diagnose" && args[1] != "-" {
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		report, err := engine.Diagnose(f)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	if len(args) != 2 || (args[0] != "build" && args[0] != "generate" && args[0] != "validate" && args[0] != "inspect" && args[0] != "viewer" && args[0] != "positions" && args[0] != "diagnose") {
		return errors.New("usage: nacha codes | build PLAN.json | generate RULES.json | validate FILE.ach | inspect FILE.ach | viewer FILE.ach | diagnose FILE.ach | positions FILE.ach (use - for stdin)")
	}
	var data []byte
	var err error
	if args[1] == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(args[1])
	}
	if err != nil {
		return err
	}
	if args[0] == "build" {
		var p engine.Plan
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return err
		}
		if dec.Decode(new(any)) != io.EOF {
			return errors.New("expected a single plan")
		}
		return engine.WritePlan(os.Stdout, p)
	}
	if args[0] == "generate" {
		var r engine.Rules
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			return err
		}
		if err := dec.Decode(new(any)); err != io.EOF {
			return errors.New("expected a single JSON object")
		}
		out, err := engine.Generate(r)
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(out)
		return err
	}
	if args[0] == "positions" {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"records": engine.Positions(data)})
	}
	if args[0] == "viewer" || args[0] == "diagnose" {
		report, err := engine.Diagnose(bytes.NewReader(data))
		if err != nil {
			return err
		}
		if args[0] == "diagnose" {
			return json.NewEncoder(os.Stdout).Encode(report)
		}
		return json.NewEncoder(os.Stdout).Encode(struct {
			engine.Report
			Records []engine.Record `json:"records"`
		}{report, engine.Positions(data)})
	}
	f, err := engine.Parse(data)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if args[0] == "inspect" {
		return enc.Encode(map[string]any{"file": f, "records": engine.Positions(data)})
	}
	if f.IsADV() {
		count := 0
		for _, b := range f.Batches {
			count += len(b.GetADVEntries())
		}
		return enc.Encode(map[string]any{"valid": true, "entries": count, "control": f.ADVControl})
	}
	entries, returns, nocs := 0, 0, 0
	for _, b := range f.Batches {
		for _, e := range b.GetEntries() {
			entries++
			if e.Addenda99 != nil || e.Addenda99Dishonored != nil || e.Addenda99Contested != nil {
				returns++
			}
			if e.Addenda98 != nil || e.Addenda98Refused != nil {
				nocs++
			}
		}
	}
	for _, b := range f.IATBatches {
		for _, e := range b.GetEntries() {
			entries++
			if e.Addenda99 != nil {
				returns++
			}
			if e.Addenda98 != nil {
				nocs++
			}
		}
	}
	return enc.Encode(map[string]any{"valid": true, "entries": entries, "addenda99": returns, "addenda98": nocs, "control": f.Control})
}
