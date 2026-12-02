<p align="center"><img src="src/frontend/assets/img/icon-192.png" width="88" alt="ProxVN"></p>
<h1 align="center">ProxVN</h1>
<p align="center"><b>Chia sẻ ứng dụng đang chạy trên máy của bạn.</b><br>Đưa web, API, server game hoặc thư mục ra một địa chỉ công khai — bằng ProxVN client, hoặc chỉ cần lệnh <code>ssh</code>.</p>
<p align="center">
<a href="https://github.com/hoangtuvungcao/proxvn_tunnel_full/actions"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/hoangtuvungcao/proxvn_tunnel_full/ci.yml?label=CI"></a>
<img alt="Phiên bản" src="https://img.shields.io/badge/version-9.1.5-4f46e5">
<img alt="Go" src="https://img.shields.io/badge/Go-1.26.11-00ADD8?logo=go&logoColor=white">
<img alt="Nền tảng" src="https://img.shields.io/badge/client-Linux%20%7C%20macOS%20%7C%20Windows%20%7C%20Android-0ea5e9">
<img alt="Giấy phép" src="https://img.shields.io/badge/license-non--commercial-64748b">
</p>
<p align="center"><a href="https://proxvn.io.vn/vi/">Website</a> · <a href="https://proxvn.io.vn/vi/docs/">Tài liệu</a> · <a href="https://proxvn.io.vn/vi/download">Cài đặt</a> · <a href="https://proxvn.io.vn/vi/docs/ssh">Tunnel bằng SSH</a> · <a href="https://proxvn.io.vn/console/">Console</a> · <a href="README.md">English</a></p>

---

## Ba cách bắt đầu

| | Hợp nhất khi | Một dòng lệnh |
|---|---|---|
| **ProxVN client** | Dùng hằng ngày, game UDP, chia sẻ thư mục, chạy nền | `proxvn http 3000` |
| **Chỉ dùng `ssh`** — không cần cài | Demo nhanh, máy mượn hoặc máy không được cài phần mềm | `ssh -p 443 -R0:localhost:3000 tunnel.proxvn.io.vn` |
| **Server của riêng bạn** | Domain, tài khoản và giới hạn của bạn | `curl -fsSL https://proxvn.io.vn/install-server.sh \| sudo bash -s -- --domain example.com` |

## Bắt đầu nhanh (client)

```bash
# Linux / macOS / Android (Termux)
curl -fsSL https://proxvn.io.vn/install.sh | sh

# Windows (PowerShell)
irm https://proxvn.io.vn/install.ps1 | iex
```

