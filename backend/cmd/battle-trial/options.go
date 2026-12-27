package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

type options struct{ catalog, request, seed, battleID string }

func parseOptions(argv []string, out io.Writer) (options, error) {
	var o options
	f := flag.NewFlagSet("battle-trial", flag.ContinueOnError)
	f.SetOutput(out)
	f.StringVar(&o.catalog, "catalog", "../content/catalog/v1/roster.json", "trusted immutable roster file")
	f.StringVar(&o.request, "request", "-", "guest selection JSON file, or - for stdin")
	f.StringVar(&o.seed, "seed", "", "16 lowercase hex digits; local reproducibility only")
	f.StringVar(&o.battleID, "battle-id", "", "b- followed by 32 lowercase hex digits (requires -seed)")
	if err := f.Parse(argv); err != nil {
		return o, err
	}
	if f.NArg() != 0 {
		return o, fmt.Errorf("unexpected argument %q", f.Arg(0))
	}
	return o, nil
}

// deterministicEntropy is deliberately local-only. HTTP startup supplies the
// OS random reader directly and never parses these flags or accepts a seed.
func (o options) entropy(fresh io.Reader) (io.Reader, error) {
	if o.seed == "" && o.battleID == "" {
		return fresh, nil
	}
	id, ok := strings.CutPrefix(o.battleID, "b-")
	if !ok || len(id) != 32 || len(o.seed) != 16 || id != strings.ToLower(id) || o.seed != strings.ToLower(o.seed) {
		return nil, errors.New("supply both a b-<32 lowercase hex> battle ID and a 16-digit lowercase hex seed")
	}
	raw, err := hex.DecodeString(id + o.seed)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(raw), nil
}
