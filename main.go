package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

//go:embed VERSION
var versionFile string

var appVersion = strings.TrimSpace(versionFile)

const usage = `tmux-ai-notify — monitor foreground AI agents in tmux

  tmux-ai-notify install                             Choose tools and features interactively
  tmux-ai-notify install --agents codex,claude,agy [--tab auto|emoji|dot|color|title|off] [--mouse on|keep] [--desktop on|title|off] [--sessions on|off]
  tmux-ai-notify install --upgrade [--desktop on|title|off] [--sessions on|off] [--dry-run]  Update existing integrations only
  tmux-ai-notify --version                         Show the program version
  tmux-ai-notify uninstall
  tmux-ai-notify codex add NAME [--home DIR] [--dry-run]  Register a Codex launcher
  tmux-ai-notify codex remove NAME [--dry-run]       Unregister a launcher
  tmux-ai-notify codex list                          List launchers and Codex homes
  tmux-ai-notify sessions save | list                Save or list local AI conversations
  tmux-ai-notify sessions restore [--dry-run]        Resume conversations in matching tmux panes
  tmux-ai-notify doctor                              Check Codex aliases, hooks and pane titles
  tmux-ai-notify list [ssh-host ...]                 Show a local or multi-host report
  tmux-ai-notify watch [-notify | -notify-title] [-title] [-tab dot|color|emoji] [-interval 3s] [ssh-host ...]
  tmux-ai-notify status                              Local tmux status line
  tmux-ai-notify snapshot                            Local JSON for SSH
  tmux-ai-notify hooks codex|claude|agy              Print a hook config fragment
  tmux-ai-notify hook codex|claude|agy               Read one hook event on stdin
  tmux-ai-notify demo                                Preview a sample report

Hosts are SSH aliases. Local panes are always included. Put options before hosts.
Press L during setup to switch languages and confirm to save. Override with TMUX_NOTIFY_LANG=en, zh or auto.`

