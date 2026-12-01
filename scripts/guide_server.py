"""Practical bilingual self-hosting reference and tutorial.

This module only renders content through build-site.py's existing helpers.
Commands follow install-server.sh, docker-compose.yml and the server/client
implementations; no deployment-specific credentials belong in this module.
"""


INSTALL = """curl -fsSLo install-server.sh https://proxvn.io.vn/install-server.sh
less install-server.sh
sudo bash install-server.sh \\
  --domain example.com \\
  --public-host tunnel.example.com \\
  --ports 10000-20000 \\
  --source https://proxvn.io.vn"""

HEALTH = """sudo systemctl is-active proxvn
sudo systemctl status proxvn --no-pager
curl --fail --show-error http://127.0.0.1:8881/health
sudo journalctl -u proxvn -n 80 --no-pager
sudo ss -lntup | grep -E ':(80|443|8880|8881|8882)\\b'
curl --fail --show-error --head https://example.com/
curl --fail --show-error --head https://example.com/console/"""

PIN = """sudo openssl x509 -in /var/lib/proxvn/server.crt -outform DER \\
  | sha256sum | awk '{print $1}'"""

CONFIG = """HTTP_DOMAIN=example.com
SITE_DOMAIN=example.com
PUBLIC_HOST=tunnel.example.com
TUNNEL_HOST=tunnel.example.com
HTTP_PORT=443
HTTP_PLAIN_ADDR=:80
DASHBOARD_BIND=127.0.0.1
PUBLIC_PORT_START=10000
PUBLIC_PORT_END=20000
PORT_EXCLUDE=18787
DATA_DIR=/var/lib/proxvn
DB_PATH=/var/lib/proxvn/proxvn.db
FRONTEND_DIR=/opt/proxvn/frontend
BIN_DIR=/opt/proxvn/bin
AUTO_BACKUP=true
BACKUP_INTERVAL=24h
BACKUP_RETENTION_DAYS=7
SSH_ON_HTTPS=true
SSH_GATEWAY_PORT=0
SSH_ANONYMOUS=true"""

SSH_CONFIG = """# SSH tunnels: ssh -p 443 -R0:localhost:3000 tunnel.example.com
# Accept SSH on the HTTPS port (no extra firewall rule needed).
SSH_ON_HTTPS=true
# Optional dedicated port, e.g. 2222 (then also: ufw allow 2222/tcp). 0 = none.
SSH_GATEWAY_PORT=0
# false = an API key is required.
SSH_ANONYMOUS=true
SSH_ANON_TCP=true
# Limits for anonymous tunnels only.
SSH_ANON_TTL=60m
SSH_ANON_MAX_PER_IP=2
SSH_ANON_MAX_TOTAL=300
SSH_ANON_BANDWIDTH_KBPS=2048
SSH_ANON_QUOTA_MB=1024
# Safety page for browser visitors of anonymous tunnels.
SSH_ANON_WARNING=true"""

CLIENT = """proxvn version
proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin "$PIN" http 3000
proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin "$PIN" tcp 22
proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin "$PIN" udp 19132"""

BACKUP = """backup_dir="/var/backups/proxvn/manual-$(date -u +%Y%m%dT%H%M%SZ)"
sudo install -d -m 0700 "$backup_dir"
(
  set -eu
  trap 'sudo systemctl start proxvn' EXIT
  sudo systemctl stop proxvn
  sudo tar -C / -czf "$backup_dir/proxvn-host.tar.gz" \\
    opt/proxvn etc/proxvn var/lib/proxvn \\
    etc/systemd/system/proxvn.service
  sudo chmod 0600 "$backup_dir/proxvn-host.tar.gz"
  sudo tar -tzf "$backup_dir/proxvn-host.tar.gz" >/dev/null
)
sudo systemctl is-active proxvn
sudo sha256sum "$backup_dir/proxvn-host.tar.gz"
"""

RESTORE = """(
  set -eu
  archive=/var/backups/proxvn/manual-YYYYMMDDTHHMMSSZ/proxvn-host.tar.gz
  sudo test -f "$archive"
  sudo test -s "$archive"
  sudo tar -tzf "$archive" >/dev/null
  sudo tar -tzf "$archive" \\
    opt/proxvn/proxvn-server etc/proxvn/proxvn.env \\
    var/lib/proxvn/proxvn.db etc/systemd/system/proxvn.service
  for current_path in /opt/proxvn /etc/proxvn /var/lib/proxvn \\
    /etc/systemd/system/proxvn.service; do
    sudo test -e "$current_path"
  done
  rollback="/var/backups/proxvn/before-restore-$(date -u +%Y%m%dT%H%M%SZ)-$$"
  sudo mkdir -m 0700 "$rollback"
  sudo systemctl stop proxvn
  sudo mv -T -- /opt/proxvn "$rollback/application"
  sudo mv -T -- /etc/proxvn "$rollback/config"
  sudo mv -T -- /var/lib/proxvn "$rollback/data"
  sudo mv -T -- /etc/systemd/system/proxvn.service "$rollback/proxvn.service"
  sudo tar -C / -xzf "$archive"
  sudo systemctl daemon-reload
  sudo systemctl start proxvn
  curl --fail --show-error http://127.0.0.1:8881/health
)"""

SMTP = """SMTP_ENABLED=true
SMTP_HOST=smtp.example.net
SMTP_PORT=587
SMTP_USER=operator@example.com
SMTP_PASSWORD=REPLACE_WITH_RELAY_PASSWORD
SMTP_FROM=operator@example.com
SMTP_FROM_NAME=ProxVN
SMTP_DAILY_LIMIT=450"""

DOCKER = """git clone https://github.com/hoangtuvungcao/proxvn_tunnel_full.git
cd proxvn_tunnel_full
cp .env.server.example .env
chmod 600 .env
nano .env
bash build-all.sh
mkdir -p bin
sudo install -d -o 1000 -g 1000 -m 0700 data
docker compose up -d --build proxvn-server
docker compose ps
docker compose logs --tail=80 proxvn-server
curl --fail --show-error http://127.0.0.1:8881/health"""


def _table(headers, rows):
    return '<div class="table-wrap"><table><thead><tr>' + ''.join(
        '<th>' + h + '</th>' for h in headers
    ) + '</tr></thead><tbody>' + ''.join(
        '<tr>' + ''.join('<td>' + c + '</td>' for c in row) + '</tr>'
        for row in rows
    ) + '</tbody></table></div>'


def _ports(m):
    T = m.L
    return _table(
        [T('Port / protocol', 'Cổng / giao thức'), T('Purpose and exposure', 'Mục đích và phạm vi mở')],
        [
            ('<code>443/tcp</code>', T('Public HTTPS website, Console and HTTP tunnels. The installer needs this port free.', 'HTTPS công khai cho website, Console và tunnel HTTP. Installer cần cổng này còn trống.')),
            ('<code>80/tcp</code>', T('Plain HTTP front door, when enabled. An existing nginx can bridge only the selected domain to loopback port 8880.', 'Cổng HTTP thường nếu bật. Nginx có sẵn có thể chuyển riêng domain đã chọn vào cổng loopback 8880.')),
            ('<code>8882/tcp</code>', T('Public TLS control and TCP/HTTP data connections from clients; DNS-only hostname.', 'Kết nối TLS điều khiển và kết nối dữ liệu TCP/HTTP từ client; dùng hostname DNS only.')),
            ('<code>8882/udp</code>', T('Public UDP control/data transport used by UDP clients.', 'Kênh UDP điều khiển/dữ liệu công khai dành cho client UDP.')),
            ('<code>10000–20000/tcp</code><br><code>10000–20000/udp</code>', T('Default public tunnel allocation range. Open only the range you actually configure and exclude ports belonging to other services.', 'Dải cấp cổng tunnel công khai mặc định. Chỉ mở đúng dải đã cấu hình và loại trừ cổng của dịch vụ khác.')),
            ('<code>127.0.0.1:8881/tcp</code>', T('Private API, dashboard, health and metrics. Keep the loopback bind; Console is already reachable through HTTPS 443.', 'API, dashboard, health và metrics nội bộ. Giữ bind loopback; Console đã truy cập được qua HTTPS 443.')),
            ('<code>127.0.0.1:8880/tcp</code>', T('Optional local HTTP bridge when another service already owns port 80. Do not expose it publicly.', 'Cầu HTTP nội bộ tùy chọn khi dịch vụ khác đã dùng cổng 80. Không mở công khai.')),
        ],
    )


def _dns(m):
    T = m.L
    return _table(
        [T('Record', 'Bản ghi'), T('Value', 'Giá trị'), T('Cloudflare proxy', 'Proxy Cloudflare')],
        [
            ('<code>A @</code>', '<code>203.0.113.10</code>', T('Proxied for this Cloudflare setup', 'Proxied trong phương án dùng Cloudflare này')),
            ('<code>A *</code>', '<code>203.0.113.10</code>', T('Proxied for HTTPS tunnel names', 'Proxied cho tên tunnel HTTPS')),
            ('<code>A tunnel</code>', '<code>203.0.113.10</code>', '<b>DNS only</b>'),
        ],
    )


