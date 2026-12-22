package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A read receipt applies only to the Stop event displayed at selection time.
// In particular, never overwrite the live hook state with "idle".
func markRead(ctx context.Context, p Pane) string {
	if p.State != "done" {
		return tr("Only DONE can be marked as read")
	}
	if p.completion == "" {
		return tr("No matching completion event. Check the hooks.")
	}
	ok, err := writeReceipt(ctx, p, p.ID, "1")
	if err != nil {
		return tr("Could not mark as read. Check that the pane still exists.")
	}
	if !ok {
		return tr("Read status changed. Skipped this update.")
	}
	return tr("Marked this completion as read")
}

var receiptDigest = regexp.MustCompile("^[0-9a-f]{64}$")

// Compare and write in the same tmux command queue. Another client may have
// acknowledged this same Stop (idempotent) or a newer one (leave it alone).
func writeReceipt(ctx context.Context, p Pane, target, guard string) (bool, error) {
	if !paneID.MatchString(p.ID) || !receiptDigest.MatchString(p.completion) ||
		p.receipt != "" && !receiptDigest.MatchString(p.receipt) {
		return false, errorf("invalid read receipt")
	}
	guard = fmt.Sprintf("#{&&:%s,#{||:#{==:#{@tn_read},%s},#{==:#{@tn_read},%s}}}", guard, p.receipt, p.completion)
	action := "set-option -p -t " + p.ID + " @tn_read " + p.completion
	out, err := tmux(ctx, "if-shell", "-F", "-t", target, guard, action, "display-message -p changed")
	return err == nil && len(out) == 0, err
}

type viewer struct {
	pane, stay, window string
	timeout, interval  time.Duration
	hooksShadowed      bool
}

// A local hook array can hide the entire global array, even when the
// indices differ. Compare the effective commands with our saved commands
// inside tmux. Only the result, never a user's hook text, enters the TSV.
// Empty means disabled globally, 0 means the client's hooks are unreliable.
var autoReadFormat = func() string {
	var checks strings.Builder
	for _, name := range focusHookNames {
		fmt.Fprintf(&checks, "#{?@tn_hook_%[1]s,#{==:#{%[1]s[73462]},#{@tn_hook_%[1]s}},0}", name)
	}
	return "#{?@tn_auto_read,#{==:" + checks.String() + "," + strings.Repeat("1", len(focusHookNames)) + "},}"
}()

func focusedViewer(f []string) viewer {
	if len(f) == 17 && f[13] == "0" {
		return viewer{hooksShadowed: true}
	}
	// A popup can leave the client focused while the pane loses focus.
	if len(f) != 17 || f[3] != "0" || !paneID.MatchString(f[8]) || f[9] != "1" ||
		f[12] == "out" || f[13] != "1" || f[14] != "0" {
		return viewer{}
	}
	// list-clients reports the window's default pane for active-pane clients.
	flags := strings.Split(f[10], ",")
	if !slices.Contains(flags, "focused") || slices.Contains(flags, "active-pane") {
		return viewer{}
	}
	seconds := 10
	if f[11] != "" {
		n, err := strconv.ParseInt(f[11], 10, 32)
		if err != nil || n <= 0 {
			return viewer{}
		}
		seconds = int(n)
	}
	interval, err := strconv.ParseUint(f[15], 10, 32)
	if err != nil {
		interval = 0
	}
	return viewer{
		pane: f[8], stay: f[12], window: f[16],
		timeout:  time.Duration(seconds) * time.Second,
		interval: time.Duration(interval) * time.Second,
	}
}

// Only interpolate constrained values in the tmux comparison and action.
var viewerTTY = regexp.MustCompile("^/dev/[a-zA-Z0-9/_-]+$")
var viewRecord = regexp.MustCompile("^(in|[0-9]+(-[0-9]+)?:[0-9a-f]{64}:[0-9]+:[0-9]+)$")

// Another client may keep the pane focused while this client uses the
// chooser. Reset only its timer and block status jobs until the chooser exits.
func pauseForChooser(ctx context.Context, tty string) func() {
	if !viewerTTY.MatchString(tty) {
		return func() {}
	}
	view, popup := "@tn_view_"+tty, "@tn_popup_"+tty
	owner := strconv.Itoa(os.Getpid())
	_, err := tmux(ctx, "if-shell", "-F", "#{@tn_auto_read}",
		"set-option -g "+popup+" "+owner+" ; set-option -gF "+view+" '#{?"+view+",in,}'")
	if err != nil {
		return func() {}
	}
	return func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_, _ = tmux(cleanup, "if-shell", "-F", "#{==:#{"+popup+"},"+owner+"}", "set-option -gu "+popup)
	}
}

