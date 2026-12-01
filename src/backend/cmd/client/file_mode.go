package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"proxvn/backend/cmd/fileserver"
	"proxvn/backend/internal/tunnel"
)

// runFileShareMode chạy file sharing mode
func runFileShareMode(path, username, password, perms string, opts *client) error {
	// 1. Validate và expand path
	expandedPath := fileserver.ExpandPath(path)
	if !fileserver.PathExists(expandedPath) {
		return fmt.Errorf("đường dẫn không tồn tại: %s", path)
	}

	if !fileserver.IsDirectory(expandedPath) {
		return fmt.Errorf("đường dẫn phải là thư mục: %s", path)
	}

	normalizedPath := fileserver.NormalizePath(expandedPath)
	log.Printf("[FileShare] sharing folder: %s", normalizedPath)

	// 2. Parse permissions
	permissions := fileserver.ParsePermissions(perms)
	log.Printf("[FileShare] permissions: %s (%s)", permissions, permissions.Description())

	// 3. Tạo WebDAV server
	// Fix: Add /webdav prefix so generated XML hrefs are correct for clients like Nautilus
	webdavServer, err := fileserver.NewWebDAVServer(normalizedPath, "/webdav", username, password, permissions)
	if err != nil {
		return fmt.Errorf("không thể tạo WebDAV server: %v", err)
	}
	defer webdavServer.Close()

	// Reserve the socket before starting the HTTP server, so another process
	// cannot claim an ephemeral port between probing it and binding it.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("không tìm được port trống: %v", err)
	}
	defer listener.Close()
	localPort := listener.Addr().(*net.TCPAddr).Port

	// 5. Setup HTTP handlers
	mux := http.NewServeMux()

	// WebDAV endpoint (for mounting as network drive)
	// NOTE: Registering both /webdav and /webdav/ helps avoid redirects that might confuse some clients
	mux.Handle("/webdav", webdavServer)
	mux.Handle("/webdav/", webdavServer)

	// Web UI endpoints
	sessionMgr := webdavServer.GetSessionManager()
	uiHandler := fileserver.NewUIHandler(sessionMgr)
	uiHandler.Perms = permissions
	mux.Handle("/", uiHandler)

	// Start local HTTP server
	localAddr := fmt.Sprintf("127.0.0.1:%d", localPort)
	server := &http.Server{
		Addr:              localAddr,
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	defer server.Close()

	go func() {
		log.Printf("[FileShare] starting local file server on port %d", localPort)
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("[FileShare] local server error: %v", err)
		}
	}()

	log.Printf("[FileShare] local file server started")

	// 6. Get client ID
	hostname, _ := os.Hostname()
	clientID := fmt.Sprintf("fileshare-%s", hostname)

	// 7. Create tunnel client
	// Use HTTP protocol to leverage HTTPS proxy (port 443) which has valid SSL certificate
	// Only fall back to TCP if server doesn't support HTTP proxy
	cl := &client{
		serverAddr:              opts.serverAddr,
		discoveryURL:            opts.discoveryURL,
		disableDefaultDiscovery: opts.disableDefaultDiscovery,
		localAddr:               localAddr,
		clientID:                clientID,
		protocol:                "http",
		uiEnabled:               false,
		insecureSkipVerify:      opts.insecureSkipVerify,
		certFingerprint:         opts.certFingerprint,
		token:                   opts.token,
		subdomain:               opts.subdomain,
		state:                   tunnel.NewStateMachine(),
		ctrlQueue:               tunnel.NewControlMessageQueue(),
	}

	cl.restoreSession()

	// 8. Connect tunnel with reconnection loop
	backoff := 3 * time.Second
	maxBackoff := 30 * time.Second

	for {
		log.Println("[FileShare] opening tunnel")
		if err := cl.connectControl(); err != nil {
			log.Printf("[FileShare] tunnel connection failed: %v", err)
			log.Printf("[FileShare] Retry sau %v...", backoff)
			time.Sleep(backoff)

			// Exponential backoff
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}

		// Reset backoff on success
		backoff = 3 * time.Second

		// 9. Display access information
		displayFileShareInfo(cl.subdomain, cl.baseDomain, cl.publicHost, username, password, permissions, normalizedPath)

		// 10. Keep tunnel running
		if err := cl.receiveLoop(); err != nil {
			log.Printf("[FileShare] tunnel error: %v", err)
		}

		cl.closeControl()
		log.Printf("[FileShare] reconnecting in %v", backoff)
		time.Sleep(backoff)
	}
}

// findFreePort tìm port trống
func findFreePort() (int, error) {
	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()

	addr := listener.Addr().(*net.TCPAddr)
	return addr.Port, nil
}

// displayFileShareInfo prints the access details once the share is online.
func displayFileShareInfo(subdomain, baseDomain, publicHost, username, password string, perms fileserver.Permissions, path string) {
	webUI := fmt.Sprintf("http://%s", publicHost)
	if baseDomain != "" && subdomain != "" {
		webUI = fmt.Sprintf("https://%s.%s", subdomain, baseDomain)
	}
	webdav := webUI + "/webdav"
	const b, d, c, r = "\033[1m", "\033[2m", "\033[96m", "\033[0m"

	fmt.Println()
	fmt.Printf("  %s%s%s\n", b, T("Folder sharing is live", "Chia sẻ thư mục đang hoạt động"), r)
	fmt.Printf("  %s%s%s\n", d, strings.Repeat("─", 60), r)
	fmt.Printf("  %-12s %s%s%s\n", T("Browser", "Trình duyệt"), c+b, webUI, r)
	fmt.Printf("  %-12s %s\n", "WebDAV", webdav)
	fmt.Printf("  %-12s %s\n", T("Username", "Tài khoản"), username)
	fmt.Printf("  %-12s %s\n", T("Password", "Mật khẩu"), password)
	fmt.Printf("  %-12s %s (%s)\n", T("Permissions", "Quyền"), perms, perms.Description())
	fmt.Printf("  %-12s %s\n", T("Folder", "Thư mục"), path)
	fmt.Printf("  %s%s%s\n", d, strings.Repeat("─", 60), r)
	fmt.Println(T("  Mount as a network drive:", "  Gắn thành ổ đĩa mạng:"))
	fmt.Printf("    Windows  net use Z: %s /user:%s %s\n", webdav, username, password)
	fmt.Printf("    macOS    Finder → Go → Connect to Server → %s\n", webdav)
	fmt.Printf("    Linux    sudo mount -t davfs %s /mnt/proxvn\n", webdav)
	fmt.Printf("  %s%s%s\n\n", d, T("Keep this window open to keep sharing. Ctrl+C to stop.", "Giữ cửa sổ này mở để duy trì chia sẻ. Ctrl+C để dừng."), r)
}
