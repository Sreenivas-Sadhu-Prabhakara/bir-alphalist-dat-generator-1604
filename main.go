// Command bir-alphalist-dat-generator-1604 turns a payroll or payee CSV into
// the year-end alphalist .DAT file a Philippine withholding agent submits with
// BIR Form 1604-C (employees) or BIR Form 1604-E (payees under expanded
// withholding). It checks every row first — TINs, names, dates, the 13th
// month ceiling, the graduated tax table, rate × income — and refuses to write
// a file that still has errors.
//
// It is one binary using only the Go standard library. Run with no arguments
// for a local web interface on the loopback address, or with "generate" to
// work from the command line. It makes no outbound network connection.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/bir-alphalist-dat-generator-1604/internal/alphalist"
)

//go:embed web
var webFiles embed.FS

const name = "bir-alphalist-dat-generator-1604"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "generate" {
		code, err := generate(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		}
		os.Exit(code)
	}
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./"+name+"-data.json", "path to the local data file (your agent details only)")
	flag.Parse()
	if err := run(*addr, *data); err != nil {
		log.Fatalf("%s: %v", name, err)
	}
}

func defaultProfile() Profile {
	return Profile{Agent: AgentJSON{Year: time.Now().Year() - 1}, BranchWidth: 4, DefaultSchedule: 1, Ceiling: "90000.00"}
}

func run(addr, data string) error {
	store, err := OpenStore(data, defaultProfile())
	if err != nil {
		return err
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}
	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	out := log.New(os.Stdout, "", 0)
	out.Printf("BIR Alphalist (.DAT) generator — 1604-C / 1604-E")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// generate is the command-line path: read a CSV, print every issue, and write
// the DAT file into -out when there are no errors. Exit 0 written, 1 errors in
// the data, 2 bad arguments or unreadable input.
func generate(args []string, stdout io.Writer) (int, error) {
	fl := flag.NewFlagSet("generate", flag.ContinueOnError)
	var req Request
	fl.StringVar(&req.Form, "form", "", "1604C or 1604E")
	in := fl.String("csv", "", "the payroll (1604C) or payee (1604E) CSV; - for standard input")
	outDir := fl.String("out", ".", "directory to write the .DAT file into")
	fl.StringVar(&req.Agent.TIN, "tin", "", "withholding agent's TIN")
	fl.StringVar(&req.Agent.Branch, "branch", "", "withholding agent's branch code (head office: 0)")
	fl.StringVar(&req.Agent.RDO, "rdo", "", "withholding agent's RDO code")
	fl.StringVar(&req.Agent.Name, "name", "", "withholding agent's registered name")
	fl.IntVar(&req.Agent.Year, "year", time.Now().Year()-1, "taxable year")
	fl.IntVar(&req.BranchWidth, "branch-width", 4, "digits in a branch code in the DAT file (check current rules)")
	fl.IntVar(&req.DefaultSchedule, "schedule", 1, "schedule number for rows whose schedule column is blank")
	fl.StringVar(&req.Ceiling, "ceiling", "90000.00", "13th month and other benefits exclusion ceiling, pesos (check current rules)")
	fl.SetOutput(stdout)
	if err := fl.Parse(args); err != nil {
		return 2, nil
	}
	if *in == "" || req.Form == "" {
		return 2, errors.New("-form and -csv are required")
	}
	var raw []byte
	var err error
	if *in == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(*in)
	}
	if err != nil {
		return 2, err
	}
	req.CSV = string(raw)
	result, err := Generate(req)
	if err != nil {
		return 2, err
	}
	for _, i := range result.Issues {
		where := "return"
		if i.Line > 0 {
			where = fmt.Sprintf("line %d", i.Line)
		}
		fmt.Fprintf(stdout, "%-7s %-8s %-24s %s\n", i.Level, where, i.Field, i.Message)
	}
	rows := len(result.Employees) + len(result.Payees)
	if !result.OK() {
		fmt.Fprintf(stdout, "%d rows, %d errors, %d warnings — no file written\n", rows, result.Errors, result.Warnings)
		return 1, nil
	}
	path := filepath.Join(*outDir, result.FileName)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 2, err
	}
	if err := alphalist.WriteDAT(f, result); err != nil {
		f.Close()
		return 2, err
	}
	if err := f.Close(); err != nil {
		return 2, err
	}
	fmt.Fprintf(stdout, "%d rows, %d warnings — wrote %s\n", rows, result.Warnings, path)
	return 0, nil
}
