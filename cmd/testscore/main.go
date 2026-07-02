package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	jsonOut := flag.Bool("json", false, "emit canonical JSON report")
	flag.Parse()

	_ = jsonOut
	_ = flag.Args()

	fmt.Fprintln(os.Stderr, "not implemented")
	os.Exit(2)
}
