// contract-inventory registers the real router without invoking handlers or
// opening dependencies. It exports/checks method+path documentation, not a full
// OpenAPI schema or a claim that registered business operations were tested.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strings"

	"cloudenest_go/internal/app"
	"cloudenest_go/internal/config"
	"github.com/gin-gonic/gin"
)

type routeEntry struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func normalize(entries []routeEntry) error {
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		key := entry.Method + " " + entry.Path
		if entry.Method == "" || entry.Method != strings.ToUpper(entry.Method) || !strings.HasPrefix(entry.Path, "/") || strings.ContainsAny(entry.Path, "?#\x00\r\n") || seen[key] {
			return errors.New("invalid or duplicate documented route")
		}
		seen[key] = true
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Path == entries[j].Path {
			return entries[i].Method < entries[j].Method
		}
		return entries[i].Path < entries[j].Path
	})
	return nil
}

func actualRoutes() ([]routeEntry, error) {
	previous := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(previous)
	entries := []routeEntry{}
	for _, r := range app.NewContainer(config.Config{}, nil, nil).NewRouter().Routes() {
		entries = append(entries, routeEntry{r.Method, r.Path})
	}
	return entries, normalize(entries)
}

func run(args []string, out, diagnostics io.Writer) int {
	flags := flag.NewFlagSet("contract-inventory", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	check := flags.String("check", "", "compare an existing route JSON file against actual registration")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(diagnostics, "unexpected positional arguments")
		return 2
	}
	actual, err := actualRoutes()
	if err != nil {
		fmt.Fprintln(diagnostics, "router inventory invalid")
		return 1
	}
	if *check != "" {
		file, err := os.Open(*check)
		if err != nil {
			fmt.Fprintln(diagnostics, "cannot read documented route inventory")
			return 1
		}
		raw, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
		closeErr := file.Close()
		if err != nil || closeErr != nil || len(raw) > 1<<20 {
			fmt.Fprintln(diagnostics, "documented inventory exceeds bounds or cannot be read")
			return 1
		}
		var expected []routeEntry
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&expected) != nil || decoder.Decode(new(any)) != io.EOF || normalize(expected) != nil {
			fmt.Fprintln(diagnostics, "documented route inventory is malformed")
			return 1
		}
		if !reflect.DeepEqual(actual, expected) {
			fmt.Fprintln(diagnostics, "documented routes do not match current Gin registration")
			return 1
		}
		fmt.Fprintf(out, "Verified %d documented routes against actual Gin registration\n", len(actual))
		return 0
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if encoder.Encode(actual) != nil {
		fmt.Fprintln(diagnostics, "cannot write route inventory")
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
