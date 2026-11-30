package main

import (
	"os"
	"strings"
)

// UI language: English by default, Vietnamese when requested.
// Priority: --lang flag > PROXVN_LANG > config "lang" > LC_ALL/LC_MESSAGES/LANG.
var uiLang = "en"

func detectLang(args []string, cfgLang string) string {
	for i, a := range args {
		switch {
		case strings.HasPrefix(a, "--lang="), strings.HasPrefix(a, "-lang="):
			return normLang(a[strings.IndexByte(a, '=')+1:])
		case (a == "--lang" || a == "-lang") && i+1 < len(args):
			return normLang(args[i+1])
		}
	}
	if v := os.Getenv("PROXVN_LANG"); v != "" {
		return normLang(v)
	}
	if cfgLang != "" {
		return normLang(cfgLang)
	}
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return normLang(v)
		}
	}
	return "en"
}

func normLang(v string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(v)), "vi") {
		return "vi"
	}
	return "en"
}

// T returns the message in the active UI language.
func T(en, vi string) string {
	if uiLang == "vi" {
		return vi
	}
	return en
}