// Treat a missed sequence of status polls (sleep, disconnect, etc.) as
// interrupted viewing. Never accumulate time across separate visits.
func viewProgress(prev, stay, completion string, now time.Time, timeout, interval time.Duration) (string, bool) {
	// The last stored poll may lag by up to the write throttle below.
	// Allow one more session refresh plus a second of scheduling jitter.
	const throttle = 3 * time.Second
	maxGap := max(2*time.Second, interval) + throttle + time.Second
	start := now.UnixMilli()
	parts := strings.Split(prev, ":")
	if len(parts) == 4 && parts[0] == stay && parts[1] == completion {
		first, e1 := strconv.ParseInt(parts[2], 10, 64)
		last, e2 := strconv.ParseInt(parts[3], 10, 64)
		if e1 == nil && e2 == nil && first > 0 && first <= last && last <= start && start-last <= maxGap.Milliseconds() {
			// Avoid forcing tmux to redraw the status line on every poll.
			if start-last < throttle.Milliseconds() && start-first < timeout.Milliseconds() {
				return prev, false
			}
			start = first
		}
	}
	return fmt.Sprintf("%s:%s:%d:%d", stay, completion, start, now.UnixMilli()), timeout > 0 && now.UnixMilli()-start >= timeout.Milliseconds()
}

func observeDone(ctx context.Context, c tabClient, s Snapshot, now time.Time) {
	v := c.viewer
	if !viewerTTY.MatchString(c.tty) {
		return
	}
	key := "@tn_view_" + c.tty
	if v.hooksShadowed {
		// A focus-out may have been missed. Require a fresh terminal
		// focus-in before resuming, without disturbing any other client.
		_, _ = tmux(ctx, "if-shell", "-F", "-t", c.session+":",
			"#{&&:#{==:"+autoReadFormat+",0},#{"+key+"}}", "set-option -gu "+key)
		return
	}
	if v.timeout <= 0 {
		return
	}
	for i, p := range s.Panes {
		if p.ID != v.pane || p.State != "done" || p.completion == "" {
			continue
		}
		raw, err := tmux(ctx, "show-options", "-gqv", key)
		prev := strings.TrimSuffix(string(raw), "\n")
		if err != nil || !viewRecord.MatchString(prev) {
			return // No actual focus-in received for this terminal.
		}
		observedStay := v.stay
		if observedStay == "" {
			// Mode and focus hooks invalidate this even between polls.
			v.stay = strconv.FormatInt(now.UnixNano(), 10)
		}
		if _, err := strconv.ParseUint(v.stay, 10, 64); err != nil {
			return
		}
		// The pane is shared across linked windows, the window selection
		// belongs to this session. Both must stay unchanged throughout.
		stay := v.stay
		if v.window != "" {
			if _, err := strconv.ParseUint(v.window, 10, 64); err != nil {
				return
			}
			stay += "-" + v.window
		}
		next, read := viewProgress(prev, stay, p.completion, now, v.timeout, v.interval)
		if next == prev && !read {
			return
		}
		// Target the session's current pane so a linked pane cannot pick
		// a different session when checking for changes in the server queue.
		guard := fmt.Sprintf("#{==:#{pane_id}/#{pane_in_mode}/#{@tn_stay}/#{@tn_window}/#{@tn_popup_%s}/#{%s},%s/0/%s/%s//%s}", c.tty, key, p.ID, observedStay, v.window, prev)
		guard = "#{&&:" + autoReadFormat + "," + guard + "}"
		if !read {
			action := "set-option -g " + key + " " + next
			if observedStay == "" {
				// Guard both writes so an in-flight poll cannot recreate
				// timers after a reload into manual mode.
				action = "set-option -po -t " + p.ID + " @tn_stay " + v.stay + " ; " + action
			}
			_, _ = tmux(ctx, "if-shell", "-F", "-t", c.session+":", guard, action)
			return
		}
		if ok, _ := writeReceipt(ctx, p, c.session+":", guard); ok {
			s.Panes[i].State = "idle"
		}
		return
	}
}
