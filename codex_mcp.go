package main

import "fmt"

// tmux C returns a one-based row number or zero. Only inspect the rest of
// the form if the cancel hint is visible. No prompt or answer leaves tmux.
const codexMCPFormat = "#{?#{C:esc to cancel}," +
	"#{C/r:^ *Field [1-9][0-9]*/[1-9][0-9]*( [(][1-9][0-9]* required unanswered[)])? *$} " +
	"#{C/r:^ *Server: +[^ ]} " +
	"#{C/r:^ *(› )?1[.] Allow( |$)} " +
	"#{C/r:^ *› [1-5][.] (Allow|Always allow|Deny|Cancel)( |$)} " +
	"#{C/r:^ *(› )?[2-5][.] Cancel( |$)} " +
	"#{C/r:(^ *| +[|] +)(⌃[^ ]+ +)?enter to submit( answer| all)?( +[|] +| *$)} " +
	// Only Esc may follow F6 on the same row. Comparing row numbers
	// alone cannot rule out a reversed submit and decline sequence.
	"#{C/r:(^ *| +[|] +)f6 to decline( +[|] +esc to cancel)? *$} " +
	"#{C/r:(^ *| +[|] +)esc to cancel *$},}"

// Codex wraps the submit, optional navigation, decline and cancel hints
// between shortcuts. Return the last row of a matching form, or zero.
func codexMCPFooter(rows string) int {
	if rows == "" {
		return 0
	}
	var field, server, allow, selected, cancel, submit, decline, esc int
	_, err := fmt.Sscan(rows, &field, &server, &allow, &selected, &cancel, &submit, &decline, &esc)
	if err != nil || field <= 0 || submit <= field || esc < submit {
		return 0
	}
	// Ordinary forms always identify the server and offer F6 to decline.
	if server == field+1 && server < submit && submit <= decline && decline <= submit+2 &&
		decline <= esc && esc <= decline+1 {
		return esc
	}
	// Tool approvals may omit Server. The selection can be on any option
	// from Allow through Cancel, including a persistent choice or Deny.
	if field < allow && allow < cancel && allow <= selected && selected <= cancel &&
		cancel < submit && esc <= submit+1 {
		return esc
	}
	return 0
}