Thích dùng trình quản lý gói trên Linux? Kho có chữ ký cài `/usr/bin/proxvn` và tự nâng cấp qua `proxvn-package-update.timer` (chỉ gói `proxvn`, chỉ từ kho này). Xem [gói Linux](https://proxvn.io.vn/vi/docs/client#linux-packages) cho openSUSE, file `.deb`/`.rpm` và cách bật/tắt tự cập nhật.

```bash
# Debian / Ubuntu / Mint / Pop!_OS
curl -fsSL https://proxvn.io.vn/bin/apt/proxvn-archive-keyring.gpg | sudo tee /usr/share/keyrings/proxvn-archive-keyring.gpg >/dev/null
echo "deb [signed-by=/usr/share/keyrings/proxvn-archive-keyring.gpg] https://proxvn.io.vn/bin/apt stable main" | sudo tee /etc/apt/sources.list.d/proxvn.list >/dev/null
sudo apt update && sudo apt install proxvn

# Fedora / RHEL / Rocky / AlmaLinux
sudo curl -fsSLo /etc/yum.repos.d/proxvn.repo https://proxvn.io.vn/bin/rpm/proxvn.repo
sudo dnf install proxvn
```

```bash
proxvn                      # hỏi từng bước trong terminal, hoặc dùng cấu hình đã lưu
proxvn http 3000            # → https://<id>.proxvn.io.vn
proxvn http 3000 --subdomain myshop
proxvn tcp 22               # SSH / RDP / database → tunnel.proxvn.io.vn:<port>
proxvn udp 19132            # server game
proxvn share ./thu-muc      # chia sẻ thư mục có mật khẩu (web + WebDAV)
proxvn login <api-key>      # gắn tunnel với tài khoản (giữ tên miền cố định)
proxvn mcp                  # MCP server cho Claude Code, Cursor…
proxvn lang vi              # CLI tiếng Việt (mặc định tự nhận theo LANG)
```

## Tunnel bằng SSH — không cần cài

Máy nào có `ssh` (Linux, macOS, Windows 10/11) là đưa được ứng dụng local ra ngoài. Cổng 443 đi qua được cả mạng chỉ cho phép truy cập web.

```bash
ssh -p 443 -R0:localhost:3000 tunnel.proxvn.io.vn                 # HTTP
ssh -p 443 -R0:localhost:22   tcp@tunnel.proxvn.io.vn             # TCP
ssh -p 443 -R0:localhost:3000 login@tunnel.proxvn.io.vn           # nhập API key khi được hỏi
ssh -p 443 -R myshop:80:localhost:3000 pvn_KEY@tunnel.proxvn.io.vn # tên riêng
ssh -p 443 -R0:localhost:3000 tunnel.proxvn.io.vn 'b:team:MatKhau' 'w:203.0.113.0/24' co qr
ssh -p 443 -L4300:localhost:4300 -R0:localhost:3000 tunnel.proxvn.io.vn  # + xem request trên web
```

```text
  ProxVN SSH tunnel · http · ẩn danh

  URL công khai  https://k3m9qa.proxvn.io.vn
  Giới hạn       60 phút · 2.0 MiB/s · 1.0 GiB
                 Người xem bằng trình duyệt sẽ thấy trang cảnh báo an toàn trước.
  Tùy chọn       basic auth (1 user) · IP allowlist (1) · CORS

  Ctrl+C để dừng. Request:
  15:05:54  GET     200  /api/products                                   2ms     24 B  203.0.113.7
  15:05:54  POST    201  /api/orders                                     1ms     17 B  203.0.113.7
```

Tùy chọn đặt sau host (tương thích Pinggy): `b:user:pass` mật khẩu · `k:token` bearer key · `w:ip/cidr` giới hạn IP · `a:`/`u:`/`r:` thêm, thay, xóa header · `co` CORS · `x:xff` header IP người xem · `x:localtls` app local chạy HTTPS · `x:passpreflight` · `x:nolog` · `qr`. Tunnel HTTP dùng chung cổng 443, không chiếm cổng TCP công khai; chỉ `tcp@` mới được cấp cổng. Hướng dẫn đầy đủ: [/vi/docs/ssh](https://proxvn.io.vn/vi/docs/ssh).

| Không tài khoản | Có API key |
|---|---|
| Tự hết hạn sau 60 phút, 2 tunnel mỗi IP, giới hạn tốc độ và dung lượng, tên ngẫu nhiên, **trang cảnh báo an toàn** cho người xem bằng trình duyệt | Không giới hạn thời gian/dung lượng, tự chọn subdomain hoặc cổng TCP, không có trang cảnh báo |

<table>
<tr>
<td width="50%"><img src="docs/images/ssh-warning-light.png" alt="Trang cảnh báo cho người xem tunnel ẩn danh"><br><sub>Tunnel ẩn danh: người xem được cảnh báo trước nội dung dễ bị lợi dụng lừa đảo. API, webhook và <code>curl</code> vẫn đi thẳng.</sub></td>
<td width="50%"><img src="docs/images/ssh-inspector.png" alt="Trang xem request"><br><sub><code>-L4300:localhost:4300</code> → xem request trực tiếp tại <code>http://localhost:4300</code>, chỉ tồn tại trong kết nối SSH của bạn.</sub></td>
</tr>
</table>

## Hình ảnh

Ảnh chụp từ bản 9.0.0 chạy thử riêng với tài khoản thử nghiệm; số liệu trên máy chủ thật sẽ khác.

<p align="center"><img src="docs/images/landing.png" alt="Website" width="860"></p>

| Console — tổng quan hệ thống (admin) | Console — tất cả tunnel |
|---|---|
| <img src="docs/images/console-system.png" alt="Console — tổng quan hệ thống (admin)"> | <img src="docs/images/console-tunnels.png" alt="Console — tất cả tunnel"> |

<p align="center"><img src="docs/images/console-mine.png" alt="Console — tunnel của tôi (người dùng)" width="640"><br><sub>Console — tunnel của tôi (người dùng)</sub></p>

## Tính năng

| | |
|---|---|
| **Tunnel HTTPS** | Truyền luồng trực tiếp: WebSocket, SSE, long polling, upload nhiều GB với bộ nhớ cố định cho mỗi request. |
| **TCP & UDP** | Cổng công khai ngẫu nhiên, không trùng dịch vụ khác trên máy chủ. UDP được mã hóa AES-GCM. |
| **SSH gateway** | `ssh -R` bằng OpenSSH có sẵn, trên cổng 443 cạnh HTTPS. Mật khẩu, giới hạn IP, sửa header, CORS, mã QR, log trực tiếp và trang xem request. Chế độ `tls@` mã hóa đầu-cuối cho tài khoản. |
| **Chia sẻ thư mục** | Giao diện web + WebDAV với mật khẩu tự tạo; chỉ đọc hoặc đọc/ghi (kể cả xóa). `rwx` hiện cho phép cùng thao tác như `rw`, không chạy file. |
| **Tài khoản** | Giữ subdomain, xem/dừng tunnel và xem giới hạn tài khoản trong Console; xác minh email và khôi phục mật khẩu qua SMTP (tùy chọn). |
| **MCP** | `proxvn mcp` cung cấp `start_tunnel`, `list_tunnels`, `stop_tunnel`, … cho AI agent. |
| **Console** | Console phân quyền: khu vực người dùng + admin (số liệu trực tiếp, tunnel có nhãn `ssh`/ẩn danh, người dùng, chặn IP, cổng, trạng thái SSH gateway, quảng cáo/SEO, IndexNow và chính sách email). |
| **Song ngữ** | Website, Console, CLI, terminal SSH và các trang tunnel có tiếng Anh (mặc định) và tiếng Việt. |

## Bảo mật và độ ổn định

* **Kết nối:** kênh điều khiển TLS 1.2+; client tin server qua pin chứng chỉ tải bằng HTTPS đã xác minh (`/api/public/connection`), không dùng danh sách hardcode. Thay chứng chỉ hay chuyển VPS không cần client mới — kể cả server tự host, vì client tự tìm website từ hostname tunnel. `--cert-pin` chỉ định rõ vẫn được ưu tiên.
* **Chống lạm dụng:** giới hạn theo IP và tài khoản, giới hạn tốc độ người xem, chặn quá tải trước khi bắt tay TLS, danh sách chặn IP dùng chung cho mọi cổng, systemd unit được khóa chặt. Phiên SSH ẩn danh có thêm giới hạn thời gian, băng thông, dung lượng, số phiên, chỉ dùng tên ngẫu nhiên, trang cảnh báo người xem và `noindex`; nhập sai API key nhiều lần sẽ bị chặn IP. SSH gateway từ chối shell, chạy lệnh, sftp và mọi `-L`/`-D` trừ trang xem request ảo, nên không thể dùng để vào mạng nội bộ của server. Chi tiết: [docs/DDOS_REVIEW.md](docs/DDOS_REVIEW.md).
* **Ổn định:** client kết nối lại vẫn giữ địa chỉ (`~/.proxvn/sessions.json`, server lưu đặt chỗ mỗi 2 phút); client và server cài bằng installer tự chuẩn bị bản cập nhật đã xác minh mà không khởi động lại tunnel đang chạy; SQLite WAL có sao lưu trực tuyến hằng ngày.
* **Kiểm thử:** test đơn vị, tích hợp và race cho mọi package Go (gồm test SSH đầu-cuối với SSH client thật, định tuyến TLS theo SNI, discovery và xoay pin), test installer, bộ sinh website và JavaScript, test trình duyệt thật, gosec và govulncheck trong [`scripts/quality.sh`](scripts/quality.sh), CI chạy trên Linux, macOS và Windows.

## Nâng cấp lên 9.x

Phiên bản 9 thay đổi cơ chế xác thực tunnel. Nâng cấp server cùng toàn bộ client HTTP, TCP và UDP lên bản 9.x tương ứng trong cùng một đợt; client hoặc server 8.x sẽ bị từ chối. Các phiên Console hiện có phải đăng nhập lại. Sao lưu database, chứng chỉ và các khóa bí mật trước; xem [hướng dẫn nâng cấp và chuyển dữ liệu](docs/OPERATIONS.md#security-release-migration).

## Cập nhật

Client kiểm tra nguồn phát hành HTTPS tin cậy mỗi sáu giờ, tải và xác minh bản tương thích cùng phiên bản chính, nhưng không thay tunnel đang chạy. Bản đã chuẩn bị được dùng ở lần khởi động an toàn tiếp theo; dùng `proxvn update --check`, `--status` hoặc `--rollback` để thao tác thủ công. Đặt `PROXVN_AUTO_UPDATE=false` để tắt. Bản cài bằng gói `.deb`/`.rpm` không tự thay file: apt, dnf hoặc zypper nâng cấp nó qua `proxvn-package-update.timer`. Server Linux cài bằng installer có timer riêng và chỉ áp dụng khi dừng/khởi động dịch vụ; Docker cập nhật bằng cách tạo lại image. Chuyển server và thay chứng chỉ: xem [hướng dẫn cập nhật](docs/UPDATES.md#server-moves-and-certificate-rotation-no-client-release) và [runbook vận hành](docs/OPERATIONS.md#upgrade).

## Tự dựng server

```bash
curl -fsSL https://proxvn.io.vn/install-server.sh | sudo bash -s -- --domain example.com
```

DNS trên Cloudflare: `A @` và `A *` → IP server (**Proxied**), `A tunnel` → IP server (**DNS only**), chế độ SSL/TLS **Full**.
Installer tạo dịch vụ systemd có sandbox, tinh chỉnh kernel, loại trừ các cổng đang được dùng, bật tunnel SSH trên cổng 443 và chỉ thêm cầu nối nginx nếu nginx đang giữ cổng 80. Người dùng kết nối bằng `proxvn --server tunnel.example.com:8882 http 3000` và tự nhận pin chứng chỉ đã xác thực từ website của bạn.
Hướng dẫn đầy đủ: [/vi/docs/self-host](https://proxvn.io.vn/vi/docs/self-host) · cấu hình: [`.env.server.example`](.env.server.example) · vận hành: [docs/OPERATIONS.md](docs/OPERATIONS.md).

Chạy bằng Docker (Linux, host networking):

```bash
cp .env.server.example .env    # đặt domain trước khi chạy
mkdir -p bin
sudo install -d -o 1000 -g 1000 -m 0700 data
docker compose up -d --build
```

Container chạy với UID/GID 1000; thư mục `data/` phải ghi được bởi user này. Nếu đang dùng Docker từ trước, đọc [hướng dẫn chuyển dữ liệu và vận hành](docs/OPERATIONS.md#docker-storage-and-monitoring) trước khi tạo lại container; cấu hình cũ có thể đã lưu database bên trong container.

### Cấu hình SSH gateway

```dotenv
# ssh -p 443 cạnh HTTPS (không cần mở thêm cổng firewall)
SSH_ON_HTTPS=true
# Cổng SSH riêng tùy chọn, vd 2222; 0 = không dùng
SSH_GATEWAY_PORT=0
# false = bắt buộc API key
SSH_ANONYMOUS=true
# Giới hạn chỉ áp dụng cho phiên ẩn danh
SSH_ANON_TTL=60m
SSH_ANON_MAX_PER_IP=2
SSH_ANON_BANDWIDTH_KBPS=2048
SSH_ANON_QUOTA_MB=1024
SSH_ANON_WARNING=true
```

Comment phải nằm trên dòng riêng: `EnvironmentFile` của systemd không hỗ trợ comment cuối dòng. Người dùng phải kết nối tới hostname `tunnel` để DNS only. Giữ `DATA_DIR/ssh_host_ed25519_key` trong bản sao lưu và chép sang khi chuyển server. Toàn bộ thiết lập: [`.env.server.example`](.env.server.example).

### Email (tùy chọn, SMTP)

Email tắt theo mặc định. Hãy dùng SMTP relay có xác thực; với Gmail, dùng Mật khẩu ứng dụng thay cho mật khẩu đăng nhập. Với server cài bằng installer, đặt các biến sau trong `/etc/proxvn/proxvn.env`, hoặc trong môi trường dùng để khởi động server:

```dotenv
SMTP_ENABLED=true
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USER=your-address@gmail.com
SMTP_PASSWORD=your-app-password
SMTP_FROM=your-address@gmail.com
SMTP_FROM_NAME=ProxVN
SMTP_DAILY_LIMIT=450
```

Cổng 587 yêu cầu STARTTLS; cổng 465 dùng TLS ngay từ đầu. Giữ kín thông tin đăng nhập. Khởi động lại dịch vụ, sau đó vào Console → Thiết lập website → Email & bảo mật để gửi thư thử trước khi bật bắt buộc xác minh email. Email xác minh, đặt lại mật khẩu và cảnh báo bảo mật đều dùng kết nối SMTP này; không có dịch vụ gửi thư Cloudflare. Xem [hướng dẫn vận hành](docs/OPERATIONS.md#email-and-account-recovery) để xử lý lỗi.

## Hướng dẫn chi tiết (Tiếng Việt / English)

Các hướng dẫn đầy đủ gồm lệnh, cách kiểm tra kết quả và xử lý lỗi. Nút chuyển ngôn ngữ giữ bạn ở đúng trang tương ứng, không quay về trang chủ.

| Nội dung | Tiếng Việt | English |
|---|---|---|
| Cài đặt bằng lệnh và kiểm tra | [Cài ProxVN](https://proxvn.io.vn/vi/download) | [Install ProxVN](https://proxvn.io.vn/download) |
| Giải thích client, server, VPS, cổng mạng và API key | [Giải thích từ ngữ](https://proxvn.io.vn/vi/docs/glossary) | [Glossary](https://proxvn.io.vn/docs/glossary) |
| Cài client, HTTP/TCP/UDP, thư mục, tài khoản, cấu hình và chạy nền | [Hướng dẫn client](https://proxvn.io.vn/vi/docs/client) | [Client handbook](https://proxvn.io.vn/docs/client) |
| Tunnel chỉ bằng `ssh`: tùy chọn, trang xem request, tự kết nối lại, kiểm tra khóa | [Tunnel bằng SSH](https://proxvn.io.vn/vi/docs/ssh) | [SSH tunnels](https://proxvn.io.vn/docs/ssh) |
| Tunnel client đầu tiên, từ cài đặt tới URL công khai đã kiểm tra | [Thực hành chạy client](https://proxvn.io.vn/vi/blog/run-client) | [Client walkthrough](https://proxvn.io.vn/blog/run-client) |
| Cài server VPS, DNS, TLS, firewall, client, SSH gateway, SMTP, sao lưu và nâng cấp | [Hướng dẫn tự host](https://proxvn.io.vn/vi/docs/self-host) | [Self-host handbook](https://proxvn.io.vn/docs/self-host) |
| Triển khai VPS hoàn chỉnh từ chuẩn bị tới kiểm tra client | [Thực hành cài server](https://proxvn.io.vn/vi/blog/self-host-server) | [Self-host walkthrough](https://proxvn.io.vn/blog/self-host-server) |

Nguồn của các hướng dẫn nằm ở `scripts/guide_client.py`, `scripts/guide_server.py`, `scripts/guide_ssh.py` và `scripts/guide_glossary.py`. Sinh lại website bằng `python3 scripts/build-site.py`; trang được tạo nằm trong `src/frontend/docs`, `src/frontend/blog` và các thư mục `vi/` tương ứng. Giá trị riêng của từng server (`__TUNNEL_HOST__`, `__SSH_P__`, `__SSH_FINGERPRINT__`, …) được server điền khi trả trang.

## Kiến trúc

```
người xem ──HTTPS──▶ Cloudflare ──▶ :443 ProxVN server ─┬─ tunnel HTTP (theo Host)
người dùng ssh ──SSH──────────────▶ :443 (cùng cổng) ────┼─ SSH gateway (nhận diện theo byte đầu)
người xem ──TLS (tls@)────────────▶ :443 ────────────────┼─ chuyển nguyên TLS (theo SNI)
người xem ──TCP/UDP───────────────▶ :10000-20000 ────────┤
                                                          ▼ luồng dữ liệu
                            :8882 điều khiển (TLS) ◀── proxvn client ──▶ localhost:3000
```

* Một file Go duy nhất phục vụ website, Console, API, SSH gateway và mọi tunnel; file tĩnh được nén sẵn trong bộ nhớ.
* Lưu lượng HTTP được proxy qua từng luồng dữ liệu riêng (có pool, tái dùng phiên TLS), không đệm toàn bộ. Tunnel SSH dùng cùng proxy qua kênh `forwarded-tcpip`.
* SQLite (Go thuần, WAL) cho tài khoản/cấu hình, sao lưu trực tuyến hằng ngày; trạng thái tunnel nằm trong bộ nhớ.

## Build từ mã nguồn

```bash
./build-all.sh                 # mọi nền tảng (tĩnh, không cgo) + gói web + checksum
python3 scripts/build-site.py  # sinh lại website (EN ở /, VI ở /vi/)
cd src/backend && go test ./...
```

Cần Go 1.26.11+ và Python 3.12+.

Chạy `bash scripts/quality.sh` trước khi triển khai. Script kiểm tra định dạng, tính toàn vẹn module, vet, race test, lỗi bảo mật tĩnh và lỗ hổng có thể bị gọi tới, tự cài scanner theo phiên bản cố định vào cache người dùng khi cần. Thiếu công cụ, lỗi tải hoặc lỗi scanner đều làm kiểm tra thất bại; race test của Go cũng cần trình biên dịch C. Dùng `QUALITY_TOOLS_DIR` để đổi vị trí cache scanner.

## Cấu trúc dự án

```
src/backend/cmd/server     tunnel server, cổng HTTPS, SSH gateway, backend website/API/console
src/backend/cmd/client     CLI: hỏi từng bước, TUI, MCP, chia sẻ thư mục, discovery và pin chứng chỉ
src/backend/internal       HTTP proxy (+ tách giao thức cổng 443, trang cảnh báo), database, auth, cấu hình, giao thức
src/frontend               website, tài liệu, blog, console, installer (install*.sh/.ps1)
scripts/                   bộ sinh website (build-site.py = VI, site_en.py = EN, guide_*.py), kiểm tra chất lượng, test
bin/                       binary phát hành, checksum, script run-*.sh/.bat (được build, không lưu trong git)
deploy/                    cấu hình Prometheus (docker compose --profile monitoring)
docs/OPERATIONS.md         runbook vận hành (nâng cấp, sao lưu, Cloudflare, SSH gateway, sự cố)
docs/UPDATES.md            bộ cập nhật, chuyển server và thay chứng chỉ
docs/DDOS_REVIEW.md        giới hạn tài nguyên và chống lạm dụng
docs/PRODUCTION_REVIEW.md  thay đổi bảo mật/tương thích, kiểm thử và biên bản triển khai
docs/ADMIN-SEO-ADS.vi.md   thiết lập quản trị, tìm kiếm và quảng cáo
CHANGELOG.md               ghi chú phát hành
```

## Giấy phép

Miễn phí cho mục đích phi thương mại — xem [LICENSE](LICENSE).
