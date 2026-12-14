// Package skilldoc renders a cobra command tree into an agent-readable
// contract: commands, flags, exit codes and the output envelope.
package skilldoc

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Flag is one command-line flag.
type Flag struct {
	Name      string `json:"name"`
	Shorthand string `json:"shorthand,omitempty"`
	Type      string `json:"type"`
	Default   string `json:"default,omitempty"`
	Usage     string `json:"usage"`
}

// Command is one node of the tree.
type Command struct {
	Path        string   `json:"path"`
	Use         string   `json:"use"`
	Short       string   `json:"short"`
	Flags       []Flag   `json:"flags,omitempty"`
	Subcommands []string `json:"subcommands,omitempty"`
}

// Doc is the full contract.
type Doc struct {
	Name      string            `json:"name"`
	Version   string            `json:"version"`
	Summary   string            `json:"summary"`
	ExitCodes map[string]string `json:"exit_codes"`
	Envelope  map[string]string `json:"envelope"`
	Commands  []Command         `json:"commands"`
}

// ExitCodes is the documented process exit-code contract.
var ExitCodes = map[string]string{
	"0": "success",
	"1": "generic error",
	"2": "usage or invalid request",
	"3": "authentication or permission",
	"4": "not found",
	"5": "rate limited",
	"6": "network or timeout",
	"7": "server error",
	"8": "local state conflict",
}

// Build walks the tree rooted at root.
func Build(root *cobra.Command, version string) Doc {
	d := Doc{
		Name:      root.Name(),
		Version:   version,
		Summary:   root.Short,
		ExitCodes: ExitCodes,
		Envelope: map[string]string{
			"ok":    "boolean success",
			"data":  "command result (null on failure)",
			"meta":  "{version, profile, request_id, duration_ms}",
			"error": "{code, message, hint, details} or null",
		},
	}
	var walk func(cmd *cobra.Command, path []string)
	walk = func(cmd *cobra.Command, path []string) {
		if cmd.Hidden {
			return
		}
		full := strings.TrimSpace(strings.Join(append(path, cmd.Name()), " "))
		entry := Command{Path: full, Use: cmd.Use, Short: cmd.Short, Flags: collectFlags(cmd)}
		for _, sub := range cmd.Commands() {
			if !sub.Hidden && sub.Name() != "help" {
				entry.Subcommands = append(entry.Subcommands, sub.Name())
			}
		}
		sort.Strings(entry.Subcommands)
		d.Commands = append(d.Commands, entry)
		for _, sub := range cmd.Commands() {
			if sub.Name() == "help" {
				continue
			}
			walk(sub, append(path, cmd.Name()))
		}
	}
	walk(root, nil)
	return d
}

func collectFlags(cmd *cobra.Command) []Flag {
	seen := map[string]bool{}
	var out []Flag
	add := func(f *pflag.Flag) {
		if f.Name == "help" || seen[f.Name] {
			return
		}
		seen[f.Name] = true
		def := f.DefValue
		if f.Value.Type() == "bool" && (def == "false" || def == "") {
			def = ""
		}
		out = append(out, Flag{Name: f.Name, Shorthand: f.Shorthand, Type: f.Value.Type(), Default: def, Usage: f.Usage})
	}
	cmd.LocalFlags().VisitAll(add)
	cmd.InheritedFlags().VisitAll(add)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Markdown renders the doc for humans and agents reading a prompt.
func Markdown(d Doc) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\nVersion %s.\n\n", d.Name, d.Summary, d.Version)
	b.WriteString("Every command prints exactly one JSON envelope on stdout (or a table on a terminal):\n\n")
	b.WriteString("```json\n{\"ok\": true, \"data\": {}, \"meta\": {\"version\": \"...\", \"profile\": \"...\", \"duration_ms\": 0}, \"error\": null}\n```\n\n")
	b.WriteString("On failure `ok` is false, `data` is null, and `error` carries `{code, message, hint, details}`.\n\n")
	b.WriteString("## Exit codes\n\n| Code | Meaning |\n| --- | --- |\n")
	codes := make([]string, 0, len(d.ExitCodes))
	for code := range d.ExitCodes {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		fmt.Fprintf(&b, "| %s | %s |\n", code, d.ExitCodes[code])
	}
	b.WriteString("\n## Commands\n")
	for _, c := range d.Commands {
		fmt.Fprintf(&b, "\n### `%s`\n\n", c.Path)
		if c.Short != "" {
			fmt.Fprintf(&b, "%s\n", c.Short)
		}
		fmt.Fprintf(&b, "\n```\n%s\n```\n", c.Use)
		if len(c.Flags) > 0 {
			b.WriteString("\n| Flag | Type | Default | Description |\n| --- | --- | --- | --- |\n")
			for _, f := range c.Flags {
				name := "--" + f.Name
				if f.Shorthand != "" {
					name = "-" + f.Shorthand + ", " + name
				}
				fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", name, f.Type, f.Default, f.Usage)
			}
		}
	}
	return b.String()
}
