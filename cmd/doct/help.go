package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

func commandHelp(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: doct help COMMAND; see doct --help for commands")
	}
	name := args[0]
	topic, ok := helpTopics[name]
	if !ok {
		return fmt.Errorf("unknown help topic %q; see doct --help for commands", name)
	}
	var page strings.Builder
	page.WriteString("Usage:\n")
	for _, block := range [...]string{
		generalHelp, revisionHelp, roundHelp, syncHelp, demoHelp, presentationHelp,
		servingHelp, reviewWorkHelp, workspaceHelp, setupHelp, doctorHelp, mcpHelp, localHelp, sharingHelp,
	} {
		// Each root-help block starts with a heading and a usage list. Stop at
		// the first blank line so examples and prose don't become usage.
		_, lines, _ := strings.Cut(block, "\n")
		matched := false
		for line := range strings.Lines(lines) {
			if line == "\n" {
				break
			}
			if tail, ok := strings.CutPrefix(line, "  doct "); ok {
				word, _, _ := strings.Cut(strings.TrimSuffix(tail, "\n"), " ")
				matched = word == name || name == "version" && word == "--version"
			}
			if matched {
				page.WriteString(line)
			}
		}
	}
	fmt.Fprintf(&page, "\n%s\n\nOutput: %s\n\nExample:\n  %s\n", topic.details, topic.output, topic.example)
	_, err := io.WriteString(out, page.String())
	return err
}

type helpTopic struct {
	details string
	output  string
	example string
}

const (
	documentTarget      = "PATH is a local document or a single-document session URL.\n"
	localMarkdownTarget = "Use a local .md or .markdown file with an initialized adjacent review."
	revisionTarget      = localMarkdownTarget + " Linux or macOS only.\n"
	guardTarget         = "Use the matching control's guard from `doct thread PATH THREAD_ID --json`."
	jsonOutput          = " With --json, prints one JSON object."
	threadOutput        = "Prints the resulting discussion." + jsonOutput
	presentationID      = "Use the exact local presentation ID from `doct sessions`, not a URL or document ID.\n"
)

