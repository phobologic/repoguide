// Package toon implements TOON (Token-Oriented Object Notation) encoding.
package toon

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/phobologic/repoguide/internal/model"
)

var (
	needsQuoting = regexp.MustCompile(`[,:"\\{}\[\]]`)
	looksNumeric = regexp.MustCompile(`^-?(?:0|[1-9]\d*)(?:\.\d+)?$`)
	keywords     = map[string]struct{}{
		"true":  {},
		"false": {},
		"null":  {},
	}
)

// Encode converts a RepoMap into TOON format.
// When focused is true (--symbol or --file query), callsites are emitted
// immediately after files so truncation cuts noise rather than the primary
// deliverable.
// When brief is true (--brief), only the files table is emitted — no symbols,
// deps, or calls. Produces a compact output (~2-4KB) that always fits in context.
func Encode(rm *model.RepoMap, focused, brief bool) string {
	var parts []string

	parts = append(parts, fmt.Sprintf("repo: %s", encodeValue(rm.RepoName)))
	parts = append(parts, fmt.Sprintf("root: %s", encodeValue(rm.Root)))

	// Count exported symbols for the summary scalar.
	var symCount int
	for i := range rm.Files {
		for j := range rm.Files[i].Tags {
			if rm.Files[i].Tags[j].Kind == model.Definition {
				symCount++
			}
		}
	}
	parts = append(parts, fmt.Sprintf("summary: %d files, %d symbols", len(rm.Files), symCount))

	var fileRows [][]string
	for i := range rm.Files {
		fi := &rm.Files[i]
		fileRows = append(fileRows, []string{
			fi.Path,
			fi.Language,
			fmt.Sprintf("%.4f", fi.Rank),
		})
	}
	parts = append(parts, formatTabular("files", []string{"path", "language", "rank"}, fileRows))

	// Brief mode: files table only — return early.
	if brief {
		return strings.Join(parts, "\n")
	}

	// In focused mode, callsites and members come before symbols — they are the
	// primary deliverables and must survive truncation.
	if focused && len(rm.CallSites) > 0 {
		parts = append(parts, encodeSites(rm.CallSites))
	}
	if focused && len(rm.Members) > 0 {
		parts = append(parts, encodeMembers(rm.Members))
	}

	var symbolRows [][]string
	for i := range rm.Files {
		fi := &rm.Files[i]
		for j := range fi.Tags {
			tag := &fi.Tags[j]
			if tag.Kind == model.Definition {
				symbolRows = append(symbolRows, []string{
					fi.Path,
					tag.Name,
					string(tag.SymbolKind),
					fmt.Sprintf("%d", tag.Line),
					tag.Signature,
				})
			}
		}
	}
	parts = append(parts, formatTabular("symbols", []string{"file", "name", "kind", "line", "signature"}, symbolRows))

	var depRows [][]string
	for i := range rm.Dependencies {
		d := &rm.Dependencies[i]
		depRows = append(depRows, []string{
			d.Source,
			d.Target,
			strings.Join(d.Symbols, " "),
		})
	}
	parts = append(parts, formatTabular("dependencies", []string{"source", "target", "symbols"}, depRows))

	var callRows [][]string
	for i := range rm.CallEdges {
		ce := &rm.CallEdges[i]
		callRows = append(callRows, []string{ce.Caller, ce.Callee})
	}
	parts = append(parts, formatTabular("calls", []string{"caller", "callee"}, callRows))

	// In non-focused mode, callsites and members appear at the end (empty for full maps).
	if !focused && len(rm.CallSites) > 0 {
		parts = append(parts, encodeSites(rm.CallSites))
	}
	if !focused && len(rm.Members) > 0 {
		parts = append(parts, encodeMembers(rm.Members))
	}

	return strings.Join(parts, "\n")
}

// encodeMembers renders the members table for field/method tags.
// Names are unqualified (the part after the last ".") since the owning type
// is shown in the symbols table above.
func encodeMembers(members []model.Tag) string {
	rows := make([][]string, len(members))
	for i := range members {
		m := &members[i]
		name := m.Name
		if dot := strings.LastIndex(m.Name, "."); dot >= 0 {
			name = m.Name[dot+1:]
		}
		rows[i] = []string{name, string(m.SymbolKind), fmt.Sprintf("%d", m.Line), m.Signature}
	}
	return formatTabular("members", []string{"name", "kind", "line", "signature"}, rows)
}

func encodeSites(sites []model.CallSite) string {
	rows := make([][]string, len(sites))
	for i := range sites {
		cs := &sites[i]
		rows[i] = []string{cs.Caller, cs.Callee, cs.File, fmt.Sprintf("%d", cs.Line)}
	}
	return formatTabular("callsites", []string{"caller", "callee", "file", "line"}, rows)
}

func formatTabular(name string, columns []string, rows [][]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s[%d]{%s}:", name, len(rows), strings.Join(columns, ","))
	for _, row := range rows {
		encoded := make([]string, len(row))
		for i, cell := range row {
			encoded[i] = encodeValue(cell)
		}
		fmt.Fprintf(&b, "\n  %s", strings.Join(encoded, ","))
	}
	return b.String()
}

func encodeValue(value string) string {
	if value == "" {
		return `""`
	}

	if value != strings.TrimSpace(value) {
		return quote(value)
	}

	if strings.ContainsAny(value, "\n\r\t") {
		return quote(value)
	}

	if _, ok := keywords[strings.ToLower(value)]; ok {
		return quote(value)
	}

	if looksNumeric.MatchString(value) {
		return value
	}

	if needsQuoting.MatchString(value) {
		return quote(value)
	}

	if strings.HasPrefix(value, "-") {
		return quote(value)
	}

	return value
}

func quote(value string) string {
	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	escaped = strings.ReplaceAll(escaped, "\n", `\n`)
	escaped = strings.ReplaceAll(escaped, "\r", `\r`)
	escaped = strings.ReplaceAll(escaped, "\t", `\t`)
	return `"` + escaped + `"`
}
