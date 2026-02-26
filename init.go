package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	sentinelStart = "<!-- repoguide:start -->"
	sentinelEnd   = "<!-- repoguide:end -->"
)

// runInit implements the `repoguide init` subcommand, which writes (or updates)
// a repoguide usage section in a CLAUDE.md file.
func runInit(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("repoguide init", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var dryRun bool
	fs.BoolVar(&dryRun, "dry-run", false, "print what would be written without modifying the file")

	fs.Usage = func() {
		_, _ = fmt.Fprintf(stderr, `Usage: repoguide init [flags] [path-to-CLAUDE.md]

Write a repoguide usage section to a CLAUDE.md file. The section is wrapped in
sentinel comments so it can be updated in place on subsequent runs without
touching surrounding content. Creates the file if it does not exist.

path-to-CLAUDE.md defaults to ./CLAUDE.md.

Flags:
`)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	section := generateSection()

	// --dry-run with no path: just print the section itself.
	if dryRun && fs.NArg() == 0 {
		_, _ = fmt.Fprintln(stdout, section)
		return nil
	}

	path := "CLAUDE.md"
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}

	existing, readErr := os.ReadFile(path)
	updated := applySection(string(existing), section)

	if dryRun {
		_, _ = fmt.Fprint(stdout, updated)
		return nil
	}

	if updated == string(existing) {
		_, _ = fmt.Fprintf(stderr, "%s is already up to date\n", path)
		return nil
	}

	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	if readErr != nil {
		_, _ = fmt.Fprintf(stderr, "created %s\n", path)
	} else {
		_, _ = fmt.Fprintf(stderr, "updated %s\n", path)
	}
	return nil
}

// generateSection returns the full sentinel-wrapped repoguide documentation block.
func generateSection() string {
	body := `## repoguide — Repository Map

Run ` + "`repoguide`" + ` at the start of any task for a PageRank-ordered map of files,
symbols, and deps. Output is cached automatically to ` + "`.repoguide-cache`" + ` in the
repo root (add it to ` + "`.gitignore`" + `). Skip if the command fails.

**Initial run — choose based on codebase size:**
- Small repos (<20 files): ` + "`repoguide`" + ` — full map (files + symbols + deps + calls)
- Larger repos: ` + "`repoguide --brief`" + ` — files table only (~2KB, always fits in context)

For repos over ~20 files, the full output typically exceeds Claude Code's display
limit. **That's fine** — the ` + "`files`" + ` table is the key deliverable from the initial
run. Read top files in ranked order. Then use focused queries for depth.

**Run it:**
` + "```" + `bash
repoguide                                    # full map (cached to .repoguide-cache)
repoguide --brief                            # files table only, always compact
repoguide -n 20                              # top 20 files
repoguide -l go,typescript                   # filter by language
repoguide --cache /tmp/myrepo.cache          # override default cache location
repoguide --with-tests                       # include test files
repoguide --symbol BuildGraph                # callsites + callees for a symbol
repoguide --symbol RepoMap --members         # struct fields + methods
repoguide --file internal/auth               # all symbols + deps for a path
repoguide --symbol Handle --file server      # combine filters (AND)
` + "```" + `

All flags: ` + "`repoguide --help`" + `

**During implementation — use focused queries instead of grep:**

1. **About to grep an exported name? Run ` + "`repoguide --symbol <name>`" + ` first.**
   Returns definition location + every callsite (file+line). Feed those line numbers
   to ` + "`Read(offset=N, limit=10)`" + `. Fall back to Grep only for unexported names or
   string literals. **Never pipe ` + "`--symbol`" + `/` + "`--file`" + ` output through ` + "`head`" + ` or ` + "`tail`" + `.**

2. **To understand a struct/class shape:** ` + "`repoguide --symbol <TypeName> --members`" + `
   returns all fields + methods with exact line numbers.

3. **To find all dependents of a module:** ` + "`repoguide --file <path>`" + ` lists every
   importer. Use before "I'm replacing X — who depends on it?"

4. **Re-run after large structural changes** (new files, restructured imports).

**Subagents:** Include the ranked file list in subagent prompts. Do not send
Explore agents to discover structure repoguide already provides.`

	return sentinelStart + "\n" + body + "\n" + sentinelEnd
}

// applySection inserts section into content, replacing an existing sentinel
// block if present or appending if not. It is a pure function for easy testing.
func applySection(content, section string) string {
	start := strings.Index(content, sentinelStart)
	end := strings.Index(content, sentinelEnd)

	if start >= 0 && end > start {
		return content[:start] + section + content[end+len(sentinelEnd):]
	}

	// Append, ensuring a blank line separator.
	if len(content) > 0 && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + "\n" + section + "\n"
}
