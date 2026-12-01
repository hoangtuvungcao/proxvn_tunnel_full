package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func userConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "proxvn.json"
	}
	return filepath.Join(home, ".proxvn", "config.json")
}

// updateUserConfig merges key=value into ~/.proxvn/config.json (0600).
func updateUserConfig(mut func(m map[string]any)) (string, error) {
	path := userConfigPath()
	m := map[string]any{}
	if b, err := os.ReadFile(path); err == nil { // #nosec G304 -- user's own config
		if err := json.Unmarshal(b, &m); err != nil {
			return path, fmt.Errorf("invalid existing config: %w", err)
		}
		if m == nil {
			return path, fmt.Errorf("existing config must be a JSON object")
		}
	} else if !os.IsNotExist(err) {
		return path, err
	}
	mut(m)
	return path, writePrivateJSON(path, m)
}

func runLogin(args []string) {
	key := ""
	if len(args) > 0 {
		key = strings.TrimSpace(args[0])
	}
	if key == "" {
		fmt.Printf(T("Get your API key at https://%s/console/ (Account), then run:\n  proxvn login <api-key>\n", "Lấy API key tại https://%s/console/ (mục Tài khoản), rồi chạy:\n  proxvn login <api-key>\n"), defaultSiteDomain)
		os.Exit(2)
	}
	path, err := updateUserConfig(func(m map[string]any) { m["token"] = key })
	if err != nil {
		fmt.Fprintf(os.Stderr, T("Could not save config: %v\n", "Không lưu được cấu hình: %v\n"), err)
		os.Exit(1)
	}
	fmt.Printf(T("API key saved to %s\nYour tunnels are now linked to your account (reserved subdomains, higher limits).\n", "Đã lưu API key vào %s\nTừ giờ mọi tunnel sẽ gắn với tài khoản của bạn (tên miền cố định, giới hạn cao hơn).\n"), path)
}

func runLogout() {
	path, err := updateUserConfig(func(m map[string]any) { delete(m, "token") })
	if err != nil {
		fmt.Fprintf(os.Stderr, T("Could not update config: %v\n", "Không cập nhật được cấu hình: %v\n"), err)
		os.Exit(1)
	}
	fmt.Printf(T("Logged out (token removed from %s)\n", "Đã đăng xuất (xóa token khỏi %s)\n"), path)
}

func runSetLang(args []string) {
	if len(args) == 0 {
		fmt.Println("proxvn lang en | proxvn lang vi")
		return
	}
	l := normLang(args[0])
	if _, err := updateUserConfig(func(m map[string]any) { m["lang"] = l }); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	uiLang = l
	fmt.Println(T("Language set to English.", "Đã chuyển sang tiếng Việt."))
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
