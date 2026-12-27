package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

func helpRequest(args []string) ([]string, bool) {
	if len(args) == 0 {
		return nil, false
	}
	if args[0] == "help" {
		return args[1:], true
	}
	boundary := slices.Index(args, "--")
	if boundary < 0 {
		boundary = len(args)
	}
	for i := 0; i < boundary; i++ {
		if commandOptionNeedsValue(args[i], args[:i]) && i+1 < boundary {
			i++
			continue
		}
		if args[i] != "-h" && args[i] != "--help" {
			continue
		}
		return helpCommandPath(args[:i]), true
	}
	return nil, false
}

func helpCommandPath(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	path := []string{args[0]}
	if args[0] == "rules" && len(args) > 1 {
		return append(path, args[1])
	}
	if args[0] == "config" && len(args) > 1 {
		return append(path, args[1])
	}
	if args[0] == "runs" && len(args) > 1 {
		return append(path, args[1])
	}
	if args[0] == "parsers" && len(args) > 1 {
		return append(path, args[1])
	}
	return path
}

func writeHelp(w io.Writer, path []string) error {
	key := strings.Join(path, " ")
	text, ok := helpText[key]
	if !ok || len(path) > 0 && !isTopLevelCommand(path[0]) {
		return fmt.Errorf("unknown help topic %q", key)
	}
	writeString(w, text)
	return nil
}

func isTopLevelCommand(command string) bool {
	switch command {
	case "version", "run", "excerpt", "summarize", "clean", "runs", "config", "rules", "parsers", "mcp", "help":
		return true
	default:
		return false
	}
}

