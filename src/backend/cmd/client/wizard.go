package main

import (
	"bufio"
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"
)

// expandSubcommand turns the friendly forms into classic flags:
//
//	proxvn http 3000          → --proto http 3000
//	proxvn tcp 22             → --proto tcp 22
//	proxvn udp 19132          → --proto udp 19132
//	proxvn share ./folder     → --file ./folder
func expandSubcommand(args []string) []string {
	// Flags that consume the next argument when written as "--flag value".
	valueFlags := map[string]bool{
		"server": true, "host": true, "port": true, "id": true, "subdomain": true, "token": true,
		"proto": true, "cert-pin": true, "pin": true, "discovery-url": true, "file": true, "user": true, "pass": true,
		"permissions": true, "config": true, "lang": true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] {
				i++ // skip its value
			}
			continue
		}
		after := args[i+1:]
		before := args[:i]
		switch strings.ToLower(a) {
		case "http", "https", "web":
			return append(append(append([]string{}, before...), "--proto", "http"), after...)
		case "tcp", "ssh", "rdp":
			return append(append(append([]string{}, before...), "--proto", "tcp"), after...)
		case "udp", "game":
			return append(append(append([]string{}, before...), "--proto", "udp"), after...)
		case "share", "file", "files":
			if len(after) > 0 && !strings.HasPrefix(after[0], "-") {
				return append(append(append([]string{}, before...), "--file", after[0]), after[1:]...)
			}
			return append(append(append([]string{}, before...), "--file", "."), after...)
		}
		return args // first positional is a port/host: classic syntax
	}
	return args
}

// runWizard asks a few simple questions (for people who double-click the
// binary or don't know the flags) and returns equivalent arguments.
func runWizard() []string {
	in := bufio.NewReader(os.Stdin)
	ask := func(q, def string) string {
		if def != "" {
			fmt.Printf("%s [%s]: ", q, def)
		} else {
			fmt.Printf("%s: ", q)
		}
		line, _ := in.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			return def
		}
		return line
	}
	askPort := func(q, def string) string {
		for {
			v := ask(q, def)
			if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 65535 {
				return v
			}
			fmt.Println(T("  Port must be a number from 1 to 65535", "  Port phải là số từ 1 đến 65535"))
		}
	}

	fmt.Print("\033[1m\n  ProxVN Tunnel — " + T("share what runs on your computer with the Internet", "đưa ứng dụng trên máy bạn ra Internet") + "\033[0m\n\n")
	fmt.Println(T("  What do you want to share?", "  Bạn muốn chia sẻ gì?"))
	fmt.Println(T("    1) A website / API running on this computer  → get https://xxx.", "    1) Trang web / API đang chạy trên máy  → nhận link https://xxx.") + defaultSiteDomain)
	fmt.Println("    2) SSH · Remote Desktop · Database (TCP)")
	fmt.Println("    3) " + T("Game server", "Game server") + ": Minecraft, Palworld... (UDP)")
	fmt.Println(T("    4) Share a folder in the browser", "    4) Chia sẻ một thư mục qua trình duyệt"))
	fmt.Println()

	choice := ask(T("  Choose 1-4", "  Chọn 1-4"), "1")
	fmt.Println()
	switch choice {
	case "2":
		port := askPort(T("  Service port (SSH=22, RDP=3389, MySQL=3306)", "  Port dịch vụ (SSH=22, RDP=3389, MySQL=3306)"), "22")
		return []string{"--proto", "tcp", port}
	case "3":
		port := askPort(T("  Game port (Minecraft Bedrock=19132, Palworld=8211)", "  Port game (Minecraft Bedrock=19132, Palworld=8211)"), "19132")
		return []string{"--proto", "udp", port}
	case "4":
		dir := ask(T("  Folder to share", "  Đường dẫn thư mục cần chia sẻ"), ".")
		perm := ask(T("  Allow visitors to upload/edit? (y/n)", "  Cho phép người nhận sửa/tải lên? (c/k)"), T("n", "k"))
		p := "r"
		if strings.HasPrefix(strings.ToLower(perm), "c") || strings.HasPrefix(strings.ToLower(perm), "y") {
			p = "rw"
		}
		return []string{"--file", dir, "--permissions", p}
	default:
		port := askPort(T("  Which port is your app on (React/Next=3000, Vite=5173, Laravel=8000)", "  Ứng dụng web chạy ở port nào (React/Next=3000, Vite=5173, Laravel=8000)"), "3000")
		sub := ask(T("  Preferred subdomain (empty = random)", "  Tên miền con mong muốn (bỏ trống = ngẫu nhiên)"), "")
		args := []string{"--proto", "http"}
		if sub = strings.ToLower(strings.TrimSpace(sub)); sub != "" {
			args = append(args, "--subdomain", sub)
		}
		return append(args, port)
	}
}

// randomPassword returns an easy-to-type random password (no look-alikes).
func randomPassword() string {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 10)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[n.Int64()]
	}
	return string(b)
}