var helpTopics = map[string]helpTopic{
	"version": {
		"Report the running doct version. Takes no target or options.",
		"Prints one text line: doct VERSION.",
		"doct version",
	},
	"author": {
		"Inspect or change your saved local terminal display name. With no options,\n" +
			"shows the saved name, not the effective author or authenticated identity.",
		"Prints the saved name or says it is unset." + jsonOutput,
		"doct author --json",
	},
	"tui": {
		documentTarget + "Open the interactive terminal reader. Press ? for keys or q to quit.\n" +
			"Repeat --asset only for local images, relative to the document.",
		"Interactive terminal UI; no JSON mode.",
		"doct tui plan.md",
	},
	"read": {
		documentTarget + "Put --json before PATH. This command does not read stdin.",
		"Writes the exact source bytes by default. With --json, prints one object\n" +
			"with path, revision, and markdown.",
		"doct read --json plan.md",
	},
	"artifacts": {
		documentTarget + "List targets for artifact comments. To verify images, repeat --asset\n" +
			"for local paths relative to the document. URLs use the listener's grants.",
		"Prints an artifact inventory. Use --json for one object with targets\n" +
			"and snapshot identifiers for `doct comment --target`.",
		"doct artifacts plan.md --json",
	},
	"questions": {
		documentTarget + "Inspect design questions and visible answers without submitting feedback.\n" +
			"A stale answer represents the choice made on an earlier snapshot.",
		"Prints the question and answer inventory." + jsonOutput,
		"doct questions plan.md --json",
	},
	"search": {
		documentTarget + "Use --query for literal, case-insensitive text. Filters limit results to\n" +
			"discussions; --author matches an exact participant or creator name.",
		"Prints matching source ranges and discussions." + jsonOutput,
		"doct search plan.md --query database --json",
	},
	"init": {
		"PATH is a local document or a single-document session URL from `doct serve`.\n" +
			"Presentation URLs already have a bound review and don't support `init`.\n" +
			"Start an empty review or keep the existing one. On a protected session,\n" +
			"initialization requires editor access. --revision REV checks the source.",
		"Prints review identity and revision." + jsonOutput,
		"doct init plan.md",
	},
	"highlight": {
		documentTarget + "Start a thread without a message. Quote the exact source; for repeated\n" +
			"text give a zero-based UTF-8 byte offset. --revision REV checks the source.",
		threadOutput,
		"doct highlight plan.md --quote 'Use one database'",
	},
	"comment": {
		documentTarget + "Post a new thread immediately. Quote exact source; use a zero-based UTF-8\n" +
			"byte offset for repeated text. --revision REV checks the source. For an\n" +
			"artifact, use --target instead of --quote/--start. Take the target object,\n" +
			"revision, document ID ('' if uninitialized), and required URL instance\n" +
			"from the same `doct artifacts PATH --json` result. Omit --instance locally.\n" +
			"Repeat --asset only for local images relative to the document.",
		threadOutput,
		"doct comment plan.md --quote 'Use one database' --body 'Who coordinates writes?' --json",
	},
	"threads": {
		documentTarget + "List visible discussions in creation order. Repeat --asset only for local\n" +
			"images relative to the document.",
		"Prints a discussion list." + jsonOutput,
		"doct threads plan.md --open --json",
	},
	"thread": {
		documentTarget + "ID is the exact thread ID from `doct threads`, not a message ID. Repeat\n" +
			"--asset only for local images relative to the document.",
		"Prints messages, placement, and controls." + jsonOutput,
		"doct thread plan.md \"$thread_id\" --json",
	},
	"reply": {
		documentTarget + "ID is an open thread's ID. The reply posts immediately. On local Markdown\n" +
			"or HTML files, a guarded reply needs --guard and --revision from the same thread\n" +
			"inspection and exactly one body input. --body-stdin reads through EOF.\n" +
			"A plain --body reply can also check the source with --revision REV alone.",
		threadOutput,
		"doct reply plan.md \"$thread_id\" --body 'Each worker owns its writes.' --json",
	},
	"resolve": {
		documentTarget + "ID is the thread ID from `doct threads`. Mark the discussion resolved\n" +
			"without deleting it. --revision REV checks the source.",
		threadOutput,
		"doct resolve plan.md \"$thread_id\"",
	},
	"reopen": {
		documentTarget + "ID is the thread ID from `doct threads --resolved`. Reopen that discussion.\n" +
			"--revision REV checks the source.",
		threadOutput,
		"doct reopen plan.md \"$thread_id\"",
	},
	"reattach-candidates": {
		documentTarget + "ID is a text thread's ID. Inspect exact copies of its quote without\n" +
			"moving the thread. If there are more matches, use the returned start,\n" +
			"revision and cursor together. A match is not proof of placement.",
		"Prints the current revision, byte ranges, context and any continuation." + jsonOutput,
		"doct reattach-candidates plan.md \"$thread_id\" --json",
	},
	"reattach": {
		documentTarget + "ID is a text thread's ID. Select new exact source text without changing\n" +
			"the messages or status. For repeated text, pass a zero-based UTF-8 byte\n" +
			"offset. --revision REV checks the source.",
		threadOutput,
		"doct reattach plan.md \"$thread_id\" --quote 'Each worker owns its writes'",
	},
	"link": {
		documentTarget + "Use a message ID from `doct thread`, not a thread ID.",
		"Prints a message URL for a session or a portable fragment for a file." + jsonOutput,
		"doct link plan.md \"$message_id\"",
	},
	"edit": {
		"With no MESSAGE_ID, open the interactive Markdown editor for a local file\n" +
			"with an initialized adjacent review (Linux or macOS). Only this form\n" +
			"accepts --asset. Ctrl+S saves; Ctrl+Q quits.\n" +
			"With MESSAGE_ID immediately after PATH, edit one message on a local file\n" +
			"or single-document session URL. " + guardTarget + "\n" +
			"--revision REV checks the source. This form doesn't edit the Markdown.",
		"Interactive UI for source editing. Message editing prints the resulting\n" +
			"discussion, or one JSON object with --json.",
		"doct edit plan.md\n" +
			"  doct edit plan.md \"$message_id\" --body 'Corrected text.' --guard \"$message_guard\" --json",
	},
	"delete": {
		documentTarget + "Withdraw one message, not the thread. --revision REV checks the source.\n" +
			guardTarget,
		threadOutput,
		"doct delete plan.md \"$message_id\" --guard \"$message_guard\"",
	},
	"unhighlight": {
		documentTarget + "Remove the mark without withdrawing the discussion.\n" +
			guardTarget + "\n--revision REV checks the source.",
		threadOutput,
		"doct unhighlight plan.md \"$thread_id\" --guard \"$thread_guard\"",
	},
	"delete-thread": {
		documentTarget + "Hide a whole discussion and its messages. Decide pending proposals first.\n" +
			guardTarget + "\n--revision REV checks the source.",
		"Prints a deletion receipt. Use `doct trash` for recovery controls." + jsonOutput,
		"doct delete-thread plan.md \"$thread_id\" --guard \"$thread_guard\"",
	},
	"trash": {
		documentTarget + "Inspect recoverable deleted threads without revealing retained text.",
		"Prints deleted thread IDs and recovery controls." + jsonOutput,
		"doct trash plan.md --json",
	},
	"undo": {
		documentTarget + "ID is a message or thread ID. Use the guard and undo action ID from the\n" +
			"same target's control in `doct thread` or `doct trash`.\n" +
			"--revision REV checks the source.",
		threadOutput,
		"doct undo plan.md \"$target_id\" --guard \"$target_guard\" --undo \"$action_id\"",
	},
	"outline": {
		documentTarget + "List headings with section IDs for `doct section`.",
		"Prints headings and UTF-8 byte ranges." + jsonOutput,
		"doct outline plan.md --json",
	},
	"section": {
		documentTarget + "ID is a section ID from `doct outline`. Includes nested headings.",
		"Writes the exact section bytes, or one JSON object with --json.",
		"doct section plan.md \"$section_id\"",
	},
	"changes": {
		documentTarget + "Use --since with the cursor from an earlier `doct changes` or watch event.",
		"Prints a one-shot change report and its cursor." + jsonOutput,
		"doct changes plan.md --json",
	},
	"watch": {
		documentTarget + "Use --since with the cursor from an earlier `doct changes` or watch event.\n" +
			"Press Ctrl-C to stop.",
		"Requires --json. Streams newline-delimited JSON: an initial snapshot unless\n" +
			"you pass --since, then deltas between observed snapshots. Multiple saves can\n" +
			"appear in one delta; this is not an edit log.",
		"doct watch plan.md --json",
	},
	"suggest": {
		documentTarget + "Use a text thread ID. Propose replacement text, or use --with '' to propose\n" +
			"deletion. This does not edit the source. Optional --revision REV and\n" +
			"--guard TOKEN check the source and thread respectively.",
		"Prints the proposal and diff." + jsonOutput,
		"doct suggest plan.md \"$thread_id\" --with 'Use one database per worker.'",
	},
	"accept": {
		documentTarget + "Use a suggestion ID from `doct thread`. Applies the proposed source edit.\n" +
			"Remote acceptance requires protected HTTPS and a named human editor with\n" +
			"source_write. Pass --revision REV and --guard TOKEN from the inspected\n" +
			"thread on a URL. They're optional checks for direct local files.",
		"Prints the suggestion decision." + jsonOutput,
		"doct accept plan.md \"$suggestion_id\" --revision \"$rev\" --guard \"$thread_guard\"",
	},
	"reject": {
		documentTarget + "Use a suggestion ID from `doct thread`. Reject the proposal without editing\n" +
			"source. Optional --revision REV and --guard TOKEN check the source and thread.",
		"Prints the suggestion decision." + jsonOutput,
		"doct reject plan.md \"$suggestion_id\"",
	},
	"assign": {
		documentTarget + "Use a thread ID and a handle without @. Optional --revision REV and\n" +
			"--guard TOKEN check the source and thread respectively.",
		threadOutput,
		"doct assign plan.md \"$thread_id\" --to Sam",
	},
	"unassign": {
		documentTarget + "Use a thread ID. Clear its assignment without changing the discussion\n" +
			"status. Optional --revision REV and --guard TOKEN check the source and thread.",
		threadOutput,
		"doct unassign plan.md \"$thread_id\"",
	},
	"inbox": {
		documentTarget + "List open assignments and @mentions for the specified handle (omit @ in\n" +
			"--as). For a workspace, use `doct workspace ROOT|ORIGIN inbox`.",
		"Prints the selected inbox." + jsonOutput,
		"doct inbox plan.md --as Sam --json",
	},
	"request": {
		documentTarget + "Ask a named reviewer a question on a text thread. Use a handle without @.\n" +
			"Optional --revision REV and --guard TOKEN check the source and thread.",
		threadOutput,
		"doct request plan.md \"$thread_id\" --to Sam --body 'Can you verify this change?'",
	},
	"complete": {
		documentTarget + "Use the request message ID from `doct thread`, not the thread ID. Only the\n" +
			"named reviewer can respond. Pass the reviewed source revision and evidence;\n" +
			"optional --guard TOKEN checks the thread. This does not resolve it or edit source.",
		threadOutput,
		"doct complete plan.md \"$request_id\" --body 'Checked the retry behavior.' --revision \"$rev\" --author Sam",
	},
	"approve": {
		documentTarget + "Use the request message ID from `doct thread`, not the thread ID. Only the\n" +
			"named reviewer can approve. Pass the reviewed source revision and evidence;\n" +
			"optional --guard TOKEN checks the thread. This does not resolve it or apply edits.",
		threadOutput,
		"doct approve plan.md \"$request_id\" --body 'Verified the retry limits.' --revision \"$rev\" --author Sam",
	},
	"address": {
		documentTarget + "Report evidence that feedback was addressed. Use the message ID of a\n" +
			"visible comment, ordinary reply, or review request on an open thread.\n" +
			"Pass the inspected thread's revision and guard. Provide exactly one body\n" +
			"input. Optionally use a same-thread suggestion ID or both UTF-8\n" +
			"byte offsets (end exclusive). This does not approve, resolve, or edit source.",
		threadOutput,
		"doct address plan.md \"$thread_id\" --message \"$message_id\" --revision \"$rev\" \\\n" +
			"    --guard \"$thread_guard\" --body 'Documented the retry limit.'",
	},
	"summary": {
		documentTarget + "Inspect current and stale review work, including what remains per thread.",
		"Prints a review summary." + jsonOutput,
		"doct summary plan.md --json",
	},
	"notifications": {
		documentTarget + "Use a handle without @. Inspect assignments, mentions, requests,\n" +
			"responses, and replies for that reviewer.",
		"Prints the selected notifications." + jsonOutput,
		"doct notifications plan.md --as Sam --json",
	},
	"reference": {
		localMarkdownTarget + "\nUse a thread ID from `doct threads`. The token grants no access.\n" +
			"Inspect the selection with `doct follow` before sharing it.",
		"Prints exactly one doct:v1: token followed by a newline; no JSON mode.",
		"doct reference plan.md \"$thread_id\"",
	},
	"follow": {
		localMarkdownTarget + "\nREF is just the doct:v1: token from `doct reference`, not a URL or\n" +
			"workspace fragment. The local review, revision, and selection must match.",
		"Prints the matching discussion." + jsonOutput,
		"doct follow plan.md \"$ref\" --json",
	},
	"purge": {
		"Use a local document, not a URL. ID identifies one message or deleted\n" +
			"thread. First preview the removal. --confirm with the preview's guard\n" +
			"permanently removes retained recovery data. --revision REV checks the source.",
		"Prints a preview and guard, or a confirmation receipt." + jsonOutput,
		"doct purge plan.md \"$target_id\" --json",
	},
	"checkpoint": {
		revisionTarget + "Record the current source. Repeat --asset for approved image paths\n" +
			"relative to the file.",
		"Prints the checkpoint entry, including its full version ID." + jsonOutput,
		"doct checkpoint plan.md --json",
	},
	"history": {
		revisionTarget + "List private checkpoints and their storage location.",
		"Prints entries in recording order." + jsonOutput,
		"doct history plan.md --json",
	},
	"show": {
		revisionTarget + "VERSION is the full entry ID from `doct history`, or current for the file on disk.",
		"Prints the source with terminal controls escaped, or one JSON object\n" +
			"with exact Markdown when using --json.",
		"doct show plan.md current --json",
	},
	"compare": {
		revisionTarget + "FROM and TO are full entry IDs from `doct history` or current for the file\n" +
			"on disk. --asset is available only when a side is current.",
		"Prints a comparison, or one object with --json. --html -o NEW.html instead\n" +
			"writes a sensitive standalone report to a new file and prints a receipt.",
		"doct compare plan.md \"$entry_id\" current --json",
	},
	"restore": {
		revisionTarget + "Use a full entry ID from `doct history`. Preview before replacing the\n" +
			"Markdown. Repeat the same image grants and pass the preview's guard to\n" +
			"confirm. Images and discussion are not restored.",
		"Prints a restore preview or a receipt." + jsonOutput,
		"doct restore plan.md \"$entry_id\" --json",
	},
	"round": {
		"Use a local .md or .markdown file (Linux or macOS); an adjacent review is\n" +
			"optional. --as selects your exact, case-sensitive pass handle. Preview\n" +
			"before recording a pass with the preview's guard and identical asset grants.",
		"Prints a pass comparison or mark receipt, or one object with --json.\n" +
			"--html -o NEW.html writes a sensitive preview report to a new file.",
		"doct round plan.md --as Sam --json",
	},
	"sync": {
		"Use local Markdown and its adjacent review (Linux or macOS), not a URL or\n" +
			"workspace. HUB is the initialized original; checkout puts WORK in new DIR.\n" +
			"Preview is read-only. Defer or apply uses the full plan ID from preview.\n" +
			"Recover is for interrupted operations: stop writers and leave both copies in place.",
		"Prints the checkout, plan, or operation result." + jsonOutput,
		"doct sync preview offline/plan.md plan.md --json",
	},
	"demo": {
		"Start a temporary presentation of a built-in sample on Linux or macOS.\n" +
			"Markdown is the default. Use --html for the browser report walkthrough.\n" +
			"No target or stdin. Anyone who can reach the loopback port can participate;\n" +
			"don't forward it. Press Ctrl-C to stop serving.",
		"Prints a browser URL and a terminal command. With --json, stdout contains\n" +
			"one review.ready object followed by a newline; read it before exit.",
		"doct demo --html --json",
	},
	"present": {
		"Present a local .md, .markdown, .html, or .htm file in the foreground (Linux or macOS).\n" +
			"Omit FILE or use - to read Markdown from stdin to EOF. HTML is passive.\n" +
			"Repeat --asset for local images relative to a file presented in place.\n" +
			"Anyone who can reach the default loopback port can participate; don't forward it.\n" +
			protectedPresentationHelp + "\n" +
			"With a file, --temporary saves a private copy of the source, not the original\n" +
			"discussion. The copy and its new discussion stay on disk after finish or exit.\n" +
			"Temporary reviews don't expire. To permanently delete one, stop serving it,\n" +
			"run `doct archive REVIEW_ID`, check `doct sessions`, then run `doct cleanup REVIEW_ID`.",
		"Prints readiness before exit. With --json, the first line is a review.ready\n" +
			"object. --wait also streams feedback and exits after finish, using one\n" +
			"object per line with --json. Protected readiness omits the terminal command.",
		"doct present plan.md --temporary --json",
	},
	"resume": {
		presentationID + "Resume foreground serving on Linux or macOS. Repeat --asset to show\n" +
			"images in an in-place review; grants are not inherited.\n" +
			protectedPresentationHelp,
		"Prints readiness before exit. With --json, the first line is a review.ready\n" +
			"object. --wait also streams feedback and exits after finish, using one\n" +
			"object per line with --json. Protected readiness omits the terminal command.",
		"doct resume \"$review_id\" --json",
	},
	"feedback": {
		presentationID + "Read submitted feedback after the given cursor (initially 0). Poll once by\n" +
			"default or use --wait; --timeout applies only to a wait. Only in-place\n" +
			"reviews support --asset, which verifies Markdown image regions.",
		"Prints feedback and a cursor, or one JSON object with --json. Timeout and\n" +
			"cancellation exit 124 and 130 respectively; neither means finish.",
		"doct feedback \"$review_id\" --after 0 --json",
	},
	"sessions": {
		"List saved local presentations. Takes no target; does not query a session URL.",
		"Prints one line per review, or one JSON object with a sessions array.",
		"doct sessions --json",
	},
	"archive": {
		presentationID + "Stop serving first. Archive its record without discarding the files.",
		"Prints the archived review record." + jsonOutput,
		"doct archive \"$review_id\" --json",
	},
	"promote": {
		presentationID + "Stop serving first. Save a temporary review and its discussion to NEW_DIR,\n" +
			"which must not exist.",
		"Prints the promoted review record." + jsonOutput,
		"doct promote \"$review_id\" saved-review --json",
	},
	"cleanup": {
		presentationID + "Stop serving and archive first. Permanently delete only the selected\n" +
			"archived temporary review.",
		"Prints a cleanup receipt." + jsonOutput,
		"doct cleanup \"$archived_temporary_review_id\" --json",
	},
	"serve": {
		"Use a local Markdown or HTML file, not a URL. Repeat --asset for local\n" +
			"images relative to the document. Loopback HTTP has no authentication;\n" +
			"don't forward it. Sharing beyond loopback requires HTTPS and a private\n" +
			"access file. Press Ctrl-C to stop.",
		"Prints the session URL at startup, then serves in the foreground; no JSON mode.",
		"doct serve plan.md --addr 127.0.0.1:0",
	},
	"workspace": {
		"Pass ROOT (a local workspace directory) or ORIGIN (the workspace session\n" +
			"root URL) before the workspace command. Init, migrate, and serve take ROOT\n" +
			"only. Initialize each root-relative file with `doct init` before workspace\n" +
			"init. After `doc ID`, give a document review command without PATH. Get\n" +
			"the exact document ID from `list`; don't use a path or a prefix. For artifact\n" +
			"comments, `doc ID` supplies the document binding: omit --expected-document-id.\n" +
			"Take --target and --revision from `doc ID artifacts --json`. For a workspace\n" +
			"URL, also pass --instance from the same result.\n" +
			"There is no per-document init, purge, file sharing, or source editor launch.\n" +
			"Link and follow use workspace fragments, not doct:v1: review references.\n" +
			"Local or open inbox needs --as; protected inbox uses the login. MCP needs\n" +
			"an explicit document allowlist and requires HTTPS for remote access.",
		"Queries print human-readable results, or one JSON object with --json.\n" +
			"Document commands keep their usual output modes with PATH omitted, e.g.\n" +
			"`doc ID read --json`. Serve prints a URL, tui opens an interactive reader,\n" +
			"and mcp speaks MCP over stdio.",
		"doct workspace . list --json\n  doct workspace . doc \"$document_id\" read --json",
	},
	"setup": {
		"Install, inspect, or uninstall the bundled skill in one local skills\n" +
			"directory (Linux or macOS). Default: $HOME/.agents/skills. Use --host\n" +
			"claude for $HOME/.claude/skills, or select a physical --skills-dir instead.",
		"Prints the selected path and installation status." + jsonOutput,
		"doct setup status --host codex --json",
	},
	"doctor": {
		"Check the running executable and one local skill directory without writing\n" +
			"files (Linux or macOS). Use the same --host or --skills-dir as `doct setup`.",
		"Prints executable, version, skill path, status, and next step." + jsonOutput,
		"doct doctor --host codex --json",
	},
	"mcp": {
		"Use one local document or a protected single-document HTTPS session with\n" +
			"matching agent credentials. Configure the command in an MCP client. A\n" +
			"local --review ID enables read-only feedback polling for that presentation.\n" +
			"Local assets are relative to the document. --role can't expand a remote grant.",
		"MCP protocol over stdin and stdout; no human report or --json flag.",
		"doct mcp plan.md --as Sam --role reader",
	},
	"pack": {
		"Pack a local document into a new archive. Repeat --asset for files relative\n" +
			"to the document. --with-discussions includes current discussions, not\n" +
			"recovery data; quotes may expose text no longer in the document.",
		"Writes the archive and prints its path; no JSON mode.",
		"doct pack plan.md -o plan.doct",
	},
	"unpack": {
		"Unpack a local .doct archive into a directory that doesn't exist yet\n" +
			"(Linux or macOS). It does not grant access to extracted images.",
		"Writes the extracted files and prints the output directory; no JSON mode.",
		"doct unpack plan.doct -o unpacked-plan",
	},
	"export": {
		"Use a local Markdown or HTML file and a new HTML output path. Repeat\n" +
			"--asset for approved images relative to the source. Discussions\n" +
			"are omitted unless you opt in with --with-discussions.",
		"Writes standalone HTML and prints a receipt; no JSON mode.",
		"doct export plan.md --html -o plan.html",
	},
	"merge": {
		"Use three local discussion sidecars, not source documents. Only a clean\n" +
			"merge replaces OURS. Conflicts leave the files unchanged and exit nonzero.",
		"No stdout on success; diagnostics go to stderr.",
		"doct merge base.doct.json ours-copy.doct.json theirs.doct.json",
	},
}