// The popup targets switch-client -c, not a direct write to the tty. Accept
// any terminal attached to this server, including a Linux virtual console.
func chooserClient(ctx context.Context, args []string) (string, error) {
	if len(args) != 1 || args[0] == "" {
		return "", errorf("expected a tmux client tty")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cs, err := clients(ctx)
	if err != nil {
		return "", errorf("list tmux clients: %w", err)
	}
	for _, c := range cs {
		if c.tty == args[0] {
			return c.tty, nil
		}
	}
	return "", errorf("no attached tmux client on %q", args[0])
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "version", "--version", "-V", "-v":
		fmt.Println("tmux-ai-notify", appVersion)
		return nil
	case "help", "-h", "--help":
		fmt.Println(tr(usage))
		return nil
	case "install", "uninstall":
		return setup(ctx, args)
	case "codex":
		return codexCommand(ctx, args[1:])
	case "sessions":
		return sessionsCommand(ctx, args[1:], os.Stdout)
	case "doctor":
		if len(args) != 1 {
			return errorf("unexpected arguments %q", args[1:])
		}
		return doctor(ctx, os.Stdout)
	case "choose":
		// tmux sends SIGHUP when it closes the popup from outside.
		ctx, stop := signal.NotifyContext(ctx, syscall.SIGHUP)
		defer stop()
		client, err := chooserClient(ctx, args[1:])
		if err != nil {
			return err
		}
		return choosePane(ctx, client)
	case "clear-tab":
		if len(args) != 2 {
			return errorf("expected a client tty")
		}
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		clearTab(ctx, args[1])
		return nil
	case "hook", "hooks":
		if len(args) != 2 {
			return errorf("expected an agent: codex, claude or agy")
		}
		if args[0] == "hooks" {
			return hookConfig(args[1], os.Stdout)
		}
		if err := hook(args[1], os.Stdin); err != nil {
			return err
		}
		if args[1] == "agy" {
			// Native hooks expect JSON. Leave tool and permission decisions to agy.
			fmt.Println("{}")
		}
		return nil
	case "snapshot", "status":
		if len(args) != 1 && !(args[0] == "status" && len(args) == 2) {
			return errorf("%s is local only", args[0])
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var s Snapshot
		var animate func()
		var err error
		now := time.Now()
		if len(args) == 2 {
			s, animate, err = clientStatus(ctx, args[1], now)
		} else {
			s, err = local(ctx)
		}
		if args[0] == "status" {
			if err != nil {
				if len(args) == 2 {
					fmt.Println(statusPrefix, "?")
				} else {
					fmt.Println("AI ?")
				}
				return err
			}
			if len(args) == 2 {
				fmt.Println(statusSummary(s, statusFrame(now), os.Getenv("NO_COLOR") == ""))
				if animate != nil {
					animate()
				}
			} else {
				fmt.Println(summary([]machine{{data: s}}))
			}
			return nil
		}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(s)
	case "demo":
		fmt.Print(table([]machine{
			{name: "macbook", data: Snapshot{Panes: []Pane{
				{Session: "api", Window: "1.0", ID: "%2", Agent: "codex", State: "run"},
				{Session: "web", Window: "0.1", ID: "%5", Agent: "claude", State: "done"},
			}}, titles: map[string]string{"%2": tr("API · Check order status"), "%5": tr("Web · Login page")}},
			{name: "dev-box", data: Snapshot{Panes: []Pane{
				{Session: "infra", Window: "2.0", ID: "%2", Agent: "claude", State: "wait"},
				{Session: "agent", Window: "0.0", ID: "%7", Agent: "agy", State: "run"},
			}}},
			{name: "build-box", data: Snapshot{Panes: []Pane{
				{Session: "ci", Window: "3.0", ID: "%4", Agent: "codex", State: "idle"},
			}}},
		}, stdoutStyle()))
		return nil
	case "watch", "list":
		return dashboard(ctx, args)
	default:
		return errorf("unknown command %q\n%s", args[0], tr(usage))
	}
}

func stdoutStyle() reportStyle {
	fd := int(os.Stdout.Fd())
	if !term.IsTerminal(fd) || os.Getenv("TERM") == "dumb" {
		return reportStyle{}
	}
	width, _, _ := term.GetSize(fd)
	return reportStyle{terminal: true, color: os.Getenv("NO_COLOR") == "", width: width}
}

func dashboard(ctx context.Context, args []string) (err error) {
	watch := args[0] == "watch"
	flags := commandFlags(args[0])
	var title, notify, notifyTitle bool
	var tab string
	var interval time.Duration
	if watch {
		flags.BoolVar(&notify, "notify", false, tr("send desktop notifications (outside tmux)"))
		flags.BoolVar(&notifyTitle, "notify-title", false, tr("enable notifications with local task titles"))
		flags.StringVar(&tab, "tab", "", tr("emoji title or iTerm2 color or dot"))
		flags.BoolVar(&title, "title", false, tr("set the terminal tab title (outside tmux)"))
		flags.DurationVar(&interval, "interval", 3*time.Second, tr("delay between polls"))
	}
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if watch && interval < time.Second {
		return errorf("interval must be at least 1s")
	}
	host, _ := os.Hostname()
	names := []string{strings.Split(host, ".")[0]}
	for _, name := range flags.Args() {
		if !destination.MatchString(name) {
			return errorf("invalid SSH host %q", name)
		}
		if !slices.Contains(names[1:], name) {
			names = append(names, name)
		}
	}
	style := stdoutStyle()
	tty := style.terminal
	titleMode := "title"
	if tab == "emoji" {
		title, titleMode, tab = true, "emoji", ""
	} else if tab != "" && tab != "color" && tab != "dot" {
		return errorf("expected -tab color, -tab dot or -tab emoji")
	}
	notify = notify || notifyTitle
	if (title || tab != "" || notify) && (!tty || os.Getenv("TMUX") != "") {
		return errorf("-title, -tab, -notify and -notify-title require a terminal outside tmux")
	}
	lastSignal := ""
	if watch && tty {
		if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
			var restore func() error
			ctx, restore, err = watchKeyboard(ctx, fd)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, restore()) }()
		}
		defer func() {
			if lastSignal != "" {
				fmt.Print(tabSequence(tab, "", ""))
			}
		}()
		fmt.Print("\033[?1049h\033[?25l")
		defer fmt.Print("\033[?25h\033[?1049l")
		if title {
			defer fmt.Print("\033]0;\a")
		}
	}
	var titles *codexTitles
	if tty {
		titles = &codexTitles{}
	}
	var animate func([]machine)
	if title {
		lastTitle := ""
		animate = func(ms []machine) {
			data := tabSequence(titleMode, titleSignal(titleMode, ms), watchTitle(ms, statusFrame(time.Now())))
			if data != lastTitle {
				fmt.Print(data)
				lastTitle = data
			}
		}
	}
	opts := monitorOptions{titles: titles, animate: animate}
	if notify {
		terminal := watchNotificationTerm()
		opts.notify = func(alert desktopAlert, host string, local bool) string {
			return alert.sequence(ctx, host, terminal, local, notifyTitle)
		}
	}
	monitor(ctx, names, interval, opts, func(ms []machine, banner string) {
		var out strings.Builder
		if watch && tty {
			out.WriteString(banner)
			style.width, _, _ = term.GetSize(int(os.Stdout.Fd()))
			// Keep the cursor off the right margin when clearing line tails.
			style.width = max(0, style.width-1)
			signal := tabSignal(ms)
			if tab != "" && signal != lastSignal {
				out.WriteString(tabSequence(tab, signal, ""))
				lastSignal = signal
			}
			if animate != nil {
				animate(ms)
			}
		}
		report := table(ms, style)
		if watch {
			report += fmt.Sprintf(tr("\n%s   refresh %s   Ctrl+C to exit\n"), time.Now().Format("15:04:05"), interval)
			if tty {
				report = watchFrame(report)
			}
		}
		out.WriteString(report)
		fmt.Print(out.String())
	})
	return nil
}

// Watch owns its foreground terminal until exit. Drain keystrokes without
// echoing them or leaving a pasted command for the shell. Raw mode delivers
// Ctrl+C as a byte, so forward it to the same context used by the pollers.
func watchKeyboard(parent context.Context, fd int) (context.Context, func() error, error) {
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	fmt.Print("\033[?2004h")
	go func() {
		defer close(done)
		defer cancel()
		for {
			key, err := pickerKey(ctx, fd)
			if err != nil || key == "\x03" {
				return
			}
		}
	}()
	return ctx, func() error {
		cancel()
		<-done
		fmt.Print("\033[?2004l")
		return errors.Join(flushPickerInput(fd), term.Restore(fd, state))
	}, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		prefix := "tmux-ai-notify:"
		if len(os.Args) > 1 && (os.Args[1] == "install" || os.Args[1] == "uninstall") {
			if out := setupStream(os.Stderr); out.styled {
				prefix = out.paint("1;31", "❌ tmux-ai-notify")
			}
		}
		fmt.Fprintln(os.Stderr, prefix, err)
		os.Exit(1)
	}
}
