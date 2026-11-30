<p align="center"><img src="src/frontend/assets/img/icon-192.png" width="88" alt="ProxVN"></p>
<h1 align="center">ProxVN</h1>
<p align="center"><b>Giải pháp thay thế ngrok miễn phí và ổn định.</b><br>Đưa localhost ra Internet qua HTTPS, TCP, UDP — một file chạy duy nhất, không cần đăng ký.</p>
<p align="center"><a href="https://proxvn.io.vn/vi/">Website</a> · <a href="https://proxvn.io.vn/vi/docs/">Tài liệu</a> · <a href="https://proxvn.io.vn/vi/download">Tải về</a> · <a href="https://proxvn.io.vn/console/">Console</a> · <a href="README.md">English</a></p>

---

## Bắt đầu nhanh

```bash
# Linux / macOS / Android (Termux)
curl -fsSL https://proxvn.io.vn/install.sh | sh

# Windows (PowerShell)
irm https://proxvn.io.vn/install.ps1 | iex
```

```bash
proxvn                      # hỏi từng bước, không cần nhớ tham số
proxvn http 3000            # → https://<id>.proxvn.io.vn
proxvn http 3000 --subdomain myshop
proxvn tcp 22               # SSH / RDP / database → tunnel.proxvn.io.vn:<port>
proxvn udp 19132            # server game
proxvn share ./thu-muc      # chia sẻ thư mục có mật khẩu (web + WebDAV)
proxvn login <api-key>      # gắn tunnel với tài khoản (giữ tên miền cố định)
proxvn mcp                  # MCP server cho Claude Code, Cursor…
proxvn lang vi              # CLI tiếng Việt (mặc định tự nhận theo LANG)
```

## Hình ảnh

<p align="center"><img src="docs/images/landing.png" alt="Website" width="860"></p>

| Console — tổng quan hệ thống (admin) | Console — tất cả tunnel |
|---|---|
| <img src="docs/images/console-system.png" alt="Console — tổng quan hệ thống (admin)"> | <img src="docs/images/console-tunnels.png" alt="Console — tất cả tunnel"> |

<p align="center"><img src="docs/images/console-mine.png" alt="Console — tunnel của tôi (người dùng)" width="640"><br><sub>Console — tunnel của tôi (người dùng)</sub></p>

## Tính năng

| | |
|---|---|
| **HTTPS** | Truyền dạng stream: WebSocket, SSE, long polling, upload nhiều GB; RAM không tăng theo kích thước file. |
| **TCP & UDP** | Port công khai ngẫu nhiên, tự bỏ qua port mà dịch vụ khác trên máy đang dùng. UDP mã hóa AES-GCM. |
| **Chia sẻ thư mục** | Web UI + WebDAV, mật khẩu tự tạo, quyền r / rw / rwx. |
| **Tài khoản** | Giữ tên miền con cố định, xem/tắt tunnel trong Console, giới hạn cao hơn. |
| **MCP** | `proxvn mcp` cung cấp `start_tunnel`, `list_tunnels`, `stop_tunnel`… cho AI agent. |
| **Console** | Phân quyền: không gian người dùng + quản trị (số liệu realtime, mọi tunnel, người dùng, chặn IP, port, quảng cáo/SEO/chính sách). |
| **Bảo mật** | TLS 1.2+, ghim chứng chỉ, giới hạn theo IP/tài khoản, rate limit người xem, danh sách chặn IP, systemd sandbox. |
| **Song ngữ** | Website, Console, CLI và trang lỗi tunnel bằng tiếng Anh (mặc định) và tiếng Việt. |

## Tự dựng server

```bash
curl -fsSL https://proxvn.io.vn/install-server.sh | sudo bash -s -- --domain example.com
```

DNS Cloudflare: `A @` và `A *` → IP server (**bật proxy cam**), `A tunnel` → IP server (**DNS only, mây xám**), SSL/TLS mode **Full**.
Installer tạo service systemd có sandbox, tối ưu kernel, tự loại trừ các port đang được dùng trên máy, và chỉ thêm cầu nối nginx nếu nginx đang giữ cổng 80.
Hướng dẫn đầy đủ: [docs/self-host](https://proxvn.io.vn/vi/docs/self-host) · tham chiếu cấu hình: [`.env.server.example`](.env.server.example).

## Build từ mã nguồn

```bash
./build-all.sh                 # mọi nền tảng (static, không cgo) + gói web + checksum
python3 scripts/build-site.py  # dựng lại website (EN tại /, VI tại /vi/)
cd src/backend && go test ./...
```

Cần Go 1.25+ và Python 3.10+.

## Giấy phép

Miễn phí cho mục đích phi thương mại — xem [LICENSE](LICENSE).