def build(m):
    """Render the full self-host operations reference for m.LANG."""
    T, pre, cmd = m.L, m.pre, m.cmd
    title = T('Self-host ProxVN: complete server setup and operations', 'Tự host ProxVN: cài server và vận hành đầy đủ')
    desc = T('A command-by-command Ubuntu/Debian and Docker guide covering DNS, TLS, client trust, firewall ports, SMTP, backups, upgrades and recovery.', 'Hướng dẫn Ubuntu/Debian và Docker từng lệnh: DNS, TLS, tin cậy client, firewall, SMTP, sao lưu, nâng cấp và khôi phục.')
    docker_recover = f'''docker compose stop proxvn-server
# {T('Only when inspection confirms the old state is inside /app/data:', 'Chỉ khi đã kiểm tra và xác nhận dữ liệu cũ nằm trong /app/data:')}
docker cp proxvn-server:/app/data ./data-container-backup-UNIQUE_NAME
# {T('After verifying/migrating the correct host data and preserving a backup:', 'Sau khi xác minh/chuyển đúng dữ liệu host và giữ một bản sao lưu:')}
docker compose up -d --build proxvn-server'''
    content = f"""
<h1>{title}</h1>
<p class="lead">{T('Run the public ProxVN 9.x server that connects visitors to your users’ local apps, with your own website and Console management page. This reference covers installation, daily operation, backups and recovery.', 'Tự chạy server ProxVN 9.x công khai để nối người truy cập tới ứng dụng local của người dùng, kèm website và trang quản lý Console riêng. Tài liệu đi từ cài đặt tới vận hành, sao lưu và khôi phục.')}</p>
<p>{T('<b>Do you need to self-host?</b> If you only want to share an app, test a webhook or play with friends, start with the <a href="/blog/run-client">client tutorial</a>; you can use the public ProxVN server without renting a VPS. Self-host when you want your own server/domain and are ready to maintain accounts, updates, security and backups. A <b>VPS</b> is an Internet-connected computer you rent from a hosting provider; its rental/domain costs are separate from the ProxVN software. The <b>client</b> runs on the computer containing your app. See the <a href="/docs/glossary">plain-language glossary</a> for unfamiliar terms.', '<b>Bạn có cần tự host không?</b> Nếu chỉ muốn chia sẻ ứng dụng, thử webhook hoặc chơi cùng bạn bè, hãy bắt đầu bằng <a href="/blog/run-client">hướng dẫn client</a>; bạn có thể dùng server ProxVN công khai mà không thuê VPS. Tự host khi cần server/domain của riêng mình và sẵn sàng quản lý tài khoản, cập nhật, bảo mật, sao lưu. <b>VPS</b> là máy tính kết nối Internet bạn thuê từ nhà cung cấp hosting; tiền thuê máy/domain tách riêng với phần mềm ProxVN. <b>Client</b> chạy trên máy chứa ứng dụng của bạn. Xem <a href="/docs/glossary">bảng thuật ngữ dễ hiểu</a> khi gặp từ mới.')}</p>
<div class="callout">{T('<b>Example values:</b> all installation domains, IPs and SSH usernames below are placeholders for your own setup. Replace <code>example.com</code>, <code>tunnel.example.com</code>, documentation IP <code>203.0.113.10</code> and SSH user with your own values before running commands. Commands marked <b>VPS</b> run on the rented server; commands marked <b>local</b> run on the computer hosting your app. Choose either systemd or Docker for one server, not both on the same ports.', '<b>Giá trị minh họa:</b> domain, IP và tên user SSH dùng để cài bên dưới đều là chỗ giữ mẫu cho hệ thống của bạn. Thay <code>example.com</code>, <code>tunnel.example.com</code>, IP tài liệu <code>203.0.113.10</code> và user SSH bằng giá trị của bạn trước khi chạy lệnh. Lệnh ghi <b>VPS</b> chạy trên máy chủ đã thuê; lệnh ghi <b>máy local</b> chạy trên máy chứa ứng dụng. Chọn systemd hoặc Docker cho một server, không chạy cả hai trên cùng các cổng.')}</div>
<nav aria-label="{T('On this page', 'Trong trang này')}"><p><a href="#prepare">{T('Prepare', 'Chuẩn bị')}</a> · <a href="#dns">DNS / TLS</a> · <a href="#install">{T('Install', 'Cài đặt')}</a> · <a href="#ports">{T('Ports', 'Cổng mạng')}</a> · <a href="#verify">{T('Verify', 'Kiểm tra')}</a> · <a href="#client">Client</a> · <a href="#config">{T('Configuration', 'Cấu hình')}</a> · <a href="#smtp">SMTP</a> · <a href="#backup">{T('Backup / restore', 'Sao lưu / khôi phục')}</a> · <a href="#upgrade">{T('Upgrade', 'Nâng cấp')}</a> · <a href="#docker">Docker</a> · <a href="#troubleshoot">{T('Troubleshoot', 'Xử lý lỗi')}</a></p></nav>

<h2 id="prepare">1. {T('Prepare a VPS and inspect existing services', 'Chuẩn bị VPS và kiểm tra dịch vụ đang có')}</h2>
<p>{T('The automatic installer supports Ubuntu/Debian with systemd on amd64 or arm64 and requires root through sudo. Use a publicly reachable VPS, a domain you control and an SSH session you can keep open. A small deployment can start with 1 GiB RAM, but measure your actual traffic, concurrent streams, disk space and backup needs; this is a starting recommendation, not a capacity guarantee.', 'Installer tự động hỗ trợ Ubuntu/Debian dùng systemd trên amd64 hoặc arm64, cần quyền root qua sudo. Chuẩn bị VPS truy cập được từ Internet, domain bạn quản lý và giữ một phiên SSH đang mở. Có thể bắt đầu thử với 1 GiB RAM, nhưng phải đo lưu lượng, số luồng đồng thời, dung lượng đĩa và nhu cầu sao lưu; đây là gợi ý khởi đầu, không phải cam kết tải.')}</p>
<p><b>VPS:</b></p>
{pre('''sudo apt-get update
sudo apt-get install -y curl ca-certificates openssl iproute2 dnsutils sqlite3 less
uname -m
free -h
df -h / /var
sudo ss -lntup
timedatectl status''')}
<p>{T('Port 443 must be available to ProxVN. The installer refuses another owner on 443; it does not automatically move an existing HTTPS reverse proxy or share that listener. For an existing nginx on port 80, it can create a domain-specific HTTP bridge to <code>127.0.0.1:8880</code>. Review its generated nginx configuration for conflicts with your own rules. Use a dedicated IP/VPS or design and test your own front proxy if 443 is already required by another site.', 'Cổng 443 phải dành được cho ProxVN. Installer dừng nếu chương trình khác chiếm 443; nó không tự di chuyển reverse proxy HTTPS hay chia sẻ listener đó. Với nginx có sẵn trên cổng 80, installer có thể tạo cầu HTTP riêng cho domain vào <code>127.0.0.1:8880</code>. Kiểm tra cấu hình nginx được tạo để tránh trùng quy tắc của bạn. Dùng IP/VPS riêng hoặc tự thiết kế và kiểm thử proxy phía trước nếu website khác đang cần cổng 443.')}</p>

<h2 id="dns">2. {T('DNS and the two separate TLS certificates', 'DNS và hai loại chứng chỉ TLS riêng biệt')}</h2>
<p>{T('<b>DNS</b> is the Internet’s address book: it connects a name such as <code>example.com</code> to a server IP. In this table, <code>A</code> means an IPv4 address, <code>@</code> means the main domain and <code>*</code> covers names such as <code>demo.example.com</code>. <b>HTTPS/TLS</b> encrypts a connection; a trusted <b>certificate</b> lets the browser check the website’s identity. Here <b>origin</b> means your VPS and <b>edge</b> means Cloudflare’s public gateway in front of it.', '<b>DNS</b> là sổ địa chỉ của Internet: nó nối tên như <code>example.com</code> với IP máy chủ. Trong bảng này, <code>A</code> là địa chỉ IPv4, <code>@</code> là domain chính, <code>*</code> áp dụng cho tên như <code>demo.example.com</code>. <b>HTTPS/TLS</b> mã hóa kết nối; <b>chứng chỉ</b> được tin cậy giúp trình duyệt kiểm tra danh tính website. Ở đây <b>origin</b> là VPS của bạn, còn <b>edge</b> là cổng công khai của Cloudflare đứng phía trước.')}</p>
<p>{T('For the simplest HTTPS setup, put the website and wildcard HTTP tunnels behind Cloudflare and point the tunnel control hostname directly to your VPS. Create these records, replacing the example IP:', 'Với phương án HTTPS đơn giản, đặt website và wildcard tunnel HTTP sau Cloudflare, còn hostname điều khiển tunnel trỏ thẳng vào VPS. Tạo các bản ghi sau và thay IP minh họa:')}</p>
{_dns(m)}
<p>{T('Keep <code>tunnel</code> DNS only: the client needs direct TCP/UDP access on 8882 and public TCP/UDP tunnel ports. Do not leave an old AAAA record pointing to a different or unreachable IPv6 server. Check DNS after propagation; proxied website records normally return Cloudflare addresses, while the DNS-only tunnel record must resolve to your origin.', 'Giữ <code>tunnel</code> ở DNS only: client cần kết nối TCP/UDP trực tiếp cổng 8882 và các cổng tunnel TCP/UDP công khai. Không để bản ghi AAAA cũ trỏ tới máy IPv6 khác hoặc không truy cập được. Kiểm tra sau khi DNS cập nhật; bản ghi website Proxied thường trả IP Cloudflare, còn bản ghi tunnel DNS only phải trả về origin của bạn.')}</p>
{pre('''dig +short example.com A
dig +short check-dns.example.com A
dig +short tunnel.example.com A
dig +short tunnel.example.com AAAA''')}
<p>{T('In Cloudflare choose SSL/TLS mode <b>Full</b> for the installer’s generated self-signed origin certificate and wait until the edge certificate covers your domain and wildcard. Full encrypts the edge-to-origin connection but does not validate the origin certificate. For origin authentication use <b>Full (strict)</b> with a valid Cloudflare Origin CA or publicly trusted certificate covering both <code>example.com</code> and <code>*.example.com</code>. A Cloudflare Origin CA certificate is for the proxied origin; browsers do not trust it when accessing the origin directly.', 'Trong Cloudflare chọn SSL/TLS <b>Full</b> khi dùng chứng chỉ origin tự ký do installer tạo, và đợi chứng chỉ edge bao phủ domain cùng wildcard. Full mã hóa kết nối edge–origin nhưng không xác thực chứng chỉ origin. Muốn xác thực origin, dùng <b>Full (strict)</b> với chứng chỉ Cloudflare Origin CA hoặc CA công khai hợp lệ cho cả <code>example.com</code> và <code>*.example.com</code>. Chứng chỉ Cloudflare Origin CA dành cho origin nằm sau proxy; trình duyệt không tin cậy chứng chỉ đó khi truy cập thẳng origin.')}</p>
<p>{T('If you use DNS-only website records instead of Cloudflare proxying, install a publicly trusted certificate yourself. ProxVN does not run an automatic ACME issuance workflow. The default self-signed HTTPS certificate will otherwise trigger a browser trust error; do not treat bypassing that warning as a finished production setup.', 'Nếu để bản ghi website ở DNS only thay vì qua proxy Cloudflare, bạn phải tự cấp và cài chứng chỉ CA công khai. ProxVN không tự thực hiện quy trình cấp chứng chỉ ACME. Chứng chỉ HTTPS tự ký mặc định sẽ làm trình duyệt báo không tin cậy; bỏ qua cảnh báo đó chưa phải cấu hình production hoàn chỉnh.')}</p>
<p>{T('There are <b>two certificate pairs</b>: <code>wildcard.crt/key</code> for browser HTTPS on 443, and <code>server.crt/key</code> for the client’s connection to the server on 8882. A <b>control certificate pin</b> is the public hash the client compares to the server certificate so it can recognize the expected server. Get that hash through a trusted channel; it is safe to share, while the matching private key must stay secret. Renewing the website certificate is separate from changing this client-server identity. The <a href="/docs/glossary">glossary</a> explains these terms together.', 'Có <b>hai cặp chứng chỉ</b>: <code>wildcard.crt/key</code> cho HTTPS trình duyệt cổng 443 và <code>server.crt/key</code> cho kết nối client tới server cổng 8882. <b>Pin chứng chỉ điều khiển</b> là mã băm công khai mà client đối chiếu với chứng chỉ server để nhận ra đúng máy chủ mong đợi. Lấy mã này qua kênh đáng tin; có thể chia sẻ mã, còn khóa riêng tương ứng phải giữ bí mật. Gia hạn chứng chỉ website độc lập với việc đổi danh tính kết nối client–server này. <a href="/docs/glossary">Bảng thuật ngữ</a> giải thích các khái niệm cùng nhau.')}</p>

<h2 id="install">3. {T('Install the systemd server', 'Cài server chạy bằng systemd')}</h2>
<p><b>VPS:</b> {T('download and inspect the installer, then execute it with explicit domain and source flags. The upstream source below is intentional even when reading this page on a self-hosted copy.', 'tải và đọc installer rồi chạy với domain và nguồn tải chỉ định rõ. Nguồn upstream bên dưới được ghi cố định có chủ đích, kể cả khi bạn đọc trang này trên bản website tự host.')}</p>
{pre(INSTALL)}
<p>{T('The installer stages the server, website archive and client binaries, verifies their SHA-256 entries from the HTTPS source, then installs them. Hashes detect transfer/file mismatches; trust still depends on the download source. It creates the <code>proxvn</code> service user, private configuration and persistent state, generates initial credentials and a JWT secret, writes the hardened systemd unit, and starts the service.', 'Installer tải vào thư mục tạm server, gói website và các client, kiểm tra SHA-256 theo manifest từ nguồn HTTPS rồi mới cài. Hash phát hiện file lệch/hỏng; độ tin cậy vẫn phụ thuộc nguồn tải. Nó tạo user dịch vụ <code>proxvn</code>, cấu hình riêng và dữ liệu bền vững, sinh thông tin đăng nhập ban đầu cùng JWT secret, ghi unit systemd có giới hạn quyền rồi khởi động dịch vụ.')}</p>
{_table([T('Option', 'Tùy chọn'), T('Effect', 'Tác dụng')], [
    ('<code>--domain example.com</code>', T('Required on first install; site and HTTP tunnel base domain.', 'Bắt buộc ở lần đầu; domain website và gốc tunnel HTTP.')),
    ('<code>--public-host tunnel.example.com</code>', T('Hostname advertised to clients and TCP/UDP visitors; defaults to tunnel.DOMAIN.', 'Hostname công bố cho client và người truy cập TCP/UDP; mặc định tunnel.DOMAIN.')),
    ('<code>--ports 10000-20000</code>', T('Inclusive public allocation range, between 1024 and 65535.', 'Dải cấp cổng bao gồm hai đầu, nằm trong 1024–65535.')),
    ('<code>--no-tune</code>', T('Skip kernel/sysctl and journald tuning. The systemd limits are still installed.', 'Bỏ qua chỉnh kernel/sysctl và journald. Giới hạn systemd vẫn được cài.')),
    ('<code>--no-swap</code>', T('Do not create a swap file; separate from --no-tune.', 'Không tạo swap file; độc lập với --no-tune.')),
    ('<code>--no-nginx</code>', T('Do not create the optional nginx HTTP bridge.', 'Không tạo cầu HTTP nginx tùy chọn.')),
    ('<code>--no-clients</code>', T('Skip client downloads; the website’s download links then need binaries provisioned separately.', 'Bỏ qua tải client; cần tự cung cấp binary để liên kết tải trên website hoạt động.')),
    ('<code>--from-dir /path/to/bundle</code>', T('Use a trusted local bundle containing executable proxvn-server, frontend/ and optionally bin/. No downloads from --source in this mode.', 'Dùng bundle local đáng tin có proxvn-server chạy được, frontend/ và tùy chọn bin/. Chế độ này không tải từ --source.')),
])}
<p>{T('By default, the script writes network settings under <code>/etc/sysctl.d/90-proxvn.conf</code>, selects BBR when available (otherwise cubic), raises queues/buffers/file limits, adjusts the ephemeral-port range if it overlaps your public range, and limits journald disk use. If there is no active swap and no <code>/swapfile</code>, it attempts to create 512–2048 MiB swap. On a shared machine inspect these host-wide changes first; use the skip flags if you manage tuning yourself.', 'Mặc định script ghi thông số mạng vào <code>/etc/sysctl.d/90-proxvn.conf</code>, chọn BBR nếu có (không thì cubic), tăng hàng đợi/buffer/giới hạn file, chỉnh dải cổng tạm nếu trùng dải công khai, và giới hạn dung lượng journald. Nếu chưa có swap hoạt động và chưa tồn tại <code>/swapfile</code>, nó thử tạo swap 512–2048 MiB. Với máy dùng chung, hãy đọc trước các thay đổi toàn máy; dùng cờ bỏ qua nếu bạn tự quản lý tuning.')}</p>
<p>{T('The unit sets <code>MemoryMax</code> to 40% of host RAM with a 512 MiB minimum, <code>MemoryHigh</code> to 85% of that and <code>GOMEMLIMIT</code> to 75% of MemoryMax, plus <code>LimitNOFILE=1048576</code>. These are resource policies, not a promise that the workload cannot run out of memory.', 'Unit đặt <code>MemoryMax</code> bằng 40% RAM máy với tối thiểu 512 MiB, <code>MemoryHigh</code> bằng 85% mức đó, <code>GOMEMLIMIT</code> bằng 75% MemoryMax, cùng <code>LimitNOFILE=1048576</code>. Đây là chính sách tài nguyên, không phải cam kết ứng dụng không bao giờ hết RAM.')}</p>
<div class="callout">{T('<b>Configuration precedence:</b> installer flags populate the first generated environment file. On later runs the existing <code>/etc/proxvn/proxvn.env</code> is kept, so changing <code>--domain</code> or <code>--ports</code> is not a configuration migration. Edit the saved file and restart. Do not pre-create a partial environment file, or assume <code>HTTP_DOMAIN=... curl ... | sudo bash</code> configures the service; that variable belongs to the curl process and the installer generates its own file.', '<b>Thứ tự cấu hình:</b> cờ installer dùng để tạo file môi trường lần đầu. Khi chạy lại, <code>/etc/proxvn/proxvn.env</code> hiện có được giữ nguyên, nên đổi <code>--domain</code> hay <code>--ports</code> không tự chuyển cấu hình. Hãy sửa file đã lưu rồi restart. Không tạo trước một file env thiếu trường, và đừng cho rằng <code>HTTP_DOMAIN=... curl ... | sudo bash</code> cấu hình được dịch vụ; biến đó chỉ áp cho tiến trình curl, còn installer tự sinh file cấu hình.')}</div>

<h2 id="ports">4. {T('Open the correct firewall ports', 'Mở đúng cổng firewall')}</h2>
{_ports(m)}
<p>{T('Apply equivalent allow rules in both the VPS provider’s security group/firewall and the host firewall. Keep your real SSH port allowed and keep the current session open. Do not reset or blindly enable a firewall on a remote host. If UFW is already your active firewall, inspect it first and add only the rules your selected listeners need:', 'Áp dụng quy tắc cho phép tương ứng ở cả firewall/security group nhà cung cấp và firewall hệ điều hành. Giữ cổng SSH thực tế được cho phép và giữ phiên hiện tại mở. Không reset hay bật firewall mù quáng trên máy từ xa. Nếu UFW đã là firewall đang dùng, kiểm tra trước rồi chỉ thêm quy tắc đúng với listener bạn chọn:')}</p>
{pre('''sudo ufw status verbose
sudo ufw allow 443/tcp
sudo ufw allow 80/tcp
sudo ufw allow 8882/tcp
sudo ufw allow 8882/udp
sudo ufw allow 10000:20000/tcp
sudo ufw allow 10000:20000/udp
# only with a dedicated SSH gateway port (SSH_GATEWAY_PORT=2222):
sudo ufw allow 2222/tcp''')}
<p>{T('The installer detects already-bound ports inside the selected public range on first configuration and saves them in <code>PORT_EXCLUDE</code>. The running allocator checks busy ports again. Explicitly exclude ports that another service may need later, for example <code>PORT_EXCLUDE=18787,25000-25100</code>. Busy-port avoidance does not make ports 443 or 8882 shareable.', 'Installer phát hiện cổng đã được bind trong dải công khai khi tạo cấu hình lần đầu và lưu vào <code>PORT_EXCLUDE</code>. Bộ cấp phát khi chạy cũng kiểm tra lại cổng bận. Chủ động loại cổng mà dịch vụ khác có thể cần sau này, ví dụ <code>PORT_EXCLUDE=18787,25000-25100</code>. Cơ chế tránh cổng bận không làm 443 hay 8882 dùng chung được.')}</p>
<p>{T('<b>DDoS protection has limits.</b> Application request/session limits can reduce some abuse, but cannot stop a distributed attack that saturates the VPS network connection. DDoS means many sources overwhelming a service. Filtering from a CDN such as Cloudflare applies to traffic actually proxied through it: here, the proxied website and HTTP(S) tunnels. Direct TCP/UDP tunnels and client-control connections need network-level mitigation from the VPS provider or upstream network. Discuss that coverage with your provider. Keep required SSH and client-control access reachable, and test changes before tightening limits or firewall rules.', '<b>Giới hạn bảo vệ DDoS.</b> Giới hạn request/phiên trong ứng dụng giảm được một phần lạm dụng, nhưng không chặn được tấn công phân tán làm nghẽn đường truyền VPS. DDoS là nhiều nguồn cùng gây quá tải dịch vụ. Lọc qua CDN như Cloudflare chỉ áp dụng cho lưu lượng thực sự đi qua proxy đó: ở đây là website và tunnel HTTP(S) đã bật proxy. Tunnel TCP/UDP trực tiếp và kết nối điều khiển client cần biện pháp ở tầng mạng từ nhà cung cấp VPS hoặc mạng phía trên. Hỏi nhà cung cấp về phạm vi bảo vệ này. Giữ đường truy cập SSH và điều khiển client cần thiết, kiểm thử thay đổi trước khi siết giới hạn hoặc quy tắc firewall.')}</p>

<h2 id="verify">5. {T('Verify startup, HTTPS and administrator access', 'Kiểm tra khởi động, HTTPS và quyền quản trị')}</h2>
<p><b>VPS:</b></p>
{pre(HEALTH)}
<p>{T('Expect an active service and health JSON with <code>status: ok</code> and the installed version. The public HTTPS checks must succeed without <code>-k</code> when the edge/public certificate is ready. A loopback health success alone does not prove DNS, firewall, wildcard routing or browser trust works.', 'Kết quả cần có dịch vụ active và JSON health chứa <code>status: ok</code> cùng phiên bản đã cài. Kiểm tra HTTPS công khai phải thành công không cần <code>-k</code> khi chứng chỉ edge/công khai đã sẵn sàng. Health loopback thành công chưa chứng minh DNS, firewall, định tuyến wildcard hay độ tin cậy trình duyệt hoạt động.')}</p>
<p>{T('Open <code>https://example.com/console/</code>. Read the bootstrap credentials only in your private SSH terminal:', 'Mở <code>https://example.com/console/</code>. Chỉ đọc thông tin đăng nhập ban đầu trong terminal SSH riêng:')}</p>
{cmd('sudo cat /var/lib/proxvn/admin-password.txt')}
<p>{T('Sign in and change the password in the account settings. This file records the initial password and is not updated after a password change. Setting <code>ADMIN_PASSWORD</code> later is not a password-reset mechanism: admin seeding happens only when the database has no users. Never post the file, the environment, tokens or screenshots containing credentials in a support ticket.', 'Đăng nhập rồi đổi mật khẩu trong mục tài khoản. File này ghi mật khẩu ban đầu, không cập nhật theo lần đổi mật khẩu. Sửa <code>ADMIN_PASSWORD</code> về sau không phải cách reset: việc tạo admin chỉ chạy khi database chưa có user. Không đăng file này, file env, token hoặc ảnh chứa thông tin đăng nhập lên yêu cầu hỗ trợ.')}</p>

<h2 id="client">6. {T('Connect a local client to your server and verify the pin', 'Kết nối client local tới server của bạn và kiểm tra pin')}</h2>
<h3 id="discovery">{T('Recommended: clients fetch the certificate pin from your website', 'Khuyến nghị: client tự lấy pin chứng chỉ từ website của bạn')}</h3>
<p>{T('When <code>https://example.com</code> has a publicly trusted certificate (Cloudflare proxy as set up above, or your own certificate), nothing has to be distributed. A 9.x client given <code>--server tunnel.example.com:8882</code> without <code>--cert-pin</code> asks <code>https://tunnel.example.com</code> and then <code>https://example.com</code> for <code>/api/public/connection</code> over verified HTTPS and uses the published pins, but only when the published tunnel address is exactly the server you typed. Rotating <code>server.crt</code> or moving DNS to a new VPS then needs no new client download and no pin edits on users’ computers. If the website cannot be reached, the client falls back to the certificate it last trusted.', 'Khi <code>https://example.com</code> có chứng chỉ được tin cậy công khai (proxy Cloudflare như phần trên, hoặc chứng chỉ của bạn), không cần phát gì cho người dùng. Client 9.x chạy với <code>--server tunnel.example.com:8882</code> mà không có <code>--cert-pin</code> sẽ hỏi <code>/api/public/connection</code> ở <code>https://tunnel.example.com</code> rồi <code>https://example.com</code> qua HTTPS đã xác minh và dùng pin được công bố, chỉ khi địa chỉ tunnel công bố trùng đúng server bạn đã nhập. Khi đó thay <code>server.crt</code> hay chuyển DNS sang VPS mới không cần tải client mới và không phải sửa pin trên máy người dùng. Nếu không vào được website, client dùng chứng chỉ đã tin gần nhất.')}</p>
{pre('''proxvn --server tunnel.example.com:8882 http 3000''')}
<p>{T('If your tunnel hostname is not <code>tunnel.</code> + your website domain, or if you want clients to follow a change of tunnel hostname too, give the discovery URL instead; the client then takes both the address and the pins from the website:', 'Nếu hostname tunnel không phải <code>tunnel.</code> + domain website, hoặc muốn client đi theo cả khi đổi hostname tunnel, hãy dùng URL discovery; khi đó client lấy cả địa chỉ lẫn pin từ website:')}</p>
{pre('''proxvn --discovery-url https://example.com/api/public/connection http 3000''')}
<p>{T('To avoid repeating it, add <code>"discovery_url": "https://example.com/api/public/connection"</code> to <code>~/.proxvn/config.json</code> (without <code>server</code> or <code>cert_pin</code>), or set <code>PROXVN_DISCOVERY_URL</code>. The values come from Console → Connection settings, which also shows this URL. To migrate: publish the new server’s pin as <b>next pin</b>, move DNS or change the tunnel host, check that clients reconnect, then promote the new pin and clear the old one. A client that meets an unknown certificate reloads discovery once before failing, and never falls back to trusting it.', 'Để khỏi gõ lại, thêm <code>"discovery_url": "https://example.com/api/public/connection"</code> vào <code>~/.proxvn/config.json</code> (không kèm <code>server</code> hay <code>cert_pin</code>), hoặc đặt biến <code>PROXVN_DISCOVERY_URL</code>. Giá trị trả về lấy từ Console → Cài đặt kết nối, nơi cũng hiển thị URL này. Khi chuyển server: công bố pin của server mới làm <b>pin kế tiếp</b>, đổi DNS hoặc tunnel host, kiểm tra client kết nối lại, rồi nâng pin mới lên hiện tại và xóa pin cũ. Client gặp chứng chỉ lạ sẽ tải lại discovery một lần trước khi báo lỗi, và không bao giờ tự tin chứng chỉ đó.')}</p>
<p>{T('Use the manual pin below only when the website is not publicly trusted (for example a DNS-only site with the self-signed default), or for an offline/private setup.', 'Chỉ dùng pin thủ công bên dưới khi website không có chứng chỉ tin cậy công khai (ví dụ site DNS only dùng chứng chỉ tự ký mặc định), hoặc hệ thống nội bộ/không có Internet.')}</p>
<h3 id="manual-pin">{T('Fallback: distribute the pin manually', 'Dự phòng: phát pin thủ công')}</h3>
<p><b>VPS:</b> {T('calculate the control certificate’s SHA-256 over its DER bytes and send only this public hash to your users through a trusted channel:', 'tính SHA-256 trên byte DER của chứng chỉ điều khiển và gửi riêng hash công khai này cho người dùng qua kênh đáng tin:')}</p>
{pre(PIN)}
<p>{T('The result is 64 hexadecimal characters without colons. It is the hash of <code>server.crt</code>, not the website certificate. Back up both <code>server.crt</code> and its private key; unexpectedly replacing them changes the identity clients remember.', 'Kết quả là 64 ký tự hex không có dấu hai chấm. Đây là hash của <code>server.crt</code>, không phải chứng chỉ website. Sao lưu cả <code>server.crt</code> và khóa riêng; thay cặp này bất ngờ sẽ đổi danh tính client đã ghi nhớ.')}</p>
<p><b>{T('Local computer', 'Máy local')}:</b> {T('install a 9.x client from the official HTTPS download source, then paste the hash you verified. All examples below use a shell variable named PIN; its value is public, not a password.', 'cài client 9.x từ nguồn tải HTTPS chính thức rồi dán hash đã đối chiếu. Các ví dụ bên dưới dùng biến shell PIN; giá trị này công khai, không phải mật khẩu.')}</p>
{pre('''curl -fsSLo install-proxvn.sh https://proxvn.io.vn/install.sh
PROXVN_BASE=https://proxvn.io.vn sh install-proxvn.sh
PIN=PASTE_THE_VERIFIED_64_HEX_CHARACTER_HASH''')}
{pre(CLIENT)}
<p>{T('Run one tunnel per terminal and ensure the target service is already listening on that local port. These guest examples explicitly use <code>--token=</code> so an unrelated saved/environment token is not sent to the new server, and <code>--insecure=false</code> so an old <code>insecure: true</code> configuration cannot bypass the pin. On Windows PowerShell use <code>$pin = "..."</code> and <code>proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin $pin http 3000</code>. For a step-by-step local app test and other platforms, see the <a href="/blog/run-client">client tutorial</a> and <a href="/docs/cli">CLI reference</a>.', 'Chạy mỗi tunnel trong một terminal và bảo đảm dịch vụ đích đang nghe đúng cổng local. Các ví dụ khách này ghi rõ <code>--token=</code> để không gửi nhầm token tài khoản/môi trường đã lưu sang server mới, và <code>--insecure=false</code> để cấu hình cũ <code>insecure: true</code> không bỏ qua pin. Trên Windows PowerShell dùng <code>$pin = "..."</code> và <code>proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin $pin http 3000</code>. Xem bài <a href="/blog/run-client">hướng dẫn chạy client</a> và <a href="/docs/cli">tham chiếu CLI</a> để thử ứng dụng từng bước và dùng nền tảng khác.')}</p>
<p>{T('Without an explicit pin, a new self-hosted server is trusted on first use and stored by host:port in <code>~/.proxvn/known_servers.json</code>. That does not independently authenticate the first connection. Do not solve a certificate-change warning with <code>--insecure</code>; verify an intended rotation with the operator, then update the explicit/configured pin or only the affected remembered host entry.', 'Nếu không chỉ định pin, server tự host mới được tin cậy ở lần đầu và ghi nhớ theo host:port trong <code>~/.proxvn/known_servers.json</code>. Cách đó không xác thực độc lập được kết nối đầu. Không xử lý cảnh báo đổi chứng chỉ bằng <code>--insecure</code>; hãy xác nhận việc xoay chứng chỉ với người quản trị rồi cập nhật pin cấu hình/chỉ định hoặc chỉ bản ghi host tương ứng đã ghi nhớ.')}</p>
<h3>{T('Use an account on this server', 'Dùng tài khoản trên đúng server')}</h3>
<p>{T('Create/sign in to an account on <code>https://example.com/console/</code>, copy that account’s API key from Account, then save it locally. The login subcommand only writes a token; it does not contact or select a server. Do not append <code>--server</code> to login. Keep selecting your self-hosted server on tunnel commands, and do not reuse the official server’s account key here.', 'Tạo/đăng nhập tài khoản ở <code>https://example.com/console/</code>, chép API key của chính tài khoản đó trong mục Tài khoản rồi lưu ở máy local. Lệnh login chỉ ghi token, không liên hệ hoặc chọn server. Không gắn <code>--server</code> vào login. Vẫn chỉ định server tự host ở lệnh mở tunnel và không dùng nhầm key tài khoản của server chính thức tại đây.')}</p>
{pre('''proxvn login YOUR_OWN_SERVER_API_KEY
proxvn --server tunnel.example.com:8882 --insecure=false --cert-pin "$PIN" http 3000 --subdomain myapp''')}
<p>{T('The authenticated command intentionally omits <code>--token=</code> so it can use your own server’s saved API key. Check for an inherited <code>PROXVN_TOKEN</code> or a token in a selected/local JSON configuration: either can shadow the user configuration updated by login. Clear an unrelated environment token or select the correct server-specific configuration before connecting. See <a href="/docs/client#config">client configuration precedence</a>.', 'Lệnh có tài khoản cố ý bỏ <code>--token=</code> để dùng API key của chính server bạn đã lưu. Kiểm tra biến <code>PROXVN_TOKEN</code> đang kế thừa hoặc token trong JSON được chọn/local: chúng có thể lấn giá trị ở cấu hình user mà login vừa cập nhật. Bỏ token môi trường không liên quan hoặc chọn đúng cấu hình riêng cho server trước khi kết nối. Xem <a href="/docs/client#config">thứ tự ưu tiên cấu hình client</a>.')}</p>
<p>{T('Reserve the name in your own Console if you need lasting ownership. To avoid repeating flags, merge <code>server</code> and <code>cert_pin</code> into your existing <code>~/.proxvn/config.json</code> with an editor, preserving its token and other settings; do not overwrite that file with a sample. For several servers use separate <code>--config /path/to/own-server.json</code> files with the correct token per server.', 'Đăng ký tên ở Console của bạn nếu cần giữ quyền sở hữu lâu dài. Để khỏi lặp cờ, dùng trình soạn thảo thêm <code>server</code> và <code>cert_pin</code> vào <code>~/.proxvn/config.json</code> hiện có, giữ nguyên token cùng thiết lập khác; không ghi đè file bằng mẫu. Nếu dùng nhiều server, tách các file <code>--config /duong/dan/own-server.json</code> với token đúng cho từng server.')}</p>
{pre('''{
  "server": "tunnel.example.com:8882",
  "cert_pin": "PASTE_THE_VERIFIED_64_HEX_CHARACTER_HASH",
  "insecure": false,
  "token": "YOUR_OWN_SERVER_API_KEY",
  "lang": "en"
}''')}

<h2 id="config">7. {T('Files, configuration and HTTPS certificate replacement', 'File, cấu hình và thay chứng chỉ HTTPS')}</h2>
{_table([T('Path', 'Đường dẫn'), T('Content', 'Nội dung')], [
    ('<code>/opt/proxvn/proxvn-server</code>', T('Installed executable.', 'File chạy đã cài.')),
    ('<code>/opt/proxvn/frontend/</code>', T('Generated website, docs and Console.', 'Website đã sinh, tài liệu và Console.')),
    ('<code>/opt/proxvn/bin/</code>', T('Download binaries; verify these match your server major version.', 'Binary tải xuống; bảo đảm cùng major version với server.')),
    ('<code>/etc/proxvn/proxvn.env</code>', T('Service configuration, including secrets; root:proxvn, mode 0640.', 'Cấu hình dịch vụ gồm cả bí mật; root:proxvn, quyền 0640.')),
    ('<code>/var/lib/proxvn/</code>', T('Database, SQLite sidecars if present, control/HTTPS keys, initial credentials, optional generated jwt.secret and backups/.', 'Database, file phụ SQLite nếu có, khóa điều khiển/HTTPS, thông tin ban đầu, jwt.secret sinh tự động nếu dùng và backups/.')),
    ('<code>/etc/systemd/system/proxvn.service</code>', T('Service unit, executable arguments, sandbox and resource limits.', 'Unit dịch vụ, tham số chạy, sandbox và giới hạn tài nguyên.')),
])}
{pre('''sudoedit /etc/proxvn/proxvn.env
sudo systemctl restart proxvn
sudo systemctl is-active proxvn
curl --fail --show-error http://127.0.0.1:8881/health''')}
<p>{T('The following are the relevant non-secret entries, not a replacement for your whole environment file. Keep the existing JWT secret and admin/SMTP values. Keep an existing nginx bridge value <code>HTTP_PLAIN_ADDR=127.0.0.1:8880</code> instead of blindly copying <code>:80</code>. Use absolute paths; systemd EnvironmentFile is not a shell script and does not expand <code>$HOME</code> or another variable in a value.', 'Đây là các trường không bí mật liên quan, không phải mẫu để ghi đè toàn bộ file env. Giữ JWT secret và các giá trị admin/SMTP hiện có. Giữ <code>HTTP_PLAIN_ADDR=127.0.0.1:8880</code> nếu đang dùng cầu nginx, không chép mù quáng <code>:80</code>. Dùng đường dẫn tuyệt đối; EnvironmentFile của systemd không phải shell script và không mở rộng <code>$HOME</code> hay biến khác trong giá trị.')}</p>
{pre(CONFIG)}
<h3 id="ssh">{T('SSH tunnels without a client', 'Tunnel SSH không cần client')}</h3>
<p>{T('With the SSH gateway, users publish an app with the <code>ssh</code> command already on their computer (<a href="/docs/ssh">user guide</a>). <code>SSH_ON_HTTPS=true</code> accepts SSH on port 443 next to HTTPS, so no extra firewall rule is needed and users behind strict networks can connect. Users must connect to the DNS-only <code>tunnel</code> name, because a CDN proxy only forwards web traffic. New installations enable it; on an existing server, add these lines and restart:', 'SSH gateway cho phép người dùng đưa ứng dụng ra ngoài bằng lệnh <code>ssh</code> có sẵn trên máy (<a href="/docs/ssh">hướng dẫn người dùng</a>). <code>SSH_ON_HTTPS=true</code> nhận SSH ngay trên cổng 443 cạnh HTTPS, nên không cần mở thêm cổng firewall và người dùng ở mạng chặn chặt vẫn kết nối được. Người dùng phải kết nối tới tên <code>tunnel</code> để DNS only, vì proxy CDN chỉ chuyển lưu lượng web. Bản cài mới bật sẵn; với server đang chạy, thêm các dòng sau rồi khởi động lại:')}</p>
{pre(SSH_CONFIG)}
<p>{T('Anonymous tunnels run under the strict limits above, use random names only and show browser visitors a warning page; API-key tunnels have no such limits. Only <code>-R</code> forwards are accepted (no shell, command execution, sftp or other <code>-L</code> targets), and repeated invalid API keys block the source IP for 30 minutes. If abuse appears, set <code>SSH_ANONYMOUS=false</code>: account users keep working. The host key is created once in <code>/var/lib/proxvn/ssh_host_ed25519_key</code>; keep it in backups so users do not see a changed-key warning. Its fingerprint appears in Console → System and on the <a href="/docs/ssh#verify">SSH page</a>.', 'Tunnel ẩn danh chạy với giới hạn chặt ở trên, chỉ dùng tên ngẫu nhiên và hiện trang cảnh báo cho người xem bằng trình duyệt; tunnel có API key không bị các giới hạn này. Server chỉ nhận <code>-R</code> (không shell, không chạy lệnh, không sftp, không <code>-L</code> khác), và nhập sai API key nhiều lần sẽ chặn IP nguồn 30 phút. Nếu bị lạm dụng, đặt <code>SSH_ANONYMOUS=false</code>: người dùng có tài khoản vẫn dùng bình thường. Khóa host được tạo một lần tại <code>/var/lib/proxvn/ssh_host_ed25519_key</code>; giữ nó trong bản sao lưu để người dùng không gặp cảnh báo đổi khóa. Dấu vân tay hiện trong Console → Hệ thống và trên <a href="/docs/ssh#verify">trang SSH</a>.')}</p>
<p>{T('To install an already-issued HTTPS certificate covering both apex and wildcard, put its files on the VPS and copy them into the service’s readable state directory. Replace both source paths below. For a Cloudflare Origin CA certificate, create/download it for the two names in Cloudflare first, then switch to Full (strict) only after these files are active.', 'Để cài chứng chỉ HTTPS đã được cấp cho cả domain gốc và wildcard, đưa file lên VPS rồi chép vào thư mục dữ liệu mà dịch vụ đọc được. Thay cả hai đường dẫn nguồn bên dưới. Với Cloudflare Origin CA, trước tiên tạo/tải chứng chỉ cho hai tên trong Cloudflare, rồi chỉ chuyển sang Full (strict) sau khi các file đã hoạt động.')}</p>
{pre('''sudo install -o proxvn -g proxvn -m 0644 /path/to/fullchain.pem /var/lib/proxvn/wildcard.crt
sudo install -o proxvn -g proxvn -m 0600 /path/to/privkey.pem /var/lib/proxvn/wildcard.key
sudo systemctl restart proxvn
sudo journalctl -u proxvn -n 40 --no-pager
curl --fail --show-error --head https://example.com/''')}
<p>{T('Alternatively set both <code>HTTPS_CERT_FILE</code> and <code>HTTPS_KEY_FILE</code> to readable absolute paths. The systemd sandbox cannot read files under your home directory. The HTTPS reloader checks certificate changes, but your renewal process must deliver a matching readable pair; verify the public result after every renewal. Leave <code>TLS_CERT_FILE/TLS_KEY_FILE</code> alone unless you intentionally rotate the separate control certificate.', 'Hoặc đặt cả <code>HTTPS_CERT_FILE</code> và <code>HTTPS_KEY_FILE</code> thành đường dẫn tuyệt đối dịch vụ đọc được. Sandbox systemd không đọc file trong thư mục home của bạn. Bộ nạp HTTPS kiểm tra thay đổi chứng chỉ, nhưng quy trình gia hạn phải cung cấp cặp file khớp và đọc được; xác minh kết quả công khai sau mỗi lần gia hạn. Không đổi <code>TLS_CERT_FILE/TLS_KEY_FILE</code> trừ khi chủ động xoay chứng chỉ điều khiển riêng.')}</p>

<h2 id="smtp">8. {T('Optional SMTP and account email', 'SMTP và email tài khoản tùy chọn')}</h2>
<p>{T('SMTP is off by default. Add your own relay settings to the private environment file; every value below is an example. Use the relay’s SMTP password or app password, not a website/API key unrelated to SMTP. Port 465 uses implicit TLS; other supported relay ports require STARTTLS.', 'SMTP tắt mặc định. Thêm cấu hình relay của bạn vào file môi trường riêng; mọi giá trị bên dưới đều minh họa. Dùng mật khẩu SMTP hoặc mật khẩu ứng dụng của relay, không dùng API key website không liên quan SMTP. Cổng 465 dùng TLS ngay từ đầu; các cổng relay được hỗ trợ khác yêu cầu STARTTLS.')}</p>
{pre(SMTP)}
{pre('''sudo systemctl restart proxvn
sudo systemctl is-active proxvn
sudo journalctl -u proxvn -n 40 --no-pager''')}
<p>{T('In Console → Website settings → Email & security, inspect the SMTP status and send one test to your own address. Successful SMTP acceptance is not proof of Inbox delivery: check Inbox/Spam. Enable mandatory verification only after the full link flow works; it is a separate saved policy and only becomes effective with SMTP enabled. Do not publish your filled environment file. The local daily limit is separate from provider quotas.', 'Trong Console → Thiết lập website → Email & bảo mật, kiểm tra trạng thái SMTP và gửi một thư thử tới địa chỉ của bạn. SMTP chấp nhận thư chưa chứng minh thư đã vào Inbox: kiểm tra Inbox/Spam. Chỉ bật bắt buộc xác minh sau khi luồng liên kết hoạt động; đây là chính sách lưu riêng và chỉ có hiệu lực khi SMTP bật. Không công khai file env đã điền. Giới hạn gửi mỗi ngày trong ứng dụng độc lập với quota nhà cung cấp.')}</p>

<h2 id="backup">9. {T('Consistent backup and restore', 'Sao lưu nhất quán và khôi phục')}</h2>
<p>{T('Automatic maintenance creates consistent SQLite database snapshots with VACUUM INTO under <code>/var/lib/proxvn/backups/</code> every 24 hours by default, retaining seven days. Those files alone do not include your environment, JWT/control keys or website release. For an upgrade/rollback snapshot, stop the service and archive the complete state and matching application together. Never copy only a live <code>proxvn.db</code> while WAL writes may be pending.', 'Bảo trì tự động tạo snapshot SQLite nhất quán bằng VACUUM INTO trong <code>/var/lib/proxvn/backups/</code>, mặc định mỗi 24 giờ và giữ bảy ngày. Chỉ các file đó chưa gồm môi trường, JWT/khóa điều khiển hay bản website. Để sao lưu phục vụ nâng cấp/rollback, dừng dịch vụ rồi lưu toàn bộ dữ liệu cùng bản ứng dụng tương ứng. Không chép riêng <code>proxvn.db</code> đang chạy khi có thể còn ghi trong WAL.')}</p>
<p><b>VPS:</b> {T('this block restarts the service on exit, including when archiving fails. A stop briefly interrupts active tunnels.', 'khối lệnh này khởi động lại dịch vụ khi thoát, kể cả khi tạo archive lỗi. Việc dừng làm gián đoạn ngắn các tunnel đang hoạt động.')}</p>
{pre(BACKUP)}
<p>{T('Keep the printed archive path and hash, and copy the archive to a separate private/off-site backup location. It contains usable secrets; restrict access and encrypt it when storing elsewhere. Include any externally configured certificate/key paths and systemd overrides separately. Test recovery on another machine before you need it.', 'Lưu đường dẫn archive và hash được in ra, rồi chép archive tới nơi sao lưu riêng/ngoài VPS. Archive chứa bí mật dùng được; giới hạn truy cập và mã hóa khi lưu nơi khác. Sao lưu riêng các đường dẫn chứng chỉ/khóa tùy chỉnh ngoài cây dữ liệu và systemd override nếu có. Thử khôi phục trên máy khác trước khi cần dùng thật.')}</p>
<h3>{T('Restore the complete matching snapshot', 'Khôi phục snapshot đầy đủ tương ứng')}</h3>
<p>{T('For a systemd installation with the standard paths, set <code>archive</code> to the exact trusted backup. The fail-fast block checks that the archive exists, can be read completely and contains the required application/configuration/database/unit entries before stopping the service or moving anything. It creates a new private recovery directory and refuses to reuse an existing one. Current paths are moved aside instead of mixing old SQLite WAL/SHM files with a restored database. It restores the saved application, configuration and data together; do not use it for Docker. Schedule downtime and ensure enough disk space for both copies. If any later step fails, stop and inspect the error and preserved recovery directory; do not blindly rerun the block.', 'Với bản cài systemd dùng đường dẫn chuẩn, đặt <code>archive</code> thành đúng file sao lưu đáng tin. Khối lệnh dừng ngay khi lỗi, kiểm tra archive tồn tại, đọc được toàn bộ và có đủ các mục ứng dụng/cấu hình/database/unit bắt buộc trước khi dừng dịch vụ hoặc chuyển dữ liệu. Nó tạo thư mục khôi phục riêng mới và từ chối tái sử dụng thư mục đã có. Dữ liệu hiện tại được chuyển sang chỗ riêng để không trộn WAL/SHM cũ với database phục hồi. Khối này khôi phục đồng thời ứng dụng, cấu hình và dữ liệu; không dùng cho Docker. Hẹn thời gian ngừng và bảo đảm đủ đĩa chứa cả hai bản. Nếu bước sau đó thất bại, dừng lại kiểm tra lỗi và thư mục khôi phục đã giữ; không chạy lại mù quáng.')}</p>
{pre(RESTORE)}
<p>{T('If restoring only an automatic database snapshot instead, stop first, preserve the current whole data directory, then restore the snapshot to <code>proxvn.db</code> with owner <code>proxvn:proxvn</code> and mode 0600. Do not leave sidecars from a different database beside it. Preserve existing control certificates and JWT identity unless restoring those deliberately. Never run an older executable against a database already migrated by a newer schema.', 'Nếu chỉ khôi phục một snapshot database tự động, dừng dịch vụ trước, giữ bản toàn bộ thư mục dữ liệu hiện tại, rồi phục hồi snapshot thành <code>proxvn.db</code> với owner <code>proxvn:proxvn</code>, quyền 0600. Không để file phụ của database khác bên cạnh. Giữ chứng chỉ điều khiển và danh tính JWT hiện có trừ khi chủ động phục hồi chúng. Không chạy binary cũ trên database đã được schema mới nâng cấp.')}</p>

<h2 id="upgrade">10. {T('Upgrade a 9.x deployment safely', 'Nâng cấp bản triển khai 9.x an toàn')}</h2>
<ol><li>{T('Take the complete stopped-service snapshot above. Check release notes and stage the change if this server carries important traffic.', 'Tạo snapshot toàn bộ khi dừng dịch vụ như trên. Đọc ghi chú phát hành và thử trước nếu server phục vụ lưu lượng quan trọng.')}</li><li>{T('Keep the environment, database, control certificate/key and JWT secret. The installer preserves the existing environment/data and replaces the binary, frontend/download bundle and generated unit.', 'Giữ môi trường, database, chứng chỉ/khóa điều khiển và JWT secret. Installer giữ file môi trường/dữ liệu có sẵn và thay binary, frontend/gói tải cùng unit sinh tự động.')}</li><li>{T('Re-run the explicit official-source installer, then repeat health, HTTPS, account login and real HTTP/TCP/UDP checks from another network.', 'Chạy lại installer với nguồn chính thức chỉ định rõ, sau đó kiểm tra lại health, HTTPS, đăng nhập tài khoản và lưu lượng HTTP/TCP/UDP thật từ mạng khác.')}</li></ol>
{pre('''curl -fsSLo install-server.sh https://proxvn.io.vn/install-server.sh
sudo bash install-server.sh --source https://proxvn.io.vn
sudo systemctl is-active proxvn
curl --fail --show-error http://127.0.0.1:8881/health
sudo journalctl -u proxvn -n 80 --no-pager''')}
<p>{T('For this security release, upgrade <b>all</b> HTTP/TCP/UDP clients and the server to matching 9.x releases. An 8.x or unversioned peer is rejected; 9.x minor/patch releases are compatible. Existing old Console sessions must sign in again. Database migration 7 rejects duplicate emails after trimming and case folding instead of merging accounts; resolve any reported conflict with the owners. Keep client/server clocks synchronized within 30 seconds for UDP authentication. Roll back with the matching application and pre-upgrade database snapshot together.', 'Ở bản bảo mật này, nâng cấp <b>toàn bộ</b> client HTTP/TCP/UDP và server lên cùng dòng 9.x. Peer 8.x hoặc không có version bị từ chối; minor/patch trong 9.x tương thích. Phiên Console cũ cần đăng nhập lại. Migration database 7 từ chối email trùng sau khi bỏ khoảng trắng đầu/cuối và không phân biệt hoa thường, không tự gộp tài khoản; xử lý xung đột với chủ tài khoản nếu được báo. Đồng bộ đồng hồ client/server lệch không quá 30 giây để xác thực UDP. Khi rollback phải phục hồi cả ứng dụng và snapshot database trước nâng cấp tương ứng.')}</p>

<h2 id="docker">11. {T('Docker Compose alternative on Linux', 'Phương án Docker Compose trên Linux')}</h2>
<p>{T('Use this instead of the systemd installer. Install Docker Engine and the Compose plugin for your Linux distribution first. The supplied Compose file uses <code>network_mode: host</code>: it needs the same free host ports and firewall rules as the native server. The container runs as UID/GID 1000 and needs a writable persistent <code>./data</code> directory. The server image builds Go inside Docker, while a complete client-download set from <code>build-all.sh</code> additionally requires the Go version declared in <code>src/backend/go.mod</code>, Python 3, tar and sha256sum on the build machine.', 'Dùng cách này thay cho installer systemd. Cài Docker Engine và plugin Compose đúng bản Linux trước. Compose cung cấp dùng <code>network_mode: host</code>: cần cùng các cổng host còn trống và quy tắc firewall như server native. Container chạy UID/GID 1000 và cần thư mục <code>./data</code> bền vững ghi được. Image server biên dịch Go bên trong Docker; còn bộ client tải xuống đầy đủ từ <code>build-all.sh</code> cần thêm bản Go ghi trong <code>src/backend/go.mod</code>, Python 3, tar và sha256sum trên máy build.')}</p>
<p><b>VPS / {T('Linux build host', 'máy build Linux')}:</b> {T('use a fresh checkout, set your domains and public range in <code>.env</code> before starting. Leave <code>ADMIN_PASSWORD</code> empty to generate a private bootstrap password; never commit the filled file.', 'dùng checkout mới, sửa domain và dải cổng công khai trong <code>.env</code> trước khi chạy. Để <code>ADMIN_PASSWORD</code> trống để sinh mật khẩu ban đầu riêng; không commit file đã điền.')}</p>
{pre(DOCKER)}
<p>{T('<code>build-all.sh</code> generates the bilingual website, server/client bundles and checksum manifests. If you skip it and only build the server image, packaged server/Console functionality can run, but the bind-mounted <code>./bin</code> must be populated separately for client download links to work. Compose reads <code>.env</code> through <code>env_file</code> and explicitly overrides storage to <code>DATA_DIR=/data</code>, <code>DB_PATH=/data/proxvn.db</code>, website to <code>/app/frontend</code> and downloads to <code>/app/bin</code>. Do not substitute a different relative storage path.', '<code>build-all.sh</code> sinh website song ngữ, gói server/client và manifest checksum. Nếu bỏ bước này và chỉ build image server, server/Console đóng gói có thể chạy, nhưng cần tự điền <code>./bin</code> được bind mount để liên kết tải client hoạt động. Compose đọc <code>.env</code> qua <code>env_file</code> và ghi đè rõ nơi lưu thành <code>DATA_DIR=/data</code>, <code>DB_PATH=/data/proxvn.db</code>, website <code>/app/frontend</code>, gói tải <code>/app/bin</code>. Không thay bằng đường dẫn dữ liệu tương đối khác.')}</p>
{pre('''docker compose exec proxvn-server cat /data/admin-password.txt
docker compose exec proxvn-server id
docker compose restart proxvn-server
docker compose logs -f proxvn-server''')}
<p>{T('The bootstrap-password command is for a private terminal only. For an existing <code>data/</code>, inspect ownership before changing anything; do not blindly chown unrelated files or overwrite a valid database. After an environment change recreate the service with <code>docker compose up -d --force-recreate proxvn-server</code>; restart alone does not reload Compose’s changed container environment.', 'Lệnh xem mật khẩu ban đầu chỉ dùng trong terminal riêng. Với <code>data/</code> đã có, kiểm tra owner trước khi đổi; không chown mù quáng file không liên quan hoặc ghi đè database hợp lệ. Sau khi đổi môi trường, tạo lại dịch vụ bằng <code>docker compose up -d --force-recreate proxvn-server</code>; restart đơn thuần không nạp lại môi trường container đã đổi của Compose.')}</p>
<h3>{T('Docker backup and older storage migration', 'Sao lưu Docker và chuyển dữ liệu bản cũ')}</h3>
<p>{T('Stop the container and archive <code>data/</code>, private <code>.env</code>, Compose file and the exact release/image identity before recreating it. Keep SQLite WAL/SHM files with that stopped data directory. Older setups may have stored state inside <code>/app/data</code> rather than the bind mount: recover it from the stopped container before removal, verify its database/keys, and migrate into a separately backed-up host <code>data/</code> with UID/GID 1000. Do not remove the old container until the recovered data is verified.', 'Dừng container và lưu <code>data/</code>, <code>.env</code> riêng, file Compose cùng đúng định danh release/image trước khi tạo lại. Giữ WAL/SHM SQLite đi cùng thư mục dữ liệu đã dừng. Bản cũ có thể lưu trong <code>/app/data</code> bên trong container thay vì bind mount: lấy dữ liệu từ container đã dừng trước khi xóa, kiểm tra database/khóa rồi chuyển vào <code>data/</code> host đã được sao lưu riêng với UID/GID 1000. Chưa xóa container cũ khi chưa xác minh bản lấy ra.')}</p>
{pre(docker_recover)}
<p>{T('For optional monitoring set a private <code>GRAFANA_PASSWORD</code> of at least 16 characters in <code>.env</code>, then run <code>docker compose --profile monitoring up -d</code>. Prometheus 9090 and Grafana 3000 bind to loopback. Reach them with an SSH tunnel, not public firewall rules:', 'Nếu bật giám sát tùy chọn, đặt <code>GRAFANA_PASSWORD</code> riêng ít nhất 16 ký tự trong <code>.env</code> rồi chạy <code>docker compose --profile monitoring up -d</code>. Prometheus 9090 và Grafana 3000 bind loopback. Truy cập qua SSH tunnel, không mở firewall công khai:')}</p>
{pre('ssh -L 3000:127.0.0.1:3000 -L 9090:127.0.0.1:9090 ubuntu@203.0.113.10')}

<h2 id="troubleshoot">12. {T('Troubleshoot by layer', 'Xử lý lỗi theo từng lớp')}</h2>
{_table([T('Symptom', 'Hiện tượng'), T('Check and action', 'Kiểm tra và xử lý')], [
    (T('Installer stops on 443', 'Installer dừng ở cổng 443'), T('Run <code>sudo ss -lntp \'sport = :443\'</code>; identify the owner and plan a dedicated listener/IP. Do not kill an unknown website process.', 'Chạy <code>sudo ss -lntp \'sport = :443\'</code>; xác định chủ cổng và bố trí listener/IP riêng. Không kill tiến trình website chưa rõ.')),
    (T('Service not active', 'Dịch vụ không active'), T('Read <code>journalctl -u proxvn -n 100</code>, verify env syntax, state ownership and free 443/8882. Check <code>systemctl show proxvn -p MemoryMax -p MemoryCurrent -p NRestarts</code> for memory/restart evidence.', 'Đọc <code>journalctl -u proxvn -n 100</code>, kiểm tra cú pháp env, owner dữ liệu và cổng 443/8882 còn trống. Xem <code>systemctl show proxvn -p MemoryMax -p MemoryCurrent -p NRestarts</code> để kiểm tra RAM/restart.')),
    (T('Health works; website fails', 'Health được nhưng website lỗi'), T('Check DNS, provider/host firewall, Cloudflare certificate mode and origin certificate. Test the real HTTPS hostname without disabling verification.', 'Kiểm tra DNS, firewall nhà cung cấp/host, chế độ chứng chỉ Cloudflare và chứng chỉ origin. Thử hostname HTTPS thật, không tắt xác thực.')),
    (T('Client timeout', 'Client timeout'), T('Check the DNS-only tunnel record, <code>8882/tcp</code>, the selected <code>--server</code>, and the server listener. HTTP/TCP clients do not connect through the website’s proxied hostname.', 'Kiểm tra bản ghi tunnel DNS only, <code>8882/tcp</code>, <code>--server</code> đã chọn và listener server. Client HTTP/TCP không đi qua hostname website Proxied.')),
    (T('Certificate changed', 'Chứng chỉ đã đổi'), T('Stop and independently verify the control certificate pin. Restore the expected certificate/key from backup or coordinate an intended rotation; do not use --insecure.', 'Dừng và xác minh độc lập pin chứng chỉ điều khiển. Phục hồi cặp chứng chỉ/khóa đúng từ bản sao lưu hoặc phối hợp xoay có chủ đích; không dùng --insecure.')),
    (T('Tunnel opens but HTTP returns 502', 'Tunnel mở nhưng HTTP trả 502'), T('On the client machine run <code>curl http://127.0.0.1:3000</code>, check app port/host and <code>--host</code>; opening a tunnel does not start your local app.', 'Trên máy client chạy <code>curl http://127.0.0.1:3000</code>, kiểm tra cổng/host ứng dụng và <code>--host</code>; mở tunnel không tự chạy ứng dụng local.')),
    (T('UDP has no traffic', 'UDP không có lưu lượng'), T('Verify both peers are 9.x, 8882/udp and the assigned public UDP port are open, the local target speaks UDP, and clock skew is below 30 seconds.', 'Kiểm tra hai đầu đều 9.x, 8882/udp và cổng UDP công khai được cấp đã mở, đích local thực sự dùng UDP và đồng hồ lệch dưới 30 giây.')),
    (T('No public ports available', 'Hết cổng công khai'), T('Review allocations, PORT_EXCLUDE and busy listeners. Widen the configured range only after updating both firewalls and checking other services.', 'Xem các cổng đã cấp, PORT_EXCLUDE và listener đang bận. Chỉ mở rộng dải cấu hình sau khi cập nhật cả hai firewall và kiểm tra dịch vụ khác.')),
])}
<p>{T('For a guided fresh installation, follow the <a href="/blog/self-host-server">complete self-host tutorial</a>. For the local side, continue with the <a href="/blog/run-client">client tutorial</a>. Before asking for support collect version, sanitized logs, listener and DNS results; remove passwords, keys, email tokens and private links.', 'Để cài mới theo từng bước, xem <a href="/blog/self-host-server">bài thực hành tự host đầy đủ</a>. Phía máy local có <a href="/blog/run-client">bài thực hành chạy client</a>. Trước khi nhờ hỗ trợ, lấy version, log đã che bí mật, listener và kết quả DNS; xóa mật khẩu, key, token email và liên kết riêng.')}</p>
"""
    m.docs_page('self-host', title, desc, content)