var helpText = map[string]string{
	"": `Usage: gaori [global options] <command>

Commands:
  version     Show the selected Gaori version
  run         Run a configured or tagged ad-hoc command
  summarize   Create evidence artifacts from an existing raw log
  excerpt     Read one bounded failure excerpt
  clean       Remove explicitly selected run evidence
  runs        Inspect run evidence and command history
  config      Validate project configuration and rules
  rules       Inspect and manage project extraction rules
  parsers     List parser labels, diagnose a raw log, and print the parser catalog
  mcp         Serve asynchronous Gaori tools over STDIO MCP

Global options:
  --config <path>      Override .gaori/tester.yaml
  --repo <path>        Set the repository root
  --output-dir <path>  Set standalone artifact output
  --run-id <id>        Use fixed run-scoped artifacts
  --json               Print compact JSON output
  --version            Show the selected Gaori version
  -h, --help           Show help

Use "gaori help <command>" for command details.
`,
	"version": `Usage: gaori version [--json]

Show the selected Gaori binary name and v-prefixed semantic version.
JSON output also includes capabilities, read_schemas and errors for nine observation schemas.
`,
	"run": `Usage:
  gaori run <command-id> [--context-ref <ref> ...]
  gaori run [--parser <label>] [--timeout-sec <seconds>] [--context-ref <ref> ...] --tag <tag> [--tag <tag> ...] -- <command...>

Run a configured command or an explicitly tagged ad-hoc argv. The child
command exit code remains authoritative. Arguments after -- belong to the child.
Ad-hoc timeout defaults to 600 seconds; --timeout-sec accepts 1 through 86400.
Repeatable --context-ref attaches opaque correlation refs (up to 16 explicit
refs, merged before ambient AQUARIUM_CONTEXT).
`,
	"summarize": `Usage: gaori summarize [--parser <label>] [--tag <tag> ...] [--context-ref <ref> ...] <raw-log>

Copy and summarize an existing raw log without rerunning its command.
Repeatable --context-ref attaches opaque correlation refs (up to 16 explicit
refs, merged before ambient AQUARIUM_CONTEXT).
`,
	"excerpt": `Usage:
  gaori excerpt [--attempt-id <uuid>] <native-id> <failure-id>
  gaori excerpt --summary <summary.json> <failure-id>

Verify a bounded excerpt by run and failure ID. The local --summary form reads
a bounded regular summary file. Both forms use gaori.excerpt/v1 with --json.
`,
	"clean": `Usage: gaori clean [--scope standalone|scoped|all] [--run-id <id>] (--older-than <Nd> | --all) [--include-incomplete] [--dry-run]

Remove explicitly selected run evidence. Defaults to completed standalone runs.
Use --scope scoped or --scope all with --all for .gaori/runs/scoped/ evidence
(and optional --run-id <id> to restrict the scoped portion). Add
--include-incomplete to remove unlocked incomplete or abandoned runs while
protecting active advisory-locked runs. Use --dry-run first.
`,
	"runs": `Usage: gaori runs <command>

Commands:
  list      List run evidence and optional marker liveness
  show      Inspect a run by native ID
  stats     Derive statistics for one configured command
  estimate  Estimate position from caller-observed elapsed time

Use "gaori help runs <command>" for command details.
`,
	"runs list": `Usage: gaori runs list` + runsListOptionsUsage + `

Report completed standalone evidence by default, newest first. Select scoped
or all evidence with --scope. --run-id requires explicit scoped or all scope
and restricts the scoped portion. --include-running adds cockpit marker
observations. --status matches terminal rows: passed, failed, timed_out,
killed, or internal_error. --context-ref matches one exact recorded ref
(single flag, config-free syntax check).
Page size defaults to 20 and accepts 1 through 50. Use --cursor <token> with
the same selectors to continue. JSON uses gaori.runs-list/v1 with data and
page.next_cursor. Reads no raw logs and creates no artifacts.
`,
	"runs show": `Usage: gaori runs show [--attempt-id <uuid>] <native-id>

Show verified terminal evidence or marker liveness. Use a standalone UTC
timestamp directory name or scoped.<run-id>.<command-id>. JSON uses
gaori.runs-show/v1. Accepts --repo and --json and opens no raw logs.
`,
	"runs stats": `Usage: gaori runs stats <command-id> [--git-revision <full-object-id>] [--include-dirty] [--limit <1..50>]

Derive deterministic statistics from validated completed standalone evidence for
one configured command. The default limit is 20. A revision selector uses clean
samples by default; --include-dirty includes clean and dirty samples for that
same revision. JSON uses gaori.runs-stats/v1. Reads no raw logs, executes
nothing, and creates nothing.
`,
	"runs estimate": `Usage: gaori runs estimate <command-id> --elapsed-ms <1..86400000> [--git-revision <full-object-id>] [--include-dirty] [--limit <1..50>]

Compare positive caller-observed elapsed time with validated successful history
for one configured command. The default limit is 20. JSON uses
gaori.runs-estimate/v1. This command does not observe a live process, execute
anything, or create artifacts.
`,
	"config": `Usage: gaori config check [--sample <raw-log>]

Validate project configuration and stored rules without running commands or creating artifacts.
`,
	"config check": `Usage: gaori config check [--sample <raw-log>]

Validate the selected config and every stored rule. JSON uses
gaori.config-check/v1. Output omits argv and redaction definitions.

--sample <raw-log> additionally reports, per configured redaction pattern, how
many times it matched that log and how many bytes it replaced. Patterns apply in
sequence, so an earlier pattern can leave a later one at zero. Matched text,
surrounding lines, and pattern definitions are never printed. A missing,
unreadable, or non-regular sample fails with exit code 2.
`,
	"parsers": `Usage: gaori parsers <command>

Commands:
  list      List every available parser label
  detect    Report per-label candidates for an existing raw log
  catalog   Print the JSON parser support catalog

Use "gaori help parsers <command>" for command details.
`,
	"parsers list": `Usage: gaori parsers list

List every available parser label in ascending order. JSON uses
gaori.parsers-list/v1. Reads no config and creates nothing.
`,
	"parsers detect": `Usage: gaori parsers detect <raw-log>

Report, for every available parser label, how many candidate failure records it
would extract from one existing raw log and whether that label's own summary
heuristic recognizes the log. Reads no config, applies no project rules, and
creates nothing. JSON uses gaori.parsers-detect/v1. Output carries only label
names, counts, and verdicts, leaving log text local.

Detect reports candidates only. Several labels can legitimately report a
candidate for one log, so it never names a recommended label: select one
explicitly with "--parser <label>" on run or summarize. Exits 0 even when no
label reports a candidate.
`,
	"parsers catalog": `Usage: gaori --json parsers catalog

Print the code-owned parser catalog as gaori.parsers-catalog/v1 with
data.schema_version gaori-parser-catalog.v1. Each available label has one entry
carrying its label, support tier
(supported or experimental), and stable output family, sorted by label in
ascending bytewise order. Requires --json; without it the command fails with
exit code 2 and writes only usage guidance to stderr. Reads no config, executes
no command, selects no parser, and creates nothing. parsers list remains the
availability surface and is unchanged by this catalog.
`,
	"mcp": `Usage: gaori [--repo <path>] [--config <path>] [--output-dir <path>] mcp

Serve session-local asynchronous Gaori run, wait, cancel, and excerpt tools over STDIO MCP.
`,
	"rules": `Usage: gaori rules <command>

Commands:
  list      List project rules
  search    Search project rules
  show      Show one rule
  create    Create a reviewed active rule
  update    Replace an existing rule
  delete    Disable a rule with a reason
  test      Test a stored rule against a raw log
  propose   Create a local rule proposal from verified evidence
  proposals List local rule proposals awaiting review

Use "gaori help rules <command>" for command details.
`,
	"rules list":      "Usage: gaori rules list\n",
	"rules search":    "Usage: gaori rules search [--] <query>\n\nUse -- before a query that is also a Gaori global option name.\n",
	"rules show":      "Usage: gaori rules show (<rule-id> | --proposal <name>)\n",
	"rules proposals": "Usage: gaori rules proposals\n\nList local candidates under .gaori/rule-proposals/. Proposals never participate in\nextraction; promote a reviewed one with \"gaori rules create --file <path>\".\n",
	"rules create":    "Usage: gaori rules create --file <rule.yaml>\n",
	"rules update":    "Usage: gaori rules update <rule-id> --file <rule.yaml>\n",
	"rules delete":    "Usage: gaori rules delete <rule-id> --reason <reason>\n",
	"rules test":      "Usage: gaori rules test --rule <rule-id> --log <raw-log> --expect-span <start:end>\n",
	"rules propose":   "Usage: gaori rules propose (--summary <summary.json> --failure <failure-id> | --tag <tag> [--tag <tag> ...] --parser <parser> --raw-log <raw-log> --span <start:end>)\n",
}
