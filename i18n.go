package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// Resolve preferences lazily and once per command. A redraw may translate
// dozens of strings, and uninstall removes the preference before its receipt.
var savedLanguage = sync.OnceValue(readSavedLanguage)

func readSavedLanguage() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(shareDir(home), "language")
	if !fileExists(path) && fileExists(filepath.Join(oldShareDir(home), "install.json")) {
		path = filepath.Join(oldShareDir(home), "language")
	}
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() <= 3 {
		data, err := os.ReadFile(path)
		if err == nil && (string(data) == "zh\n" || string(data) == "en\n") {
			return string(data[:2])
		}
	}
	return ""
}

var systemLanguage = sync.OnceValue(func() string {
	return detectLanguage(runtime.GOOS, appleLanguage, "/etc")
})

// The interactive installer temporarily overrides even an explicit environment
// preference, without passing that change to child processes.
var installLanguage string

func language() string {
	if installLanguage != "" {
		return installLanguage
	}
	return resolveLanguage(os.Getenv("TMUX_NOTIFY_LANG"), savedLanguage, systemLanguage)
}

func resolveLanguage(override string, saved, detect func() string) string {
	switch value := strings.ToLower(override); value {
	case "":
		if pref := saved(); pref != "" {
			return pref
		}
	case "auto":
	default:
		return localeLanguage(value)
	}
	return detect()
}

func localeLanguage(value string) string {
	if i := strings.IndexAny(value, "_-.@"); i >= 0 {
		value = value[:i]
	}
	if strings.EqualFold(value, "zh") {
		return "zh"
	}
	return "en"
}

func appleLanguage() string {
	raw, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	return firstAppleLanguage(string(raw))
}

func firstAppleLanguage(raw string) string {
	first, _, _ := strings.Cut(raw, ",")
	return strings.Trim(first, "() \t\r\n\"")
}

func preferredLocale(get func(string) string) string {
	for _, value := range strings.Split(get("LANGUAGE"), ":") {
		if value != "" {
			return value
		}
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := get(key); value != "" {
			return value
		}
	}
	return ""
}

func detectLanguage(platform string, apple func() string, etc string) string {
	if platform == "darwin" {
		if value := apple(); value != "" {
			return localeLanguage(value)
		}
	}
	if value := preferredLocale(os.Getenv); value != "" {
		return localeLanguage(value)
	}
	if platform == "linux" {
		// SUSE's shell settings override its system-wide locale.conf.
		for _, name := range []string{"sysconfig/language", "locale.conf", "default/locale", "sysconfig/i18n", "env.d/02locale", "environment"} {
			if value := fileLocale(filepath.Join(etc, name), name == "sysconfig/language"); value != "" {
				return localeLanguage(value)
			}
		}
	}
	return "en"
}

// Only read literal locale assignments. In particular, /etc/environment may
// also contain unrelated settings, and sysconfig files may contain shell code.
var localeAssignment = regexp.MustCompile(`^(?:export[[:space:]]+)?((?:RC_)?(?:LANGUAGE|LC_ALL|LC_MESSAGES|LANG))[[:space:]]*=[[:space:]]*("[a-zA-Z0-9_.@:-]*"|'[a-zA-Z0-9_.@:-]*'|[a-zA-Z0-9_.@:-]*)$`)

func fileLocale(path string, suse bool) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	values := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		match := localeAssignment.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		key := match[1]
		if suse {
			key = strings.TrimPrefix(key, "RC_")
		}
		values[key] = strings.Trim(match[2], "'\"")
	}
	return preferredLocale(func(key string) string { return values[key] })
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
		fmt.Fprintf(flags.Output(), tr("Usage of tmux-ai-notify %s:\n"), name)
		flags.PrintDefaults()
	}
	return flags
}