def blog(m):
    """Return a standalone chronological server tutorial for either language."""
    T, pre, cmd = m.L, m.pre, m.cmd
    sections = [
        ('prepare', T('Machines and tools', 'Máy và công cụ')),
        ('dns', 'DNS / TLS'),
        ('install', T('Install', 'Cài đặt')),
        ('firewall', 'Firewall'),
        ('verify', T('Verify', 'Kiểm tra')),
        ('cert-pin', T('Control certificate', 'Chứng chỉ điều khiển')),
        ('local-demo', T('Local demo', 'Thử local')),
        ('account', T('Account', 'Tài khoản')),
        ('protocols', 'TCP / UDP'),
        ('smtp', 'SMTP'),
        ('backup', T('Backup', 'Sao lưu')),
        ('upgrade', T('Upgrade', 'Nâng cấp')),
    ]
    toc = ' · '.join(f'<a href="#{anchor}">{i}. {label}</a>' for i, (anchor, label) in enumerate(sections, 1))
    return {
        'slug': 'self-host-server',
        'title': T('Self-host ProxVN on Ubuntu: from a fresh VPS to your first real tunnel', 'Tự host ProxVN trên Ubuntu: từ VPS mới tới tunnel thực tế đầu tiên'),
        'desc': T('A complete practical tutorial with DNS records, copyable server/client commands, certificate pins, HTTPS tests, SMTP, backups and an upgrade plan.', 'Bài thực hành đầy đủ: DNS, lệnh server/client chép được, pin chứng chỉ, thử HTTPS, SMTP, sao lưu và kế hoạch nâng cấp.'),
        'content': f"""
<p class="lead">{T('The goal is a working service you can operate tomorrow, not just a green install message: your own website and Console, a verified client connection, an HTTPS tunnel from your laptop, and a recoverable server.', 'Mục tiêu là một dịch vụ ngày mai bạn vẫn vận hành được, không chỉ dòng cài đặt thành công: website và Console riêng, kết nối client đã kiểm chứng, tunnel HTTPS từ laptop và server có thể khôi phục.')}</p>
<div class="callout">{T('<b>Choose the right starting point:</b> to share a local app using the public ProxVN service, follow the <a href="/blog/run-client">client tutorial</a>. You only need the client on your own computer for that path. This self-hosting article is for running your own public server and domain, including its updates, users and backups. A <b>VPS</b> is an online computer rented from a hosting provider; budget separately for that rental and your domain. See the <a href="/docs/glossary">plain-language glossary</a> if the server terms are new.', '<b>Chọn đúng điểm bắt đầu:</b> để chia sẻ ứng dụng local qua dịch vụ ProxVN công khai, làm theo <a href="/blog/run-client">hướng dẫn client</a>. Với cách đó chỉ cần client trên máy của bạn. Bài tự host này dành cho việc chạy server và domain công khai riêng, bao gồm cập nhật, người dùng và sao lưu. <b>VPS</b> là máy tính online thuê từ nhà cung cấp hosting; bạn cần dự trù riêng tiền thuê máy và domain. Xem <a href="/docs/glossary">bảng thuật ngữ dễ hiểu</a> nếu chưa quen các từ về server.')}</div>
<p>{T('This walkthrough uses Ubuntu/Debian with systemd, an amd64/arm64 VPS, domain <code>example.com</code>, origin IP <code>203.0.113.10</code> and control host <code>tunnel.example.com</code>. Replace all example values. The address is reserved for documentation and is not a real ProxVN endpoint. Server and clients must use 9.x. A separate <a href="/docs/self-host#docker">Docker Compose path</a> is available if you prefer containers.', 'Bài này dùng Ubuntu/Debian có systemd, VPS amd64/arm64, domain <code>example.com</code>, IP origin <code>203.0.113.10</code> và host điều khiển <code>tunnel.example.com</code>. Thay toàn bộ giá trị minh họa. IP này dành cho tài liệu, không phải endpoint ProxVN thật. Server và client phải dùng 9.x. Có <a href="/docs/self-host#docker">phương án Docker Compose riêng</a> nếu bạn muốn chạy container.')}</p>
<nav aria-label="{T('On this page', 'Trong trang này')}"><p>{toc}</p></nav>

<h2 id="prepare">1. {T('Know which machine runs each command', 'Phân biệt máy chạy từng lệnh')}</h2>
<p>{T('Your rented <b>VPS</b> forwards public visitors to the right client. <b>Local</b> is your laptop/PC where the application runs. Install the server only on the VPS; install the client on the local machine. Friends and webhook providers visit the public HTTPS URL or assigned public TCP/UDP address. Your local router normally needs no inbound port mapping for the client’s outbound connection. The example <code>ubuntu</code> SSH username and documentation IP below must be replaced with the credentials/address for your own VPS.', '<b>VPS</b> bạn thuê chuyển người truy cập công khai tới đúng client. <b>Máy local</b> là laptop/PC đang chạy ứng dụng. Chỉ cài server lên VPS; cài client lên máy local. Bạn bè và dịch vụ webhook truy cập URL HTTPS hoặc địa chỉ TCP/UDP công khai được cấp. Router local thường không cần ánh xạ cổng vào cho kết nối đi ra từ client. Tên user SSH <code>ubuntu</code> và IP tài liệu trong ví dụ bên dưới phải được thay bằng user/địa chỉ của VPS bạn sở hữu.')}</p>
<p><b>VPS:</b> {T('connect with your real SSH username/IP and prepare tools. Keep this session open throughout firewall changes.', 'kết nối bằng user/IP SSH thật rồi chuẩn bị công cụ. Giữ phiên này mở khi chỉnh firewall.')}</p>
{pre('''ssh ubuntu@203.0.113.10
sudo apt-get update
sudo apt-get install -y curl ca-certificates openssl iproute2 dnsutils sqlite3 less
sudo ss -lntup
free -h
df -h /var
timedatectl status''')}
<p>{T('Before continuing, check that another site does not need port 443. The installer refuses an existing owner there. It can bridge an existing nginx on port 80 for the selected domain, but it does not configure shared HTTPS proxying. On a shared VPS read the <a href="/docs/self-host#prepare">coexistence notes</a> and decide the port/IP plan first.', 'Trước khi tiếp tục, kiểm tra website khác có đang cần cổng 443 không. Installer từ chối khi cổng này có chủ. Nó có thể làm cầu cho nginx có sẵn trên cổng 80 với domain đã chọn, nhưng không cấu hình HTTPS proxy dùng chung. Với VPS dùng chung, đọc <a href="/docs/self-host#prepare">lưu ý chạy cùng dịch vụ khác</a> và quyết định phương án cổng/IP trước.')}</p>

<h2 id="dns">2. {T('Create DNS records and choose your HTTPS trust model', 'Tạo DNS và chọn cách tin cậy HTTPS')}</h2>
<p>{T('<b>DNS</b> tells other computers which IP belongs to a domain. An <code>A</code> record points to an IPv4 address; <code>@</code> is your main domain and <code>*</code> covers subdomains such as <code>demo.example.com</code>. <b>HTTPS/TLS</b> encrypts the connection, and a trusted <b>certificate</b> lets a browser verify the website name. In Cloudflare instructions, <b>origin</b> means your VPS and <b>edge</b> means Cloudflare’s public gateway.', '<b>DNS</b> cho máy khác biết domain thuộc IP nào. Bản ghi <code>A</code> trỏ tới địa chỉ IPv4; <code>@</code> là domain chính, <code>*</code> áp dụng cho subdomain như <code>demo.example.com</code>. <b>HTTPS/TLS</b> mã hóa kết nối, còn <b>chứng chỉ</b> được tin cậy giúp trình duyệt xác minh tên website. Trong hướng dẫn Cloudflare, <b>origin</b> là VPS của bạn, <b>edge</b> là cổng công khai của Cloudflare.')}</p>
<p>{T('For this walkthrough create the following records in Cloudflare, with your real origin IP:', 'Trong bài thực hành này, tạo các bản ghi sau ở Cloudflare với IP origin thật của bạn:')}</p>
{_dns(m)}
<p>{T('Select SSL/TLS <b>Full</b> for the generated self-signed origin certificate. Wait for the Cloudflare edge certificate to be active for your apex/wildcard. The tunnel record stays <b>DNS only</b> because clients need raw TCP/UDP connections outside the website proxy. If DNS has an old AAAA record, fix it rather than leaving some users pointed at a different origin.', 'Chọn SSL/TLS <b>Full</b> khi dùng chứng chỉ origin tự ký được tạo sẵn. Đợi chứng chỉ edge Cloudflare hoạt động cho domain gốc/wildcard. Bản ghi tunnel giữ <b>DNS only</b> vì client cần kết nối TCP/UDP trực tiếp ngoài proxy website. Nếu DNS có AAAA cũ, sửa nó để tránh một số người dùng đi nhầm origin.')}</p>
{pre('''dig +short example.com A
dig +short first-test.example.com A
dig +short tunnel.example.com A''')}
<p>{T('Full encrypts the origin connection but does not authenticate that origin certificate. Once the basic flow works, install a certificate for <code>example.com</code> and <code>*.example.com</code> and choose Full (strict). Cloudflare Origin CA works for a proxied origin; direct browser access needs a publicly trusted CA instead. The server does not automatically obtain an ACME certificate. Follow the <a href="/docs/self-host#config">certificate installation commands</a> when hardening the setup.', 'Full mã hóa kết nối tới origin nhưng chưa xác thực chứng chỉ origin đó. Khi luồng cơ bản đã chạy, cài chứng chỉ cho <code>example.com</code> và <code>*.example.com</code> rồi chọn Full (strict). Cloudflare Origin CA dùng cho origin có proxy; truy cập trình duyệt trực tiếp cần CA công khai. Server không tự lấy chứng chỉ ACME. Làm theo <a href="/docs/self-host#config">lệnh cài chứng chỉ</a> khi hoàn thiện bảo mật.')}</p>

<h2 id="install">3. {T('Install the release on the VPS', 'Cài bản phát hành trên VPS')}</h2>
{pre(INSTALL)}
<p>{T('Read the script before executing it as root. It verifies downloaded bundle hashes, creates the service user, places the website/server/downloads under <code>/opt/proxvn</code>, writes the private environment under <code>/etc/proxvn</code>, and puts persistent state in <code>/var/lib/proxvn</code>. On shared hosts you can append <code>--no-tune --no-swap --no-nginx</code> if you manage host tuning, swap and nginx yourself; then supply any required HTTP bridge yourself.', 'Đọc script trước khi chạy root. Nó kiểm tra hash bundle tải xuống, tạo user dịch vụ, đặt website/server/gói tải trong <code>/opt/proxvn</code>, ghi môi trường riêng trong <code>/etc/proxvn</code> và giữ dữ liệu bền vững ở <code>/var/lib/proxvn</code>. Với máy dùng chung, có thể thêm <code>--no-tune --no-swap --no-nginx</code> nếu bạn tự quản lý tuning, swap và nginx; khi đó tự bố trí cầu HTTP nếu cần.')}</p>
<p>{T('The default tuning changes host-wide network/sysctl and journald settings, attempts 512–2048 MiB swap only when none exists, and installs service memory/file-descriptor limits. Busy public-range ports are excluded on first configuration and checked again at allocation time. Read the <a href="/docs/self-host#install">exact flag and resource-limit reference</a> rather than assuming the script only copies one executable.', 'Tuning mặc định thay đổi network/sysctl và journald toàn máy, thử tạo swap 512–2048 MiB chỉ khi chưa có, đồng thời cài giới hạn RAM/file descriptor cho dịch vụ. Cổng bận trong dải công khai được loại ở lần tạo cấu hình đầu và kiểm tra lại khi cấp phát. Đọc <a href="/docs/self-host#install">tham chiếu cờ và giới hạn tài nguyên cụ thể</a> thay vì coi script chỉ chép một file chạy.')}</p>

<h2 id="firewall">4. {T('Allow traffic without locking out SSH', 'Cho phép lưu lượng mà không tự khóa SSH')}</h2>
<p>{T('In both your cloud firewall and host firewall, allow 443/tcp, the optional HTTP front door 80/tcp, 8882/tcp+udp and your selected 10000–20000/tcp+udp public range. Keep the API 8881 on loopback. Preserve the real SSH port. If UFW is already active, these are additive rules; do not run reset/enable blindly:', 'Ở cả firewall cloud và firewall host, cho phép 443/tcp, cổng HTTP 80/tcp nếu dùng, 8882/tcp+udp và dải công khai 10000–20000/tcp+udp đã chọn. Giữ API 8881 trên loopback. Giữ đúng cổng SSH thực tế. Nếu UFW đã active, các lệnh này chỉ thêm quy tắc; không reset/enable mù quáng:')}</p>
{pre('''sudo ufw status verbose
sudo ufw allow 443/tcp
sudo ufw allow 80/tcp
sudo ufw allow 8882/tcp
sudo ufw allow 8882/udp
sudo ufw allow 10000:20000/tcp
sudo ufw allow 10000:20000/udp''')}
<p>{T('If another service owns a port inside the public range, add it to <code>PORT_EXCLUDE</code> in the saved environment. Example: <code>PORT_EXCLUDE=18787</code>. Do not expose dashboard port 8881 to make Console work: <code>https://example.com/console/</code> already routes through 443.', 'Nếu dịch vụ khác giữ cổng trong dải công khai, thêm vào <code>PORT_EXCLUDE</code> trong môi trường đã lưu. Ví dụ: <code>PORT_EXCLUDE=18787</code>. Không mở dashboard 8881 để làm Console hoạt động: <code>https://example.com/console/</code> đã đi qua cổng 443.')}</p>
<p>{T('<b>Plan for DDoS separately.</b> DDoS is an overload attack from many sources. ProxVN’s application request/session limits can reduce some abuse; they cannot prevent an attack from filling the VPS network connection. A CDN such as Cloudflare can apply its filtering only to traffic proxied through it, such as the website and HTTP(S) tunnels in this setup. Direct TCP/UDP tunnels and client-control traffic need network-level mitigation from your VPS provider or upstream network. Ask the provider what is covered, preserve required SSH/control access and test any firewall or limit changes.', '<b>Tính riêng phương án DDoS.</b> DDoS là tấn công gây quá tải từ nhiều nguồn. Giới hạn request/phiên trong ứng dụng ProxVN giảm được một phần lạm dụng, không ngăn được tấn công làm đầy đường truyền VPS. CDN như Cloudflare chỉ có thể lọc lưu lượng đi qua proxy của nó, chẳng hạn website và tunnel HTTP(S) trong cấu hình này. Tunnel TCP/UDP trực tiếp và lưu lượng điều khiển client cần biện pháp ở tầng mạng từ nhà cung cấp VPS hoặc mạng phía trên. Hỏi nhà cung cấp phạm vi được bảo vệ, giữ quyền truy cập SSH/điều khiển cần thiết và kiểm thử khi đổi firewall hoặc giới hạn.')}</p>

<h2 id="verify">5. {T('Confirm health and sign in privately', 'Xác nhận health và đăng nhập riêng')}</h2>
{pre(HEALTH)}
<p>{T('The service should be active, health should return JSON status ok and version 9.x, and both public HTTPS checks should succeed without disabling certificate verification. Open the Console in your browser, then retrieve the initial password in your private SSH session:', 'Dịch vụ cần active, health trả JSON status ok và version 9.x, cả hai kiểm tra HTTPS công khai thành công mà không tắt xác thực chứng chỉ. Mở Console trên trình duyệt rồi lấy mật khẩu ban đầu trong phiên SSH riêng:')}</p>
{cmd('sudo cat /var/lib/proxvn/admin-password.txt')}
<p>{T('Change the initial password after signing in. The bootstrap file is not a password manager and does not update when you change the account password. Keep it, the environment and all API keys out of screenshots and public support logs.', 'Đổi mật khẩu ban đầu sau khi đăng nhập. File ban đầu không phải trình quản lý mật khẩu, không cập nhật theo mật khẩu tài khoản sau khi đổi. Không để nó, file môi trường hoặc API key xuất hiện trong ảnh hay log hỗ trợ công khai.')}</p>

<h2 id="cert-pin">6. {T('Verify the control certificate before the first client connection', 'Kiểm tra chứng chỉ điều khiển trước lần kết nối client đầu')}</h2>
<p>{T('The client also needs to recognize the correct server. A <b>control certificate pin</b> is a public hash of that server’s connection certificate. You compare it through a trusted channel, then the client checks it when connecting. This protects the client-server connection independently of the browser’s website certificate. The hash can be shared; the certificate’s private key must stay private.', 'Client cũng cần nhận ra đúng server. <b>Pin chứng chỉ điều khiển</b> là mã băm công khai của chứng chỉ dùng cho kết nối tới server đó. Bạn đối chiếu mã qua kênh đáng tin, rồi client kiểm tra nó lúc kết nối. Cách này bảo vệ kết nối client–server riêng với chứng chỉ website mà trình duyệt dùng. Có thể chia sẻ mã băm; khóa riêng của chứng chỉ phải được giữ kín.')}</p>
<p><b>VPS:</b></p>
{pre(PIN)}
<p>{T('Copy this public 64-character hash through your trusted SSH session. This is the certificate on port 8882 (<code>server.crt</code>), not <code>wildcard.crt</code> used by the browser. The hash is over DER certificate bytes; an OpenSSL fingerprint with colon separators is a different display format. Keep the matching certificate/private key in your backup so clients retain the same server identity after a reinstall.', 'Chép hash công khai 64 ký tự này qua phiên SSH đáng tin. Đây là chứng chỉ cổng 8882 (<code>server.crt</code>), không phải <code>wildcard.crt</code> trình duyệt dùng. Hash được tính trên byte DER; fingerprint OpenSSL có dấu hai chấm là kiểu hiển thị khác. Giữ cặp chứng chỉ/khóa riêng tương ứng trong bản sao lưu để client vẫn nhận đúng danh tính server sau khi cài lại.')}</p>

<h2 id="local-demo">7. {T('Create a tiny local website and open a tunnel', 'Tạo website local nhỏ và mở tunnel')}</h2>
<p><b>{T('Local Linux/macOS terminal A', 'Terminal A trên máy Linux/macOS local')}:</b> {T('Python 3 serves the current folder, so choose a folder containing only files you intend to share. This binds to loopback and does not expose your home directory accidentally.', 'Python 3 phục vụ thư mục hiện tại, nên chọn thư mục chỉ chứa file bạn muốn chia sẻ. Lệnh bind loopback, tránh vô ý chia sẻ thư mục home.')}</p>
{pre('''mkdir -p proxvn-demo
cd proxvn-demo
python3 -m http.server 3000 --bind 127.0.0.1''')}
<p><b>{T('Local terminal B', 'Terminal B trên máy local')}:</b></p>
{pre('''curl --fail http://127.0.0.1:3000
curl -fsSLo install-proxvn.sh https://proxvn.io.vn/install.sh
PROXVN_BASE=https://proxvn.io.vn sh install-proxvn.sh
proxvn version
PIN=PASTE_THE_VERIFIED_64_HEX_CHARACTER_HASH
proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin "$PIN" http 3000''')}
<p>{T('For this first guest test, <code>--token=</code> prevents an unrelated saved or environment API key from being sent to the new server. <code>--insecure=false</code> overrides any saved insecure setting so certificate pin verification remains active.', 'Ở lần thử khách đầu tiên, <code>--token=</code> ngăn gửi nhầm API key đã lưu hoặc lấy từ môi trường sang server mới. <code>--insecure=false</code> ghi đè thiết lập insecure đã lưu để việc kiểm chứng pin vẫn hoạt động.')}</p>
<p>{T('Keep both terminals running. Copy the actual HTTPS URL printed by the client and open it from a phone on mobile data or another network. You should see the same demo directory listing as localhost. The subdomain is assigned dynamically; do not invent one and assume it exists. Stop the tunnel with Ctrl+C when finished. For Windows, Android, file sharing and running a persistent client, continue with the <a href="/blog/run-client">complete client tutorial</a>.', 'Giữ cả hai terminal chạy. Chép URL HTTPS thật do client in ra, mở từ điện thoại dùng dữ liệu di động hoặc mạng khác. Bạn phải thấy cùng danh sách thư mục demo như localhost. Subdomain được cấp động; không tự đoán tên rồi cho rằng đã có. Dừng tunnel bằng Ctrl+C khi xong. Với Windows, Android, chia sẻ file và chạy client lâu dài, xem <a href="/blog/run-client">bài hướng dẫn client đầy đủ</a>.')}</p>

<h2 id="account">8. {T('Attach the tunnel to your own account', 'Gắn tunnel với tài khoản của chính server')}</h2>
<p>{T('In your own Console, create/use the account that should own the tunnel and copy its API key from Account. Login only saves that key to the local user configuration; it does not choose a server or verify the key with an API call. Use this order:', 'Trong Console của bạn, tạo/dùng tài khoản sẽ sở hữu tunnel và lấy API key từ mục Tài khoản. Login chỉ lưu key vào cấu hình user local; nó không chọn server hay gọi API xác minh key. Dùng đúng thứ tự:')}</p>
{pre('''proxvn login YOUR_OWN_SERVER_API_KEY
proxvn --server tunnel.example.com:8882 --insecure=false --cert-pin "$PIN" http 3000 --subdomain myapp''')}
<p>{T('This authenticated example does not set <code>--token=</code>: it needs your saved own-server token. An existing <code>PROXVN_TOKEN</code> or a token in a selected/local JSON file can override the user configuration written by login. Remove an unrelated environment value or choose the correct configuration first; the <a href="/docs/client#config">client configuration reference</a> explains precedence.', 'Ví dụ có tài khoản này không đặt <code>--token=</code>: nó cần token của server bạn đã lưu. <code>PROXVN_TOKEN</code> có sẵn hoặc token trong file JSON được chọn/local có thể ghi đè cấu hình user mà login ghi. Bỏ giá trị môi trường không liên quan hoặc chọn đúng cấu hình trước; <a href="/docs/client#config">tham chiếu cấu hình client</a> giải thích thứ tự ưu tiên.')}</p>
<p>{T('Reserve <code>myapp</code> in your Console for durable ownership. Use the API key issued by this server, not a key from the official service. Do not append <code>--server</code> to the login subcommand. You can merge server, cert_pin and token into an existing JSON configuration later; the <a href="/docs/self-host#client">reference shows the fields</a> without overwriting your saved settings.', 'Đăng ký <code>myapp</code> trong Console để giữ quyền sở hữu lâu dài. Dùng API key do server này cấp, không dùng key của dịch vụ chính thức. Không thêm <code>--server</code> vào lệnh login. Sau đó có thể thêm server, cert_pin và token vào JSON hiện có; <a href="/docs/self-host#client">tài liệu tham chiếu có các trường</a> để bạn không ghi đè thiết lập đã lưu.')}</p>

<h2 id="protocols">9. {T('Verify TCP and UDP when you actually need them', 'Thử TCP và UDP khi bạn thực sự dùng')}</h2>
<p><b>{T('Local', 'Máy local')}:</b></p>
{pre('''proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin "$PIN" tcp 22
proxvn --server tunnel.example.com:8882 --insecure=false --token= --cert-pin "$PIN" udp 19132''')}
<p>{T('Run one at a time or in separate terminals. These examples require a real SSH server on local TCP 22 or a UDP game server on 19132; ProxVN does not create those services. From another network connect to the actual host:port printed by the client using the matching protocol. A successful control connection does not prove the assigned public port passes traffic. UDP additionally needs 8882/udp, the assigned public UDP port and clocks synchronized within 30 seconds.', 'Chạy từng lệnh hoặc tách terminal. Ví dụ cần SSH server thật trên TCP local 22 hoặc game server UDP trên 19132; ProxVN không tự tạo các dịch vụ đó. Từ mạng khác kết nối đúng host:port client in ra với đúng giao thức. Kết nối điều khiển thành công chưa chứng minh cổng công khai được cấp truyền được dữ liệu. UDP còn cần 8882/udp, cổng UDP công khai được cấp và đồng hồ hai đầu lệch không quá 30 giây.')}</p>

<h2 id="smtp">10. {T('Add email only after the core path works', 'Chỉ thêm email sau khi luồng chính hoạt động')}</h2>
<p><b>VPS:</b> {T('edit <code>/etc/proxvn/proxvn.env</code> with <code>sudoedit</code>, add your relay values below and keep the file private. These are placeholders, not working credentials.', 'sửa <code>/etc/proxvn/proxvn.env</code> bằng <code>sudoedit</code>, thêm thông số relay của bạn bên dưới và giữ file riêng tư. Đây là chỗ giữ mẫu, không phải thông tin đăng nhập dùng được.')}</p>
{pre(SMTP)}
{cmd('sudo systemctl restart proxvn')}
<p>{T('Port 587 requires STARTTLS in this mailer; 465 uses implicit TLS. In Console → Website settings → Email & security, send a test to yourself and check Inbox/Spam. Do not enable required email verification until registration/recovery links work end to end. SMTP acceptance is different from observing Inbox delivery.', 'Mailer yêu cầu STARTTLS ở cổng 587; cổng 465 dùng TLS ngay từ đầu. Trong Console → Thiết lập website → Email & bảo mật, gửi thử cho chính bạn rồi xem Inbox/Spam. Chưa bật bắt buộc xác minh email khi liên kết đăng ký/khôi phục chưa chạy hết luồng. SMTP chấp nhận thư khác với việc quan sát thư đã vào Inbox.')}</p>

<h2 id="backup">11. {T('Make a restorable snapshot before calling it done', 'Tạo snapshot khôi phục được trước khi coi là hoàn tất')}</h2>
<p><b>VPS:</b> {T('this briefly stops the service, archives the matching application/configuration/complete state (including any SQLite WAL files), and starts it again even if creating the archive fails.', 'khối này dừng ngắn dịch vụ, lưu cùng ứng dụng/cấu hình/toàn bộ dữ liệu (kể cả WAL SQLite nếu có), rồi khởi động lại dù tạo archive thất bại.')}</p>
{pre(BACKUP)}
<p>{T('Copy that private archive off the VPS and record its checksum. It contains credentials and keys: do not put it in the website or Git repository. Automatic daily database backups are useful but are not a substitute for the complete snapshot. The <a href="/docs/self-host#backup">restore procedure</a> moves the current state aside so restored databases are never mixed with stale WAL/SHM files.', 'Chép archive riêng này ra ngoài VPS và lưu checksum. Nó chứa thông tin đăng nhập và khóa: không đặt trong website hay Git. Backup database tự động hằng ngày hữu ích nhưng không thay thế snapshot đầy đủ. <a href="/docs/self-host#backup">Quy trình khôi phục</a> chuyển trạng thái hiện tại sang chỗ khác để database phục hồi không bị trộn WAL/SHM cũ.')}</p>

<h2 id="upgrade">12. {T('Know your next restart and upgrade commands', 'Nắm lệnh restart và nâng cấp cho lần sau')}</h2>
{pre('''sudoedit /etc/proxvn/proxvn.env
sudo systemctl restart proxvn
sudo journalctl -u proxvn -f''')}
<p>{T('For an upgrade, take a new full snapshot first, read the release notes, then re-run the installer with the official source. Existing environment/data are preserved; the application and generated unit are updated. Changing installer flags later does not rewrite the saved domain/port configuration. Upgrade all clients alongside a major protocol change; 9.x requires 9.x peers and old Console sessions may need to sign in again.', 'Khi nâng cấp, tạo snapshot đầy đủ mới trước, đọc release notes rồi chạy lại installer với nguồn chính thức. Môi trường/dữ liệu có sẵn được giữ; ứng dụng và unit sinh tự động được cập nhật. Đổi cờ installer về sau không ghi lại cấu hình domain/cổng đã lưu. Nâng cấp toàn bộ client khi có thay đổi major giao thức; 9.x cần peer 9.x và phiên Console cũ có thể phải đăng nhập lại.')}</p>
{pre('''curl -fsSLo install-server.sh https://proxvn.io.vn/install-server.sh
sudo bash install-server.sh --source https://proxvn.io.vn
curl --fail --show-error http://127.0.0.1:8881/health
curl --fail --show-error --head https://example.com/''')}
<p>{T('Before inviting users, confirm the real HTTPS link works from another network, the control certificate pin is verified, your account owns its intended name, the required public ports pass actual traffic, and the backup can be restored. When a check fails, use the <a href="/docs/self-host#troubleshoot">layer-by-layer troubleshooting table</a> rather than weakening TLS verification or exposing the private API.', 'Trước khi mời người dùng, xác nhận link HTTPS thật mở được từ mạng khác, pin điều khiển đã đối chiếu, tài khoản giữ đúng tên mong muốn, các cổng cần thiết truyền được lưu lượng thật và backup phục hồi được. Nếu kiểm tra lỗi, dùng <a href="/docs/self-host#troubleshoot">bảng xử lý theo từng lớp</a> thay vì giảm xác thực TLS hay mở API riêng ra ngoài.')}</p>
""",
    }
