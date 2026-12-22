package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// Keep the same precedence and locale matching in the standalone installers.
// Read the environment when rendering, never when building hooks or snapshots.
func language() string {
	for _, key := range []string{"TMUX_NOTIFY_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		value := strings.ToLower(os.Getenv(key))
		if value == "" || key == "TMUX_NOTIFY_LANG" && value == "auto" {
			continue
		}
		if i := strings.IndexAny(value, "_-.@"); i >= 0 {
			value = value[:i]
		}
		if value == "zh" {
			return "zh"
		}
		break
	}
	return "en"
}

// English is both the message key and the fallback for missing translations.
func tr(message string) string {
	if language() == "zh" {
		if translated := chinese[message]; translated != "" {
			return translated
		}
	}
	return message
}

func errorf(format string, args ...any) error {
	return fmt.Errorf(tr(format), args...)
}

func commandFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), tr("Usage of tmux-notify %s:\n"), name)
		flags.PrintDefaults()
	}
	return flags
}
