// rs109cli is a small command line tool for RS-109M Net Locator buoys (old and
// new firmware). It shares the protocol code with the desktop app.
//
//	rs109cli -port COM3 read
//	rs109cli -port COM3 write -name AFRICA-01
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"go.bug.st/serial"

	"github.com/mgueregath/rs109m/app/internal/rs109"
)

func usage() {
	fmt.Fprintf(os.Stderr, `rs109cli - RS-109M configurator (old firmware 0x59 and new firmware 0x28)

Usage:
  rs109cli -port COM3 [-wait 180] [-pass 000000] read
  rs109cli -port COM3 [-wait 180] [-pass 000000] write [field flags]

The tool keeps trying until the buoy answers: switch the buoy off and on again
while it waits (the buoy only accepts commands for ~90 s after power-up).
"write" reads the buoy first and changes only the fields you give.

Flags:
`)
	flag.PrintDefaults()
}

func main() {
	var (
		portName = flag.String("port", "", "serial port, e.g. COM3 or /dev/ttyUSB0")
		wait     = flag.Int("wait", 180, "seconds to wait for the buoy")
		pass     = flag.String("pass", "", "access password (only if the buoy has one)")
		name     = flag.String("name", "", "ship name")
		mmsi     = flag.Uint("mmsi", 0, "MMSI")
		interval = flag.Int("interval", 0, "transmit interval in seconds (30..600, step 30)")
		shipType = flag.Int("type", 0, "ship type code, e.g. 30 fishing, 36 sailing, 37 pleasure")
		callsign = flag.String("callsign", "", "call sign (use \"-\" to clear it)")
		vendor   = flag.String("vendor", "", "vendor id (3 letters)")
		model    = flag.Int("model", 0, "unit model (0..15)")
		sernum   = flag.Int("serial", 0, "unit serial number")
		refA     = flag.Int("refa", 0, "reference A (m)")
		refB     = flag.Int("refb", 0, "reference B (m)")
		refC     = flag.Int("refc", 0, "reference C (m)")
		refD     = flag.Int("refd", 0, "reference D (m)")
	)
	flag.Usage = usage
	flag.Parse()
	if *portName == "" || flag.NArg() != 1 || (flag.Arg(0) != "read" && flag.Arg(0) != "write") {
		usage()
		os.Exit(2)
	}
	cmd := flag.Arg(0)

	// which field flags were given
	var want rs109.Fields
	var keys []string
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			want.Name, keys = *name, append(keys, "name")
		case "mmsi":
			want.MMSI, keys = uint32(*mmsi), append(keys, "mmsi")
		case "interval":
			want.IntervalSec, keys = *interval, append(keys, "intervalSec")
		case "type":
			want.ShipType, keys = *shipType, append(keys, "shipType")
		case "callsign":
			cs := *callsign
			if cs == "-" {
				cs = ""
			}
			want.Callsign, keys = cs, append(keys, "callsign")
		case "vendor":
			want.VendorID, keys = *vendor, append(keys, "vendorId")
		case "model":
			want.UnitModel, keys = *model, append(keys, "unitModel")
		case "serial":
			want.Serial, keys = *sernum, append(keys, "serial")
		case "refa":
			want.RefA, keys = *refA, append(keys, "refA")
		case "refb":
			want.RefB, keys = *refB, append(keys, "refB")
		case "refc":
			want.RefC, keys = *refC, append(keys, "refC")
		case "refd":
			want.RefD, keys = *refD, append(keys, "refD")
		}
	})
	if cmd == "write" {
		if len(keys) == 0 {
			fmt.Fprintln(os.Stderr, "write: give at least one field flag (e.g. -name AFRICA-01)")
			os.Exit(2)
		}
		if errs := rs109.Validate(want, keys); len(errs) > 0 {
			for k, e := range errs {
				fmt.Fprintf(os.Stderr, "invalid %s (%s)\n", k, e)
			}
			os.Exit(2)
		}
	}

	p, err := serial.Open(*portName, &serial.Mode{BaudRate: 115200, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit})
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot open %s: %v\n", *portName, err)
		os.Exit(1)
	}
	defer p.Close()
	// pyserial leaves DTR and RTS asserted after opening; the adapter/buoy
	// seem to rely on it, so do the same.
	_ = p.SetDTR(true)
	_ = p.SetRTS(true)

	fmt.Fprintf(os.Stderr, "Waiting up to %d s for the buoy. Switch it OFF and ON now...\n", *wait)
	start := time.Now()
	deadline := start.Add(time.Duration(*wait) * time.Second)
	var res rs109.InitResult
	attempts := 0
	last := ""
	for {
		res = rs109.TryInit(p, *pass, 250*time.Millisecond)
		attempts++
		state := "silence"
		if len(res.Reply) > 0 {
			state = fmt.Sprintf("reply % x", res.Reply)
		}
		if state != last {
			fmt.Fprintf(os.Stderr, "[%3.0fs] %s\n", time.Since(start).Seconds(), state)
			last = state
		}
		if res.Err == nil {
			break
		}
		if errors.Is(res.Err, rs109.ErrBadPassword) {
			fmt.Fprintln(os.Stderr, "wrong password")
			os.Exit(1)
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(os.Stderr, "gave up after %d attempts: %v\n", attempts, res.Err)
			os.Exit(1)
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Fprintf(os.Stderr, "Connected (command header %s)\n", res.Header)

	cfg, err := rs109.ReadConfig(p, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read failed: %v\n", err)
		os.Exit(1)
	}
	before := cfg.Fields()
	if cmd == "read" {
		printFields(before)
		return
	}

	next := cfg.Clone()
	if err := next.Apply(want, keys); err != nil {
		fmt.Fprintf(os.Stderr, "invalid: %v\n", err)
		os.Exit(1)
	}
	intended := next.Fields()
	if err := rs109.WriteConfig(p, next, 0); err != nil {
		fmt.Fprintf(os.Stderr, "write failed: %v\n", err)
		os.Exit(1)
	}
	time.Sleep(150 * time.Millisecond)
	back, err := rs109.ReadConfig(p, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "written, but verification read failed: %v\n", err)
		os.Exit(1)
	}
	after := back.Fields()
	for _, k := range rs109.Diff(before, after) {
		fmt.Printf("  %-12s changed\n", k)
	}
	printFields(after)
	if after == intended {
		fmt.Println("Config written and verified.")
	} else {
		fmt.Println("WARNING: written, but the read-back does not match what was sent.")
		os.Exit(1)
	}
}

func printFields(f rs109.Fields) {
	fmt.Printf("  MMSI:        %d\n  Name:        %s\n  Interval:    %d s\n  Ship type:   %d\n  Callsign:    %s\n"+
		"  Vendor ID:   %s\n  Unit model:  %d\n  Serial:      %d\n  Ref A/B/C/D: %d / %d / %d / %d m\n",
		f.MMSI, f.Name, f.IntervalSec, f.ShipType, f.Callsign, f.VendorID, f.UnitModel, f.Serial,
		f.RefA, f.RefB, f.RefC, f.RefD)
}
