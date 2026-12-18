// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Command config-docs regenerates the manager configuration tables in
// docs/reference/configuration.md from the struct tags on config.Config. It replaces
// only the region between the generated markers; the surrounding prose is hand-written.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/open-telemetry/opentelemetry-operator/internal/config"
)

const (
	docPath     = "docs/reference/configuration.md"
	beginMarker = "<!-- BEGIN GENERATED CONFIG -->"
	endMarker   = "<!-- END GENERATED CONFIG -->"
)

// groupOrder is the section order in the generated doc.
var groupOrder = []string{
	"General",
	"Metrics, health, and profiling",
	"TLS",
	"Logging encoder",
	"Filters",
	"Component images",
	"Auto-instrumentation toggles",
	"OpenShift and FIPS",
	"Feature gates",
	"File-only keys",
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "config-docs:", err)
		os.Exit(1)
	}
}

func run() error {
	contents, err := os.ReadFile(docPath)
	if err != nil {
		return err
	}
	doc := string(contents)

	begin := strings.Index(doc, beginMarker)
	end := strings.Index(doc, endMarker)
	if begin < 0 || end < 0 || end < begin {
		return fmt.Errorf("markers %q / %q not found in %s", beginMarker, endMarker, docPath)
	}

	tables, err := renderTables(config.DocFields())
	if err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString(doc[:begin+len(beginMarker)])
	b.WriteString("\n\n")
	b.WriteString(tables)
	b.WriteString("\n")
	b.WriteString(doc[end:])

	return os.WriteFile(docPath, []byte(b.String()), 0o600)
}

func renderTables(fields []config.DocField) (string, error) {
	byGroup := map[string][]config.DocField{}
	for _, f := range fields {
		byGroup[f.Group] = append(byGroup[f.Group], f)
	}
	known := map[string]bool{}
	for _, g := range groupOrder {
		known[g] = true
	}
	for g := range byGroup {
		if !known[g] {
			return "", fmt.Errorf("field group %q is not listed in groupOrder", g)
		}
	}

	var b strings.Builder
	for _, g := range groupOrder {
		rows := byGroup[g]
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "### %s\n\n", g)
		b.WriteString("| YAML key | CLI flag | Environment variable | Default | Description |\n")
		b.WriteString("|----------|----------|----------------------|---------|-------------|\n")
		for _, f := range rows {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				code(f.YAML), flagCell(f.Flag), code(f.Env), code(f.Default), escape(f.Usage))
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

func code(v string) string {
	if v == "" {
		return "—"
	}
	return "`" + v + "`"
}

func flagCell(v string) string {
	if v == "" {
		return "—"
	}
	return "`--" + v + "`"
}

func escape(v string) string {
	return strings.ReplaceAll(v, "|", "\\|")
}
