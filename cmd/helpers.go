package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
)

// fatal prints an error to stderr and exits with code 1.
func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// fatalf prints a formatted error to stderr and exits with code 1.
func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

// openDB opens the database, exiting on failure.
func openDB() *db.DB {
	d, err := db.Open()
	if err != nil {
		fatal(err)
	}
	return d
}
