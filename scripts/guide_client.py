"""Source-audited, bilingual client handbook and practical client tutorial.

The website generator passes its module object to build()/blog().  Importing
this file does not generate pages or change the current build language.
"""


def _plain_terms(m):
    """Explain the vocabulary before asking a first-time reader to use it."""
    L = m.L
    terms = [
        ("Client", L('The ProxVN program you install and run on your own computer. Its command is <code>proxvn</code>.', 'Chương trình ProxVN bạn cài và chạy trên máy của mình; lệnh gọi là <code>proxvn</code>.')),
        (L("Local server", "Server nội bộ (local server)"), L('Your website, API or game program running on your computer. Later sections may call this the app or backend; it is separate from the public ProxVN server.', 'Chương trình web, API hoặc game đang chạy trên máy của bạn. Các phần nâng cao còn gọi nó là ứng dụng hoặc backend; đây không phải máy chủ ProxVN công khai.')),
        ("Tunnel", L('The connection that carries visitors’ requests through ProxVN to your running app. It does not move your project to a hosting server.', 'Kết nối chuyển yêu cầu của người truy cập qua ProxVN tới ứng dụng đang chạy. Nó không chuyển dự án của bạn lên một máy chủ lưu trữ khác.')),
        ("localhost / 127.0.0.1", L('An address meaning “this same machine” from the program using it. It is not your public Internet address.', 'Địa chỉ có nghĩa là “chính máy này” đối với chương trình đang dùng nó; không phải địa chỉ Internet công khai của bạn.')),
        (L("Port", "Cổng (port)"), L('A number identifying which program to reach on a machine. If your page opens at <code>http://localhost:3000</code>, its local port is <code>3000</code>.', 'Con số cho biết cần kết nối tới chương trình nào trên một máy. Nếu trang mở tại <code>http://localhost:3000</code> thì cổng nội bộ là <code>3000</code>.')),
        (L("Config file", "File cấu hình (config)"), L('A file of saved settings, such as the server address and port, so you do not have to type them every time.', 'File lưu các thiết lập như địa chỉ server và cổng, để bạn không phải gõ lại mỗi lần chạy.')),
        ("API key", L('A private code that lets ProxVN link a tunnel to your account. Keep it secret like a password; it is not the public link you send to visitors.', 'Mã riêng cho phép ProxVN gắn tunnel với tài khoản của bạn. Giữ kín như mật khẩu; đây không phải đường link công khai để gửi người khác.')),
    ]
    items = "".join(f"<li><b>{term}:</b> {meaning}</li>" for term, meaning in terms)
    return f'''<div class="callout"><p><b>{L('A few words, in plain language', 'Vài từ cần biết, giải thích đơn giản')}</b></p><ul>{items}</ul>
<p><a href="/docs/glossary">{L('Open the plain-language glossary for more terms and examples', 'Xem bảng giải thích thuật ngữ bằng lời dễ hiểu và ví dụ')}</a>.</p></div>'''


def build(m):
    L, pre, cmd = m.L, m.pre, m.cmd
    title = L("Use ProxVN: complete client guide", "Hướng dẫn dùng ProxVN client")
    desc = L(
        "Install and verify the client on Linux, macOS, Windows and Termux; publish HTTP, TCP, UDP and folders; configure accounts, self-hosted servers and automatic startup.",
        "Cài và kiểm tra client trên Linux, macOS, Windows, Termux; mở HTTP, TCP, UDP, chia sẻ thư mục; cấu hình tài khoản, server riêng và tự khởi động.",
    )
    install_unix = """curl -fsSL https://__SITE_DOMAIN__/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"
proxvn version
proxvn --help"""
    install_windows = r"""$installer = Join-Path $env:TEMP 'proxvn-install.ps1'
Invoke-WebRequest -UseBasicParsing 'https://__SITE_DOMAIN__/install.ps1' -OutFile $installer
Get-Content -LiteralPath $installer
powershell.exe -NoProfile -ExecutionPolicy Bypass -File $installer
& "$env:LOCALAPPDATA\ProxVN\proxvn.exe" version"""
    apt_install = """curl -fsSL https://proxvn.io.vn/bin/apt/proxvn-archive-keyring.gpg | sudo tee /usr/share/keyrings/proxvn-archive-keyring.gpg >/dev/null
echo "deb [signed-by=/usr/share/keyrings/proxvn-archive-keyring.gpg] https://proxvn.io.vn/bin/apt stable main" | sudo tee /etc/apt/sources.list.d/proxvn.list >/dev/null
sudo apt update && sudo apt install proxvn
proxvn version"""
    dnf_install = """sudo curl -fsSLo /etc/yum.repos.d/proxvn.repo https://proxvn.io.vn/bin/rpm/proxvn.repo
sudo dnf install proxvn
proxvn version"""
    zypper_install = """sudo zypper addrepo https://proxvn.io.vn/bin/rpm/proxvn.repo
sudo zypper --gpg-auto-import-keys install proxvn
proxvn version"""
    package_file_install = (
        L("# Debian/Ubuntu (use the arm64 file on ARM)\n", "# Debian/Ubuntu (máy ARM dùng file arm64)\n")
        + "curl -fsSLO https://proxvn.io.vn/bin/apt/proxvn_latest_amd64.deb\n"
        + "sudo apt install ./proxvn_latest_amd64.deb\n"
        + L("# Fedora/RHEL/openSUSE (use the aarch64 file on ARM)\n", "# Fedora/RHEL/openSUSE (máy ARM dùng file aarch64)\n")
        + "curl -fsSLO https://proxvn.io.vn/bin/rpm/proxvn-latest.x86_64.rpm\n"
        + "sudo dnf install ./proxvn-latest.x86_64.rpm"
    )
    package_timer = (
        "systemctl list-timers proxvn-package-update.timer\n"
        + "sudo systemctl start proxvn-package-update.service   " + L("# check and upgrade now", "# kiểm tra và nâng cấp ngay") + "\n"
        + "journalctl -u proxvn-package-update.service -n 20\n"
        + "sudo systemctl disable --now proxvn-package-update.timer   " + L("# stop automatic upgrades", "# tắt tự nâng cấp")
    )
    update_commands = (
        "proxvn update --check      " + L("# compare with the latest release", "# so với bản phát hành mới nhất") + "\n"
        + "proxvn update              " + L("# download, verify and install now", "# tải, kiểm tra và cài ngay") + "\n"
        + "proxvn update --status     " + L("# show a staged update (no network)", "# xem bản đã tải sẵn (không dùng mạng)") + "\n"
        + "proxvn update --rollback   " + L("# return to the previous client", "# quay lại client trước đó")
    )
    manual_unix = L(
        "# Select exactly one filename from the table above.\n",
        "# Chọn đúng một tên file trong bảng phía trên.\n",
    ) + """(
  set -eu
  file=proxvn-linux-amd64
  base=https://__SITE_DOMAIN__
  download_dir=$(mktemp -d)
  curl -fL "$base/bin/SHA256SUMS-client.txt" -o "$download_dir/SHA256SUMS-client.txt"
  curl -fL "$base/bin/client/$file" -o "$download_dir/$file"
  awk -v n="$file" '$2 == n || $2 == "*" n { print }' \
    "$download_dir/SHA256SUMS-client.txt" > "$download_dir/SHA256SUMS-one.txt"
  test "$(wc -l < "$download_dir/SHA256SUMS-one.txt")" -eq 1
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$download_dir" && sha256sum -c SHA256SUMS-one.txt)
  else
    (cd "$download_dir" && shasum -a 256 -c SHA256SUMS-one.txt)
  fi
  mkdir -p "$HOME/.local/bin"
  install -m 755 "$download_dir/$file" "$HOME/.local/bin/proxvn"
  "$HOME/.local/bin/proxvn" version
)
export PATH="$HOME/.local/bin:$PATH"
"""
    manual_windows = r"""$base = 'https://__SITE_DOMAIN__'
$file = 'proxvn-windows-amd64.exe'
$dir = Join-Path $env:LOCALAPPDATA 'ProxVN'
$download = Join-Path $env:TEMP $file
$sums = (Invoke-WebRequest -UseBasicParsing "$base/bin/SHA256SUMS-client.txt").Content
$entry = @($sums -split '\r?\n' | Where-Object { $_ -match ('\s\*?' + [regex]::Escape($file) + '\s*$') })
if ($entry.Count -ne 1 -or $entry[0] -notmatch ('^(?<hash>[0-9a-fA-F]{64})[ \t]+\*?' + [regex]::Escape($file) + '[ \t]*$')) {
  throw 'Invalid SHA-256 manifest entry'
}
$expected = $Matches['hash']
Invoke-WebRequest -UseBasicParsing "$base/bin/client/$file" -OutFile $download
if ((Get-FileHash $download -Algorithm SHA256).Hash -ne $expected) { throw 'SHA-256 mismatch' }
New-Item -ItemType Directory -Force $dir | Out-Null
Move-Item -Force $download (Join-Path $dir 'proxvn.exe')
Unblock-File (Join-Path $dir 'proxvn.exe')
& (Join-Path $dir 'proxvn.exe') version"""
    if m.LANG == "vi":
        manual_windows = manual_windows.replace("Invalid SHA-256 manifest entry", "Mục SHA-256 trong manifest không hợp lệ").replace("SHA-256 mismatch", "SHA-256 không khớp")
    local_http = L("# Terminal 1: use a NEW empty demo directory, not your home or source folder.\n", "# Terminal 1: dùng thư mục demo MỚI và rỗng, không dùng thư mục nhà hoặc mã nguồn.\n") + """demo_dir=$(mktemp -d)
printf 'ProxVN client test\\n' > "$demo_dir/index.html"
python3 -m http.server 3000 --bind 127.0.0.1 --directory "$demo_dir"
"""
    local_windows = r"""$demo = Join-Path $env:TEMP ('proxvn-demo-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory $demo | Out-Null
'ProxVN client test' | Set-Content (Join-Path $demo 'index.html')
py -3 -m http.server 3000 --bind 127.0.0.1 --directory $demo"""
    config = """{
  "server": "__TUNNEL_HOST__:__TUNNEL_PORT__",
  "host": "127.0.0.1",
  "port": 3000,
  "proto": "http",
  "ui": false,
  "lang": """ + ('"vi"' if m.LANG == "vi" else '"en"') + "\n}"
    systemd = """mkdir -p "$HOME/.config/proxvn" "$HOME/.config/systemd/user"
chmod 700 "$HOME/.config/proxvn"
cat > "$HOME/.config/proxvn/client.json" <<'JSON'
""" + config + """
JSON
chmod 600 "$HOME/.config/proxvn/client.json"
PROXVN_BIN=$(command -v proxvn)
test -x "$PROXVN_BIN" || exit 1
cat > "$HOME/.config/systemd/user/proxvn-client.service" <<EOF
[Unit]
Description=ProxVN client HTTP tunnel

[Service]
ExecStart="$PROXVN_BIN" --config "%h/.config/proxvn/client.json"
Restart=on-failure
RestartSec=5
UMask=0077

[Install]
WantedBy=default.target
EOF
systemctl --user daemon-reload
systemctl --user enable --now proxvn-client
systemctl --user status proxvn-client --no-pager
journalctl --user -u proxvn-client -n 50 --no-pager"""
    task_windows = r"""$dir = Join-Path $env:USERPROFILE '.proxvn'
New-Item -ItemType Directory -Force $dir | Out-Null
$config = Join-Path $dir 'client-service.json'
$json = @'
""" + config + r"""
'@
[IO.File]::WriteAllText($config, $json, (New-Object Text.UTF8Encoding($false)))
$identity = [Security.Principal.WindowsIdentity]::GetCurrent().Name
icacls.exe $config /inheritance:r /grant:r "${identity}:F"
$exe = Join-Path $env:LOCALAPPDATA 'ProxVN\proxvn.exe'
if (-not (Test-Path -LiteralPath $exe)) { throw 'Install ProxVN first' }
$action = New-ScheduledTaskAction -Execute $exe -Argument ('--config "' + $config + '"')
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $identity
$principal = New-ScheduledTaskPrincipal -UserId $identity -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) `
  -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) `
  -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName 'ProxVN client' -Action $action -Trigger $trigger `
  -Principal $principal -Settings $settings -Description 'ProxVN HTTP tunnel' -Force
Start-ScheduledTask -TaskName 'ProxVN client'
Get-ScheduledTask -TaskName 'ProxVN client' | Select-Object TaskName, State
Get-ScheduledTaskInfo -TaskName 'ProxVN client'"""
    if m.LANG == "vi":
        task_windows = task_windows.replace("Install ProxVN first", "Hãy cài ProxVN trước")
    udp_echo = """python3 -u - <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.bind(("127.0.0.1", 9999))
print("UDP echo: 127.0.0.1:9999", flush=True)
while True:
    data, peer = s.recvfrom(65535)
    s.sendto(data, peer)
PY"""
    udp_probe = """python3 -c 'import socket,sys; s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM); s.settimeout(5); s.sendto(b"proxvn-udp",(sys.argv[1],int(sys.argv[2]))); print(s.recvfrom(65535)[0].decode())' __TUNNEL_HOST__ 12345"""
    content = f"""
<h1>{title}</h1>
<p class="lead">{L('Want someone else to open a website, game or folder from your computer? Install the ProxVN program, called the client, on the machine where that app or folder lives. This guide shows each step, from choosing the installation command to checking the address you give other people.', 'Bạn muốn người khác mở trang web, vào game hoặc xem thư mục từ máy của mình? Hãy cài chương trình ProxVN, gọi là client, trên máy có ứng dụng hoặc thư mục đó. Hướng dẫn này đi từng bước, từ chọn lệnh cài đặt tới kiểm tra địa chỉ gửi cho người khác.')}</p>
<p>{L('For normal use, you install only the client on your computer and use an existing public ProxVN server. You do not need to rent or install a server to follow this guide. The person opening a shared web page uses their usual browser. If you want to run the public server yourself, use the separate <a href="/docs/self-host">server installation guide</a>.', 'Khi dùng thông thường, bạn chỉ cài client trên máy của mình và kết nối tới server ProxVN công khai đang có sẵn. Bạn không cần thuê hay cài máy chủ để làm theo hướng dẫn này. Người mở trang web được chia sẻ dùng trình duyệt bình thường. Nếu muốn tự vận hành máy chủ công khai, xem riêng <a href="/docs/self-host">hướng dẫn cài server</a>.')}</p>
<p>{L('Keep your computer awake and connected to the Internet. Both your app and ProxVN must keep running: closing either program, shutting down or letting the computer sleep interrupts access. Installing ProxVN does not automatically start your website or game.', 'Giữ máy thức và có kết nối Internet. Cả ứng dụng của bạn lẫn ProxVN đều phải tiếp tục chạy: đóng một trong hai chương trình, tắt máy hoặc để máy ngủ sẽ làm gián đoạn truy cập. Cài ProxVN không tự khởi chạy trang web hay game giúp bạn.')}</p>
{_plain_terms(m)}
<div class="callout warn"><p>{L('Use a 9.x client with a 9.x server. Version 8.x clients cannot register with this release. A public URL does not add authentication to your own web application. Publish only services and folders you intend to expose.', 'Dùng client 9.x với server 9.x. Client 8.x không đăng ký được với bản server này. URL công khai không tự thêm đăng nhập cho ứng dụng web của bạn. Chỉ đưa ra Internet dịch vụ và thư mục thực sự muốn chia sẻ.')}</p></div>
<nav aria-label="{L('On this page', 'Trong trang này')}"><p><b>{L('Contents', 'Mục lục')}:</b> <a href="#install">{L('Install', 'Cài đặt')}</a> · <a href="#linux-packages">{L('Linux packages', 'Gói Linux')}</a> · <a href="#manual">SHA-256</a> · <a href="#first-http">HTTP</a> · <a href="#protocols">TCP / UDP / Share</a> · <a href="#account">{L('Account', 'Tài khoản')}</a> · <a href="#config">{L('Configuration', 'Cấu hình')}</a> · <a href="#self-host">{L('Own server', 'Server riêng')}</a> · <a href="#linux-service">systemd</a> · <a href="#windows-startup">Windows</a> · <a href="#reconnect">{L('Reconnects', 'Kết nối lại')}</a> · <a href="#troubleshooting">{L('Troubleshooting', 'Xử lý lỗi')}</a> · <a href="#update">{L('Update / remove', 'Cập nhật / gỡ')}</a></p></nav>

<h2 id="install">1. {L('Install the correct client', 'Cài đúng client cho máy của bạn')}</h2>
<p>{L('The installer downloads a matching executable and checks its SHA-256 against the published manifest before installing. Use HTTPS from the intended server. The scripts are available for review before execution.', 'Trình cài tải đúng file chạy và kiểm tra SHA-256 theo manifest đã công bố trước khi cài. Dùng nguồn HTTPS của server bạn tin cậy. Bạn có thể đọc script trước khi chạy.')}</p>
<h3>Linux / macOS</h3>
<p>{L('Prerequisites: curl (or wget for the installer itself), a CA certificate store, and sha256sum or shasum. On Debian/Ubuntu, install the tools below first. macOS normally already includes curl and shasum; do not run apt-get on macOS. If you want to read the script before running it, inspect <code>https://__SITE_DOMAIN__/install.sh</code> first.', 'Cần curl (hoặc wget để trình cài tải file), kho chứng chỉ CA và sha256sum hoặc shasum. Trên Debian/Ubuntu, cài công cụ bằng lệnh dưới trước. macOS thường đã có sẵn curl và shasum; không chạy apt-get trên macOS. Nếu muốn đọc script trước khi chạy, xem trực tiếp tại <code>https://__SITE_DOMAIN__/install.sh</code>.')}</p>
{pre('sudo apt-get update\nsudo apt-get install -y curl ca-certificates coreutils')}
{pre(install_unix)}
<p>{L('On Linux/macOS, the installer uses ~/.local/bin for a normal user and /usr/local/bin only when run as root; it does not invoke sudo. Termux uses $PREFIX/bin. Read the reported destination. If proxvn is not found in a new shell, use its full path or add the directory to PATH:', 'Trên Linux/macOS, trình cài dùng ~/.local/bin với tài khoản thông thường và chỉ dùng /usr/local/bin khi chạy bằng root; trình cài không tự gọi sudo. Termux dùng $PREFIX/bin. Đọc đường dẫn được báo sau khi cài. Nếu mở shell mới chưa tìm được proxvn, chạy bằng đường dẫn đầy đủ hoặc thêm thư mục vào PATH:')}</p>
{pre('export PATH="$HOME/.local/bin:$PATH"\ncommand -v proxvn\nproxvn version')}
<p>{L('For a normal-user Linux/macOS install in ~/.local/bin, put that export in ~/.bashrc for Bash or ~/.zshrc for Zsh. Choose the startup file for the shell you actually use.', 'Với bản cài Linux/macOS tại ~/.local/bin bằng tài khoản thông thường, thêm dòng export vào ~/.bashrc nếu dùng Bash hoặc ~/.zshrc nếu dùng Zsh. Chọn đúng file khởi động của shell bạn đang dùng.')}</p>
<h3 id="linux-packages">{L('Linux · package manager (APT, DNF, zypper)', 'Linux · trình quản lý gói (APT, DNF, zypper)')}</h3>
<p>{L("Prefer your distribution's package manager? The signed ProxVN repository installs /usr/bin/proxvn for every user on x86-64 and ARM64 and keeps it current with proxvn-package-update.timer: every six hours it upgrades only the proxvn package, only from this repository. Choose the commands for your distribution.", 'Muốn dùng trình quản lý gói của bản phân phối? Kho ProxVN có chữ ký sẽ cài /usr/bin/proxvn cho mọi tài khoản trên x86-64 và ARM64, đồng thời tự cập nhật bằng proxvn-package-update.timer: mỗi sáu giờ chỉ nâng cấp gói proxvn và chỉ lấy từ kho này. Chọn lệnh theo bản phân phối của bạn.')}</p>
<p><b>Debian · Ubuntu · Linux Mint · Pop!_OS</b></p>
{pre(apt_install)}
<p><b>Fedora · RHEL · Rocky Linux · AlmaLinux</b></p>
{pre(dnf_install)}
<p><b>openSUSE</b></p>
{pre(zypper_install)}
<p>{L('Prefer a package file? Download it and install it locally; the package registers the repository, so it also updates automatically:', 'Muốn cài từ file gói? Tải file rồi cài trực tiếp; gói tự thêm kho ProxVN nên vẫn tự cập nhật:')} <a href="/bin/apt/proxvn_latest_amd64.deb">.deb x86-64</a> · <a href="/bin/apt/proxvn_latest_arm64.deb">.deb ARM64</a> · <a href="/bin/rpm/proxvn-latest.x86_64.rpm">.rpm x86-64</a> · <a href="/bin/rpm/proxvn-latest.aarch64.rpm">.rpm ARM64</a>.</p>
{pre(package_file_install)}
<p>{L('Check or control automatic package updates. A tunnel that is already running keeps its version until you restart it, so restart your own proxvn service after an upgrade. To stop automatic upgrades, set PROXVN_AUTO_UPDATE=false in /etc/default/proxvn or disable the timer.', 'Kiểm tra hoặc điều khiển việc tự cập nhật gói. Tunnel đang chạy giữ phiên bản cũ cho tới khi khởi động lại, vì vậy hãy khởi động lại service proxvn của bạn sau khi nâng cấp. Muốn tắt tự nâng cấp, đặt PROXVN_AUTO_UPDATE=false trong /etc/default/proxvn hoặc tắt timer.')}</p>
{pre(package_timer)}
<p>{L('Use one installation method per machine. If you used the one-line installer before, remove ~/.local/bin/proxvn (or /usr/local/bin/proxvn), because those directories usually come before /usr/bin in PATH. For a packaged client, proxvn update only points you to apt, dnf or zypper; it never replaces a file owned by the package manager.', 'Mỗi máy chỉ nên dùng một cách cài. Nếu trước đó đã dùng lệnh cài một dòng, hãy xóa ~/.local/bin/proxvn (hoặc /usr/local/bin/proxvn), vì các thư mục này thường đứng trước /usr/bin trong PATH. Với client cài bằng gói, proxvn update chỉ hướng dẫn dùng apt, dnf hoặc zypper; nó không bao giờ thay file do trình quản lý gói quản lý.')}</p>
<h3>Windows 64-bit · PowerShell</h3>
{pre(install_windows)}
<p>{L('The installer puts the executable in %LOCALAPPDATA%\\ProxVN\\proxvn.exe and adds that directory to your user PATH. Open a new PowerShell window, then run proxvn version and proxvn --help. The command above uses a process-only execution-policy override for the inspected installer; it does not permanently lower the machine policy. Managed-device policy can still block execution.', 'Trình cài đặt file tại %LOCALAPPDATA%\\ProxVN\\proxvn.exe và thêm thư mục này vào PATH của tài khoản. Mở PowerShell mới rồi chạy proxvn version và proxvn --help. Lệnh trên chỉ ghi đè chính sách thực thi cho tiến trình cài đã đọc; không hạ chính sách vĩnh viễn của máy. Chính sách thiết bị do tổ chức quản lý vẫn có thể chặn chạy.')}</p>
{pre('Get-Command proxvn\nproxvn version\nproxvn --help')}
<h3>Android · Termux ARM64</h3>
{pre('pkg update\npkg install curl coreutils python\ncurl -fsSL https://__SITE_DOMAIN__/install.sh -o "$TMPDIR/proxvn-install.sh"\nsh "$TMPDIR/proxvn-install.sh"\nproxvn version\nproxvn http 3000')}
<p>{L('Only ARM64 Termux is included; this is a command-line binary, not an APK. It installs in $PREFIX/bin. Keep Termux and the local application running and account for Android battery/background restrictions. A phone going to sleep or losing connectivity interrupts access.', 'Bản Android chỉ dành cho Termux ARM64; đây là file chạy dòng lệnh, không phải APK. Client được cài vào $PREFIX/bin. Giữ Termux và ứng dụng nội bộ hoạt động, đồng thời kiểm tra giới hạn chạy nền/tiết kiệm pin của Android. Điện thoại ngủ hoặc mất mạng sẽ gián đoạn truy cập.')}</p>

<h2 id="manual">2. {L('Install and verify SHA-256 from the command line', 'Cài và kiểm tra SHA-256 bằng dòng lệnh')}</h2>
<div class="table-wrap"><table><thead><tr><th>{L('Platform', 'Nền tảng')}</th><th>{L('Filename used by the commands', 'Tên file được dùng trong lệnh')}</th></tr></thead><tbody>
<tr><td>Linux x86-64</td><td><code>proxvn-linux-amd64</code></td></tr>
<tr><td>Linux ARM64</td><td><code>proxvn-linux-arm64</code></td></tr>
<tr><td>macOS Intel</td><td><code>proxvn-darwin-amd64</code></td></tr>
<tr><td>macOS Apple Silicon</td><td><code>proxvn-darwin-arm64</code></td></tr>
<tr><td>Windows x64</td><td><code>proxvn-windows-amd64.exe</code></td></tr>
<tr><td>Android Termux ARM64</td><td><code>proxvn-android-arm64</code></td></tr>
</tbody></table></div>
<p>{L('On Unix, uname -s and uname -m identify the OS and architecture: x86_64 maps to amd64; aarch64/arm64 maps to arm64. The following block installs to ~/.local/bin only after one matching manifest entry verifies successfully. Change the filename for macOS/Linux ARM64.', 'Trên Unix, uname -s và uname -m cho biết hệ điều hành/kiến trúc: x86_64 tương ứng amd64; aarch64/arm64 tương ứng arm64. Khối sau chỉ cài vào ~/.local/bin khi tìm đúng một mục trong manifest và kiểm tra thành công. Đổi tên file cho macOS/Linux ARM64.')}</p>
{pre('uname -s\nuname -m')}
{pre(manual_unix)}
<p>{L('Expected checksum result: the selected filename followed by OK. A mismatch, missing entry or download failure is a stop condition; do not install with verification disabled. Checksums protect against corruption and mismatched artifacts; an HTTPS source you trust is still required. On macOS, if a verified download has a quarantine attribute, remove it only from this specific file:', 'Kết quả checksum cần có tên file đã chọn kèm OK. Nếu không khớp, thiếu mục hoặc tải lỗi thì dừng; không bỏ kiểm tra để cố cài. Checksum giúp phát hiện file hỏng/sai bản; bạn vẫn cần nguồn HTTPS đáng tin cậy. Trên macOS, nếu file đã xác minh bị gắn quarantine, chỉ gỡ thuộc tính trên chính file đó:')}</p>
{pre('xattr -d com.apple.quarantine "$HOME/.local/bin/proxvn"\n"$HOME/.local/bin/proxvn" version')}
<h3>{L('Install and verify with PowerShell', 'Cài và kiểm tra bằng PowerShell')}</h3>
{pre(manual_windows)}
<p>{L('These PowerShell commands deliberately use the full executable path. For a stable user PATH, use the installer or add %LOCALAPPDATA%\\ProxVN through Windows Environment Variables and reopen PowerShell. Windows ARM and 32-bit binaries are not included in this release.', 'Các lệnh PowerShell trên chủ động dùng đường dẫn đầy đủ tới chương trình. Để có PATH ổn định, dùng trình cài hoặc thêm %LOCALAPPDATA%\\ProxVN trong Environment Variables của Windows rồi mở lại PowerShell. Bản phát hành này không có file riêng cho Windows ARM hoặc 32-bit.')}</p>

<h2 id="first-http">3. {L('Verify an HTTP tunnel end to end', 'Kiểm tra tunnel HTTP từ đầu tới cuối')}</h2>
<p>{L('Use three terminals. Python 3 is only for this harmless test page; your real app can be Node, Go, PHP, Python or another HTTP server. Do not serve your home directory or a repository containing .env files. HTTPS terminates at the public server; this example forwards plain local HTTP.', 'Dùng ba terminal. Python 3 chỉ để tạo trang thử an toàn; ứng dụng thật có thể là Node, Go, PHP, Python hoặc HTTP server khác. Không mở thư mục nhà hay repo có file .env. HTTPS kết thúc tại server công khai; ví dụ này chuyển tiếp tới HTTP thuần trong máy.')}</p>
{pre(local_http)}
<p>{L('Windows terminal 1 (requires Python 3 and its py launcher):', 'Terminal 1 trên Windows (cần Python 3 và py launcher):')}</p>
{pre(local_windows)}
<p>{L('Terminal 2: prove the backend is reachable before opening a tunnel. On Windows use curl.exe instead of PowerShell’s curl alias.', 'Terminal 2: xác nhận backend truy cập được trước khi mở tunnel. Trên Windows dùng curl.exe để tránh alias curl của PowerShell.')}</p>
{pre('curl -i http://127.0.0.1:3000/\nproxvn http 3000 --host 127.0.0.1 --ui=false')}
<p>{L('The local request must return HTTP 200 and ProxVN client test. In client logs, wait for “HTTP tunnel online” (or the equivalent localized message) and copy the actual https://&lt;assigned-name&gt;.__HTTP_DOMAIN__ URL. A successful TLS connection alone does not prove the backend works.', 'Request nội bộ phải trả HTTP 200 và ProxVN client test. Trong log client, chờ “Tunnel HTTP đang hoạt động” (hoặc thông báo tương đương) rồi chép URL https://&lt;tên-được-cấp&gt;.__HTTP_DOMAIN__ thực tế. Kết nối TLS thành công chưa đủ để chứng minh backend hoạt động.')}</p>
<p>{L('Terminal 3, preferably on a different Internet connection: replace the example name with the printed URL.', 'Terminal 3, nên thử từ một kết nối Internet khác: thay tên ví dụ bằng URL thực tế được in ra.')}</p>
{pre('curl -i https://YOUR-ASSIGNED-NAME.__HTTP_DOMAIN__/')}
<p>{L('Expect the same HTTP 200 and body as the local request. Keep terminals 1 and 2 running. Ctrl+C in the client terminal stops publishing; Ctrl+C in terminal 1 stops only the sample app. The client command does not start your backend for you.', 'Kết quả phải có cùng HTTP 200 và nội dung như request nội bộ. Giữ terminal 1 và 2 hoạt động. Ctrl+C tại terminal client sẽ dừng chia sẻ; Ctrl+C tại terminal 1 chỉ dừng ứng dụng thử. Lệnh client không tự chạy backend giúp bạn.')}</p>
<h3>{L('Forward a different local host', 'Chuyển tiếp tới host nội bộ khác')}</h3>
{pre('proxvn http 8080 --host 192.168.1.50\nproxvn --proto http --host 192.168.1.50 --port 8080 --ui=false')}
<p>{L('These two forms target the same LAN service. The positional port must be a number: use http 8080 --host web, not http web:8080. If the app is inside a container, either publish its port on the host and run this native client on the host, or use a network where the client can resolve/reach that container. localhost inside a container is that container itself. The repository does not ship a dedicated client container image.', 'Hai cách trên cùng trỏ tới một dịch vụ LAN. Port ở vị trí tham số phải là số: dùng http 8080 --host web, không dùng http web:8080. Nếu app nằm trong container, công bố port lên host rồi chạy client gốc trên host, hoặc đặt client trong mạng có thể phân giải/kết nối tới container đó. localhost trong container là chính container ấy. Repo chưa cung cấp image container riêng cho client.')}</p>

<h2 id="protocols">4. {L('Choose HTTP, TCP, UDP or a protected folder share', 'Chọn HTTP, TCP, UDP hoặc chia sẻ thư mục có mật khẩu')}</h2>
<div class="table-wrap"><table><thead><tr><th>{L('Need', 'Nhu cầu')}</th><th>{L('Command', 'Lệnh')}</th><th>{L('Connect with', 'Cách truy cập')}</th></tr></thead><tbody>
<tr><td>Web / API / webhook</td><td><code>proxvn http 3000</code></td><td>HTTPS URL</td></tr>
<tr><td>SSH / Minecraft Java / RDP</td><td><code>proxvn tcp 22</code></td><td>{L('Assigned host + TCP port', 'Host + port TCP được cấp')}</td></tr>
<tr><td>Minecraft Bedrock / UDP app</td><td><code>proxvn udp 19132</code></td><td>{L('Assigned host + UDP port', 'Host + port UDP được cấp')}</td></tr>
<tr><td>{L('Folder in browser / WebDAV', 'Thư mục qua trình duyệt / WebDAV')}</td><td><code>proxvn share ./public-files --permissions r</code></td><td>{L('HTTPS + share username/password', 'HTTPS + tài khoản/mật khẩu chia sẻ')}</td></tr>
</tbody></table></div>
<h3>TCP: SSH / Remote Desktop</h3>
<p>{L('First confirm the service is already listening. Do not install or expose an SSH/RDP/database server merely to test the tunnel. Keep the service’s own authentication, security updates and access controls enabled. A TCP tunnel does not add encryption to a protocol that is otherwise plaintext.', 'Trước hết xác nhận dịch vụ đã lắng nghe. Không cài hoặc công khai SSH/RDP/database chỉ để thử tunnel. Giữ đăng nhập, bản vá và kiểm soát truy cập của chính dịch vụ. Tunnel TCP không tự bổ sung mã hóa cho một giao thức vốn truyền rõ.')}</p>
{pre('proxvn tcp 22 --host 127.0.0.1 --ui=false')}
<p>{L('Read the assigned host:port in the client output. From the other machine, replace 12345 and your-user below; 12345 is an example public port, not the local SSH port.', 'Đọc host:port được cấp trong kết quả client. Từ máy còn lại, thay 12345 và your-user dưới đây; 12345 là port công khai minh họa, không phải port SSH nội bộ.')}</p>
{pre('ssh -p 12345 your-user@__TUNNEL_HOST__')}
<p>{L('For an existing Windows RDP host, run the client on the host with proxvn tcp 3389. From a second Windows machine use the assigned public port:', 'Với máy Windows đã bật RDP, chạy client trên máy đó bằng proxvn tcp 3389. Từ máy Windows khác, dùng port công khai được cấp:')}</p>
{pre('proxvn tcp 3389 --host 127.0.0.1\nmstsc.exe /v:__TUNNEL_HOST__:12345')}
<h3>{L('UDP: test datagrams before a game', 'UDP: thử datagram trước khi mở game')}</h3>
<p>{L('A UDP tunnel needs outbound TCP to the control port and UDP to the same server port; the public assigned port must also be reachable over UDP. A TCP connect test or curl is not a UDP test. On Linux/macOS/Termux with Python 3, terminal 1 starts a local echo service:', 'Tunnel UDP cần TCP đi ra cổng điều khiển và UDP đi ra cùng cổng server; port công khai được cấp cũng phải truy cập được qua UDP. Thử kết nối TCP hay curl không chứng minh UDP hoạt động. Trên Linux/macOS/Termux có Python 3, terminal 1 chạy dịch vụ echo:')}</p>
{pre(udp_echo)}
{cmd('proxvn udp 9999 --host 127.0.0.1 --ui=false')}
<p>{L('Run the next probe from another machine, replacing 12345 with the printed UDP port. Expected output is exactly proxvn-udp. On Windows use py -3 instead of python3 for this one-line probe.', 'Chạy lệnh kiểm tra tiếp theo từ máy khác, thay 12345 bằng port UDP được in ra. Kết quả cần đúng là proxvn-udp. Trên Windows, thay python3 bằng py -3 trong lệnh một dòng này.')}</p>
{pre(udp_probe)}
<p>{L('For a real game, stop the echo demo and forward the game’s actual UDP port, for example proxvn udp 19132 for Minecraft Bedrock or proxvn udp 8211 for a configured Palworld server. Minecraft Java uses TCP, commonly 25565. Games with multiple gameplay/query ports can require multiple tunnels and a changed advertised port; a single command does not configure the game for you.', 'Với game thật, dừng echo demo và chuyển tiếp đúng cổng UDP của game, ví dụ proxvn udp 19132 cho Minecraft Bedrock hoặc proxvn udp 8211 cho server Palworld đã cấu hình. Minecraft Java dùng TCP, thường là 25565. Game có nhiều cổng gameplay/query có thể cần nhiều tunnel và đổi port quảng bá; một lệnh không tự cấu hình toàn bộ game.')}</p>
<h3>{L('Share a dedicated folder safely', 'Chia sẻ an toàn một thư mục riêng')}</h3>
{pre('mkdir -p "$HOME/proxvn-public"\nproxvn share "$HOME/proxvn-public" --permissions r')}
<p>{L('Windows equivalent:', 'Lệnh tương ứng trên Windows:')}</p>
{pre('New-Item -ItemType Directory -Force "$env:USERPROFILE\\proxvn-public" | Out-Null\nproxvn share "$env:USERPROFILE\\proxvn-public" --permissions r')}
<p>{L('The path must be an existing directory. The client starts a private loopback file server automatically, creates an HTTP tunnel, and prints the browser URL, /webdav URL, username and a random password. Default username is proxvn. Omitting --permissions defaults to rw, so explicitly select r for download-only access. rw permits upload, modification and deletion. rwx currently grants the same implemented WebDAV write operations; its execute bit is reserved for future use and does not run uploaded programs. Treat the printed password and logs as private. The share password is separate from your account API key.', 'Đường dẫn phải là thư mục đang tồn tại. Client tự chạy file server chỉ trên loopback, mở tunnel HTTP và in URL trình duyệt, URL /webdav, tài khoản cùng mật khẩu ngẫu nhiên. Tên đăng nhập mặc định là proxvn. Nếu bỏ --permissions thì mặc định là rw, vì vậy hãy ghi rõ r khi chỉ cho tải xuống. rw cho phép tải lên, sửa và xóa. rwx hiện cấp cùng các thao tác ghi WebDAV đã triển khai; bit execute được dành cho tương lai và không chạy chương trình tải lên. Giữ kín mật khẩu và log được in ra. Mật khẩu chia sẻ khác với API key tài khoản.')}</p>
<p>{L('Open the printed HTTPS URL in a browser and sign in with the printed share credentials. WebDAV clients use the same credentials and the exact /webdav URL. For a reproducible read-only WebDAV check, curl prompts for the share password instead of saving it in shell history:', 'Mở URL HTTPS được in trong trình duyệt rồi đăng nhập bằng tài khoản/mật khẩu chia sẻ. Ứng dụng WebDAV dùng cùng thông tin đăng nhập và đúng URL /webdav. Để kiểm tra WebDAV chỉ đọc, curl sẽ hỏi mật khẩu thay vì lưu vào lịch sử shell:')}</p>
{pre('curl --user proxvn -X PROPFIND -H "Depth: 1" https://YOUR-ASSIGNED-NAME.__HTTP_DOMAIN__/webdav/')}
<p>{L('Expect a successful authenticated WebDAV response, normally 207 Multi-Status. Do not pass a secret through --pass in shared command history. Use a separate folder with only intended files; stop the client when sharing ends.', 'Kết quả cần là phản hồi WebDAV đã xác thực, thường là 207 Multi-Status. Không đưa bí mật vào --pass trong lịch sử lệnh dùng chung. Dùng thư mục riêng chỉ chứa file muốn chia sẻ; dừng client khi hoàn tất.')}</p>

<h2 id="account">5. {L('Link an account and request a stable name', 'Gắn tài khoản và yêu cầu tên miền cố định')}</h2>
<p>{L('Guest tunnels are available only when the operator permits them. For account-owned tunnels, register/sign in at /console/ on the same service, complete verification if its policy requires it, and copy your account API key from Account. This is an API key, not your Console password or browser JWT.', 'Tunnel khách chỉ dùng được khi quản trị viên cho phép. Để tunnel thuộc tài khoản, đăng ký/đăng nhập tại /console/ của đúng dịch vụ, xác minh email nếu chính sách yêu cầu, rồi lấy API key tại Tài khoản. Đây là API key, không phải mật khẩu Console hay JWT của trình duyệt.')}</p>
{pre('proxvn login YOUR_ACCOUNT_API_KEY\nproxvn http 3000 --host 127.0.0.1 --subdomain my-demo --ui=false')}
<p>{L('Replace YOUR_ACCOUNT_API_KEY with your own key and avoid screenshots/history that expose it. login saves the value in ~/.proxvn/config.json (Windows: %USERPROFILE%\\.proxvn\\config.json); it does not contact the server or prove the key is valid. Registration of the next tunnel is the actual authentication check. The client should report the account in logs. An API key belongs to its own server; do not send one service’s key to an unrelated host.', 'Thay YOUR_ACCOUNT_API_KEY bằng key của bạn và tránh chụp màn hình/lưu lịch sử làm lộ key. login lưu giá trị vào ~/.proxvn/config.json (Windows: %USERPROFILE%\\.proxvn\\config.json); lệnh này không gọi server và không chứng minh key hợp lệ. Lần đăng ký tunnel tiếp theo mới là bước kiểm tra xác thực thật. Log client cần hiển thị tài khoản. API key thuộc server cấp nó; không gửi key của dịch vụ này tới host không liên quan.')}</p>
<p>{L('The requested subdomain must be available and allowed. Inspect the returned URL: unavailable, reserved or too-short requests can fall back to another name. Reserve a permitted name in Console where available, then request that same name with the matching account key. --id changes a display label; it does not reserve a subdomain. No flag selects an arbitrary permanent public TCP/UDP port.', 'Tên miền con yêu cầu phải còn trống và được phép. Kiểm tra URL trả về: tên không khả dụng, đã được giữ hoặc quá ngắn có thể bị đổi sang tên khác. Giữ tên được phép trong Console nếu có chức năng này, rồi yêu cầu đúng tên đó với API key tương ứng. --id chỉ đổi nhãn hiển thị, không giữ tên miền. Không có flag chọn tùy ý một port TCP/UDP công khai vĩnh viễn.')}</p>
{pre('proxvn logout')}
<p>{L('logout only removes token from the home config. It does not erase PROXVN_TOKEN, tokens in another JSON file or --token flags, and it does not revoke the key or stop already-running tunnels. Stop those processes and rotate the account API key in Console if a key has leaked; the old key then stops being valid for new authentication.', 'logout chỉ xóa token trong cấu hình thư mục nhà. Lệnh này không xóa PROXVN_TOKEN, token ở JSON khác hoặc flag --token; cũng không thu hồi key hay dừng tunnel đang chạy. Dừng các tiến trình đó và tạo lại API key trong Console nếu key bị lộ; key cũ sẽ không còn hợp lệ cho lần xác thực mới.')}</p>

<h2 id="config">6. {L('Configuration, precedence and language', 'File cấu hình, thứ tự ưu tiên và ngôn ngữ')}</h2>
<p>{L('A normal tunnel uses built-in defaults, then the first valid JSON configuration found, then command-line flags. The search order is: explicit --config (only that path); otherwise PROXVN_CONFIG, proxvn.json beside the executable, proxvn.json in the current directory, and finally ~/.proxvn/config.json. The PROXVN_CONFIG candidate can fall through if unreadable/invalid. Configuration files are not merged with one another.', 'Tunnel thông thường lấy mặc định tích hợp, ghi đè bằng file JSON hợp lệ đầu tiên tìm được, rồi ghi đè bằng flag dòng lệnh. Thứ tự tìm: --config chỉ định (chỉ đường dẫn đó); nếu không thì PROXVN_CONFIG, proxvn.json cạnh file chạy, proxvn.json trong thư mục hiện tại, cuối cùng ~/.proxvn/config.json. Mục PROXVN_CONFIG có thể bị bỏ qua khi không đọc được/không hợp lệ. Các file cấu hình không được trộn với nhau.')}</p>
{pre(config)}
{pre('proxvn --config ./client.json\nproxvn --config ./client.json http 8080 --host 127.0.0.1')}
<p>{L('Save the JSON as client.json before running these commands. The first uses port 3000 from the file; the second overrides it with HTTP port 8080. A portable proxvn.json beside the binary can hide the token saved by login in the home config. With --config, add token to that same private file or pass PROXVN_TOKEN to the process when account authentication is required. Token precedence is --token, then non-empty PROXVN_TOKEN, then token in the selected JSON. Do not put credentials in a public repository or an example copied to a website.', 'Lưu JSON thành client.json trước khi chạy các lệnh này. Lệnh đầu dùng port 3000 trong file; lệnh sau ghi đè thành HTTP port 8080. File proxvn.json cạnh binary có thể che token do login lưu ở cấu hình thư mục nhà. Khi dùng --config và cần tài khoản, thêm token vào chính file riêng tư đó hoặc cấp PROXVN_TOKEN cho tiến trình. Thứ tự token là --token, rồi PROXVN_TOKEN không rỗng, rồi token trong JSON được chọn. Không đưa thông tin đăng nhập vào repo công khai hay file ví dụ được đăng website.')}</p>
<p>{L('On Unix restrict a credential-bearing file with chmod 600 and its directory with chmod 700. On Windows restrict the file ACL to your account. JSON must not contain comments or trailing commas; use UTF-8 without a BOM, especially when generating JSON in Windows PowerShell 5.1.', 'Trên Unix đặt file chứa thông tin đăng nhập ở chmod 600 và thư mục ở chmod 700. Trên Windows giới hạn ACL file cho tài khoản của bạn. JSON không có comment hoặc dấu phẩy thừa; dùng UTF-8 không BOM, đặc biệt khi tạo JSON bằng Windows PowerShell 5.1.')}</p>
{pre('proxvn lang ' + L('en', 'vi') + '\nproxvn http 3000 --lang ' + L('en', 'vi') + ' --ui=false')}
<p>{L('Language priority is --lang, PROXVN_LANG, lang in the selected config, then locale variables LC_ALL/LC_MESSAGES/LANG. Commands and flags are identical in English and Vietnamese. lang and login always write to the home config. Running proxvn with no arguments opens the wizard only on an interactive terminal when no config is found; after login creates a config, use an explicit command instead of expecting the wizard.', 'Ngôn ngữ ưu tiên theo --lang, PROXVN_LANG, lang trong file cấu hình được chọn, rồi LC_ALL/LC_MESSAGES/LANG. Cú pháp lệnh và flag không đổi giữa tiếng Anh và tiếng Việt. lang và login luôn ghi vào cấu hình thư mục nhà. Chạy proxvn không tham số chỉ mở trình hỏi khi terminal tương tác và chưa tìm thấy cấu hình; sau khi login tạo file cấu hình, nên dùng lệnh rõ ràng thay vì chờ trình hỏi.')}</p>

<h2 id="self-host">7. {L('Connect to your own server and verify its identity', 'Kết nối server riêng và kiểm tra danh tính')}</h2>
<p>{L('The normal ProxVN client finds its official tunnel address and control-certificate fingerprints through <code>https://__SITE_DOMAIN__/api/public/connection</code>. It first checks that website’s HTTPS certificate the usual way, then checks the separate tunnel-control certificate against the returned fingerprint(s). In plain terms, trusted HTTPS is a safe signpost; the client does not rely on a permanent server IP or a fingerprint hard-coded into the downloaded program. A self-hosted server can publish the same kind of signpost at <code>https://your-site.example/api/public/connection</code>.', 'Client ProxVN thông thường tìm địa chỉ tunnel chính thức và fingerprint chứng chỉ điều khiển qua <code>https://__SITE_DOMAIN__/api/public/connection</code>. Trước tiên client xác minh chứng chỉ HTTPS của website như thông thường, sau đó đối chiếu chứng chỉ điều khiển tunnel riêng với fingerprint được trả về. Nói đơn giản, HTTPS đáng tin cậy đóng vai trò bảng chỉ đường an toàn; client không phụ thuộc vào IP server cố định hay fingerprint được gắn cứng trong file tải về. Server tự host cũng có thể công bố bảng chỉ đường tương tự tại <code>https://your-site.example/api/public/connection</code>.')}</p>
<p>{L('For a self-hosted server with public HTTPS and its connection discovery endpoint configured, let discovery provide both the tunnel host:port and trusted control-certificate fingerprint. Replace the example website with your own site. The HTTPS certificate for that website must validate normally; the control-certificate fingerprint is a separate value published by the server.', 'Nếu server tự host đã có HTTPS công khai và bật endpoint tìm thông tin kết nối, hãy để endpoint cung cấp cả host:port tunnel lẫn fingerprint chứng chỉ điều khiển đáng tin cậy. Thay website ví dụ bằng website của bạn. Chứng chỉ HTTPS của website phải được hệ điều hành xác minh bình thường; fingerprint chứng chỉ điều khiển là giá trị riêng do server công bố.')}</p>
{pre('proxvn http 3000 --host 127.0.0.1 --discovery-url https://your-site.example/api/public/connection --token= --insecure=false --ui=false')}
<p>{L('When you supply --discovery-url, the returned tunnel address is used; you do not also need --server. To use your account, replace the empty --token= with an API key issued by this same self-hosted server. A direct --server choice disables default official discovery; add --discovery-url explicitly if you want that direct server to use discovery.', 'Khi chỉ định --discovery-url, client sử dụng host tunnel do endpoint trả về; không cần thêm --server. Nếu dùng tài khoản, thay --token= rỗng bằng API key do chính server tự host này cấp. Chỉ định --server trực tiếp sẽ tắt discovery mặc định của dịch vụ chính thức; nếu muốn dùng discovery cho server đó, hãy thêm --discovery-url rõ ràng.')}</p>
{pre('proxvn http 3000 --host 127.0.0.1 --server tunnel.example.com:8882 --cert-pin YOUR_VERIFIED_64_HEX_SHA256 --token= --insecure=false --ui=false')}
<p>{L('Replace the example host/port and fingerprint with values verified from the server operator over a separate trusted channel, such as your authenticated SSH session. This direct-connection method explicitly clears any token inherited from login, PROXVN_TOKEN or the selected JSON. --insecure=false ensures an old insecure: true setting cannot turn off verification. If this server requires an account, replace --token= with a key issued by this exact server; never reuse another service’s key. Keep account credentials private.', 'Thay host/port ví dụ và fingerprint bằng giá trị đã xác minh từ quản trị viên qua kênh tin cậy riêng, chẳng hạn phiên SSH đã xác thực. Cách kết nối trực tiếp này chủ động xóa token kế thừa từ login, PROXVN_TOKEN hoặc JSON đang chọn. --insecure=false đảm bảo cấu hình insecure: true cũ không thể tắt xác minh. Nếu server yêu cầu tài khoản, thay --token= bằng key do chính server này cấp; không dùng lại key của dịch vụ khác. Giữ kín thông tin đăng nhập.')}</p>
<p>{L('You can instead put server, cert_pin and insecure: false in your private JSON. An explicit --cert-pin (or config cert_pin) takes precedence over any pins received through HTTPS discovery and any remembered pin. Without an explicit pin, the default official connection uses the validated HTTPS discovery endpoint described above. If you directly set --server for a self-hosted server and do not set --discovery-url or an explicit pin, the client uses trust on first use: it accepts the first control certificate and remembers it under that server address in ~/.proxvn/known_servers.json. That first connection is not an independent identity check. For stronger first-contact verification, use HTTPS discovery or independently confirm and supply --cert-pin. Keep --insecure=false: on a direct unpinned connection, setting it true disables certificate verification.', 'Có thể đặt server, cert_pin và insecure: false trong JSON riêng. --cert-pin (hoặc cert_pin trong cấu hình) được ưu tiên hơn pin nhận qua HTTPS discovery và pin đã nhớ. Nếu không có pin chỉ định, kết nối mặc định tới dịch vụ chính thức dùng endpoint HTTPS discovery đã xác minh như mô tả phía trên. Nếu đặt --server trực tiếp cho server tự host mà không có --discovery-url hoặc pin tường minh, client dùng cơ chế tin cậy lần đầu: chấp nhận chứng chỉ điều khiển đầu tiên rồi ghi nhớ theo địa chỉ server trong ~/.proxvn/known_servers.json. Kết nối đầu tiên này không tự xác minh danh tính độc lập. Để xác minh chặt hơn ngay lần đầu, dùng HTTPS discovery hoặc tự xác nhận rồi truyền --cert-pin. Giữ --insecure=false: khi kết nối trực tiếp không có pin, đặt thành true sẽ tắt xác minh chứng chỉ.')}</p>
<p>{L('If a certificate-mismatch warning appears, stop and verify the change with the operator before updating any trust. For discovery, the operator updates the server’s published current/next fingerprints; the client may refresh the authenticated discovery result. For an explicit --cert-pin, change the pin only after independent verification. For a direct first-use connection, change only the matching host:port entry in known_servers.json after verification. Do not delete the whole trust store or use --insecure as a repair. See the <a href="/docs/self-host">server deployment guide</a> for HTTPS discovery setup, DNS and firewall.', 'Nếu có cảnh báo chứng chỉ không khớp, dừng và xác minh thay đổi với quản trị viên trước khi cập nhật thông tin tin cậy. Với discovery, quản trị viên cập nhật fingerprint hiện tại/kế tiếp do server công bố; client có thể tải lại kết quả discovery đã xác thực. Với --cert-pin tường minh, chỉ đổi pin sau khi xác minh độc lập. Với kết nối trực tiếp dùng tin cậy lần đầu, chỉ sửa mục host:port tương ứng trong known_servers.json sau khi xác minh. Không xóa toàn bộ kho tin cậy hoặc dùng --insecure để chữa lỗi. Xem <a href="/docs/self-host">hướng dẫn cài server</a> về HTTPS discovery, DNS và firewall.')}</p>

<span id="background"></span>
<h2 id="linux-service">8. {L('Keep a Linux client running with systemd', 'Giữ client Linux chạy bằng systemd')}</h2>
<p>{L('This is a user service for the current non-root login. Install the client first, confirm command -v proxvn resolves to the intended executable, and keep the real backend running separately. Stop your foreground client before starting the service to avoid duplicate tunnels. The private config below is a valid guest HTTP example; for an account-owned service, add its token to this same file privately before starting.', 'Đây là user service cho tài khoản đăng nhập hiện tại, không cần chạy client bằng root. Cài client trước, xác nhận command -v proxvn trỏ đúng file rồi giữ backend thật hoạt động riêng. Dừng client đang chạy foreground trước khi bật service để tránh tunnel trùng. Cấu hình riêng dưới đây là ví dụ HTTP khách hợp lệ; nếu cần service thuộc tài khoản, tự thêm token vào chính file này trước khi khởi động.')}</p>
{pre(systemd)}
<p>{L('The service uses the actual installed binary path and an explicit config; a prior proxvn login is therefore not automatically merged in. Do not use ~ in ExecStart or a relative working-directory-dependent config. Verify the public URL from the logs with curl from another network. To keep the user service alive after logging out, an administrator can enable lingering:', 'Service dùng đúng đường dẫn binary đã cài và file cấu hình chỉ định; vì thế token từ proxvn login trước đó không tự được trộn vào. Không dùng ~ trong ExecStart hoặc cấu hình phụ thuộc thư mục làm việc. Lấy URL công khai trong log và thử curl từ mạng khác. Để user service vẫn chạy sau khi đăng xuất, quản trị viên có thể bật lingering:')}</p>
{pre('sudo loginctl enable-linger "$(id -un)"\nloginctl show-user "$(id -un)" -p Linger')}
<p>{L('After editing client.json or upgrading the executable, restart and check logs. Disabling lingering later affects all lingering user services for this account; change it only if that is intended.', 'Sau khi sửa client.json hoặc nâng cấp binary, khởi động lại và xem log. Tắt lingering về sau sẽ ảnh hưởng mọi user service chạy kiểu này của tài khoản; chỉ đổi khi đúng mục đích.')}</p>
{pre('systemctl --user restart proxvn-client\njournalctl --user -u proxvn-client -n 50 --no-pager\nsystemctl --user stop proxvn-client\nsystemctl --user disable proxvn-client')}

<h2 id="windows-startup">9. {L('Start a Windows client at sign-in', 'Tự chạy client Windows khi đăng nhập')}</h2>
<p>{L('ProxVN does not install a native Windows service. The following uses Windows Task Scheduler for your own signed-in account on Windows 10/11. It starts at sign-in, not before sign-in, and may show a console window. Register from PowerShell with permission to manage tasks; on a locked-down machine use its administrator’s approved policy. First stop any duplicate foreground tunnel.', 'ProxVN không cài Windows service gốc. Cách sau dùng Task Scheduler của Windows cho chính tài khoản đang đăng nhập trên Windows 10/11. Task chạy khi đăng nhập, không phải trước đăng nhập, và có thể hiện cửa sổ console. Chạy PowerShell có quyền quản lý task; trên máy bị giới hạn cần tuân theo chính sách quản trị viên. Trước tiên dừng tunnel foreground trùng lặp.')}</p>
<p>{L('This creates a separate UTF-8-without-BOM config and restricts its ACL. To use an account/reserved name, add token/subdomain to this same JSON with a private editor before task creation. The local backend also needs its own startup mechanism.', 'Lệnh tạo file cấu hình riêng UTF-8 không BOM và giới hạn ACL. Nếu dùng tài khoản/tên miền đã giữ, thêm token/subdomain vào chính JSON này bằng trình soạn thảo riêng trước khi tạo task. Backend nội bộ cũng cần cơ chế tự khởi động riêng.')}</p>
{pre(task_windows)}
<p>{L('Check that State is Running and test the public endpoint. Task registration or LastTaskResult alone does not prove a tunnel is active. If it exits, stop the task and run the exact same binary/config in PowerShell to see the error; do not run a second copy while the task is active.', 'Kiểm tra State là Running và thử endpoint công khai. Tạo task thành công hoặc LastTaskResult không tự chứng minh tunnel đã hoạt động. Nếu tiến trình thoát, dừng task rồi chạy đúng binary/config đó trong PowerShell để xem lỗi; không chạy bản thứ hai khi task còn hoạt động.')}</p>
{pre('Stop-ScheduledTask -TaskName \'ProxVN client\'\n& "$env:LOCALAPPDATA\\ProxVN\\proxvn.exe" --config "$env:USERPROFILE\\.proxvn\\client-service.json"')}
<p>{L('After diagnosing, use Ctrl+C, then Start-ScheduledTask. To disable or remove only this task:', 'Sau khi chẩn đoán, nhấn Ctrl+C rồi dùng Start-ScheduledTask. Để tắt hoặc xóa riêng task này:')}</p>
{pre("Disable-ScheduledTask -TaskName 'ProxVN client'\nStop-ScheduledTask -TaskName 'ProxVN client'\nUnregister-ScheduledTask -TaskName 'ProxVN client' -Confirm:$false")}

<h2 id="reconnect">10. {L('Reconnects, saved state and realistic availability', 'Kết nối lại, trạng thái lưu và độ sẵn sàng thực tế')}</h2>
<p>{L('The normal client retries transient connection failures with backoff up to about 30 seconds. It saves tunnel identity in ~/.proxvn/sessions.json, keyed by server, protocol and exact local target. Keeping the same host spelling, port, protocol, OS user and home directory helps restore the same reservation. A changed target or new OS account is a different session. The server decides whether a prior reservation remains valid; saving this file is not a permanent public-address guarantee.', 'Client thông thường thử lại khi kết nối lỗi tạm thời, giãn thời gian chờ tới khoảng 30 giây. Danh tính tunnel được lưu trong ~/.proxvn/sessions.json theo server, giao thức và đúng đích nội bộ. Giữ nguyên cách viết host, port, giao thức, tài khoản hệ điều hành và thư mục nhà giúp khôi phục cùng reservation. Đổi đích hoặc đổi tài khoản hệ điều hành tạo phiên khác. Server quyết định reservation cũ còn hợp lệ hay không; có file này không bảo đảm địa chỉ công khai vĩnh viễn.')}</p>
<p>{L('Certificate/pin and incompatible-version failures require intervention rather than insecure retries. Read logs after a network change, server restart or upgrade. A running process can be reconnecting with no public service available. Use an external application-level check, not just process status, for monitoring. Do not run two clients concurrently with the same saved identity and target.', 'Lỗi chứng chỉ/pin và phiên bản không tương thích cần xử lý thay vì bỏ xác thực để thử tiếp. Đọc log sau khi đổi mạng, server khởi động lại hoặc nâng cấp. Tiến trình đang chạy có thể vẫn đang reconnect và chưa có dịch vụ công khai. Theo dõi bằng kiểm tra mức ứng dụng từ bên ngoài, không chỉ trạng thái tiến trình. Không chạy đồng thời hai client dùng cùng danh tính đã lưu và cùng đích.')}</p>

<h2 id="troubleshooting">11. {L('Troubleshoot in the right order', 'Chẩn đoán theo đúng thứ tự')}</h2>
<div class="table-wrap"><table><thead><tr><th>{L('Symptom', 'Hiện tượng')}</th><th>{L('Concrete check / action', 'Cách kiểm tra / xử lý')}</th></tr></thead><tbody>
<tr><td>{L('Command not found / wrong version', 'Không tìm thấy lệnh / sai phiên bản')}</td><td><code>command -v proxvn</code> / <code>Get-Command proxvn -All</code>; <code>proxvn version</code>. {L('Remove an older PATH entry or use the full verified path.', 'Kiểm tra PATH trỏ bản cũ hoặc chạy đúng đường dẫn đã xác minh.')}</td></tr>
<tr><td>{L('Exec format error', 'Exec format error')}</td><td><code>uname -m</code>. {L('Choose the correct OS/architecture; do not try to execute a Windows binary on Linux.', 'Chọn đúng OS/kiến trúc; không chạy file Windows trên Linux.')}</td></tr>
<tr><td>{L('Permission denied', 'Permission denied')}</td><td><code>chmod +x ./proxvn-linux-amd64</code>. {L('A noexec download filesystem may require installation into an executable location.', 'Phân vùng tải về gắn noexec có thể cần chuyển file sang vị trí cho phép thực thi.')}</td></tr>
<tr><td>{L('TLS/control connection timeout', 'Timeout TLS/điều khiển')}</td><td>{L('Check DNS and outbound TCP __TUNNEL_PORT__ to __TUNNEL_HOST__; verify --server and the server firewall. Website HTTPS success on 443 is a separate check.', 'Kiểm tra DNS và TCP đi ra __TUNNEL_HOST__:__TUNNEL_PORT__; kiểm tra --server và firewall server. Website HTTPS hoạt động trên 443 là phép kiểm tra khác.')}</td></tr>
<tr><td>{L('Certificate changed', 'Chứng chỉ thay đổi')}</td><td>{L('Stop, compare the verified control fingerprint, then update only the confirmed server pin. Do not use --insecure.', 'Dừng, đối chiếu fingerprint điều khiển đã xác minh rồi cập nhật đúng pin server. Không dùng --insecure.')}</td></tr>
<tr><td>{L('Invalid account key / guest disabled', 'API key sai / tắt khách')}</td><td>{L('Check the selected config, PROXVN_TOKEN and server identity. login only saves locally; rotate/re-copy the API key from the correct Console.', 'Kiểm tra file được chọn, PROXVN_TOKEN và danh tính server. login chỉ lưu tại máy; lấy lại/tạo mới API key từ đúng Console.')}</td></tr>
<tr><td>{L('Tunnel is online but HTTP fails / 502', 'Tunnel online nhưng HTTP lỗi / 502')}</td><td><code>curl -i http://127.0.0.1:3000/</code>. {L('Check --host, local port, backend logs, host-header allowlists and container networking. The tunnel does not start the app.', 'Kiểm tra --host, port nội bộ, log backend, danh sách Host được phép và mạng container. Tunnel không tự chạy app.')}</td></tr>
<tr><td>{L('Unexpected HTTP name', 'Tên HTTP khác yêu cầu')}</td><td>{L('Read the actual assigned URL; check name availability, account reservation, API key and a conflicting active client.', 'Đọc URL thực tế; kiểm tra tên còn trống, reservation của tài khoản, API key và client khác đang chạy.')}</td></tr>
<tr><td>{L('UDP timeout while TCP is online', 'UDP timeout dù TCP online')}</td><td>{L('Test the local UDP echo, then the public echo. Check UDP to the control port and assigned public UDP port on client network, VPS firewall and provider firewall.', 'Thử UDP echo nội bộ rồi echo công khai. Kiểm tra UDP tới cổng điều khiển và port UDP công khai trên mạng client, firewall VPS và firewall nhà cung cấp.')}</td></tr>
<tr><td>{L('Stops after closing the terminal', 'Dừng khi đóng terminal')}</td><td>{L('Use the systemd/Task Scheduler instructions and keep the backend/machine alive; a saved URL is not a background process.', 'Dùng systemd/Task Scheduler ở trên và giữ backend/máy hoạt động; lưu URL không có nghĩa là có tiến trình chạy nền.')}</td></tr>
<tr><td>{L('Share says directory does not exist', 'Share báo thư mục không tồn tại')}</td><td>{L('Use an existing quoted absolute directory path; share accepts folders, not individual file paths.', 'Dùng đường dẫn tuyệt đối tới thư mục đang tồn tại và đặt trong dấu nháy; share nhận thư mục, không nhận đường dẫn một file riêng.')}</td></tr>
</tbody></table></div>
<p>{L('Collect proxvn version, OS/architecture, the non-secret command/config, timestamp and relevant --ui=false log lines. Redact tokens, passwords, private file names and sessions/known-server state before sending diagnostics. <a href="/docs/troubleshooting">More troubleshooting</a> · <a href="/docs/cli">Full CLI flags</a>.', 'Khi báo lỗi, gửi proxvn version, OS/kiến trúc, lệnh/cấu hình đã bỏ bí mật, thời gian và dòng log liên quan từ --ui=false. Che token, mật khẩu, tên file riêng và trạng thái phiên/kho tin cậy trước khi gửi. <a href="/docs/troubleshooting">Xử lý lỗi thêm</a> · <a href="/docs/cli">Toàn bộ flag CLI</a>.')}</p>

<h2 id="update">12. {L('Update or uninstall without losing control of credentials', 'Cập nhật hoặc gỡ cài đặt và quản lý thông tin riêng')}</h2>
<p>{L('Updates are automatic on every platform. A client installed with install.sh or install.ps1 checks the release source in the background at most every six hours while a tunnel, folder share or MCP session runs, verifies the SHA-256 of a compatible 9.x release and activates it at the next start; a running tunnel is never replaced mid-session. A Linux package is upgraded by apt, dnf or zypper through proxvn-package-update.timer instead (see <a href="#linux-packages">Linux packages</a>). Set PROXVN_AUTO_UPDATE=false to opt out of client self-updates.', 'Mọi nền tảng đều tự cập nhật. Client cài bằng install.sh hoặc install.ps1 tự kiểm tra nguồn phát hành trong nền, tối đa sáu giờ một lần khi đang chạy tunnel, chia sẻ thư mục hoặc phiên MCP; nó kiểm tra SHA-256 của bản 9.x tương thích rồi kích hoạt ở lần khởi động tiếp theo, không thay tunnel đang chạy giữa chừng. Gói Linux thì được apt, dnf hoặc zypper nâng cấp qua proxvn-package-update.timer (xem <a href="#linux-packages">gói Linux</a>). Đặt PROXVN_AUTO_UPDATE=false nếu không muốn client tự cập nhật.')}</p>
{pre(update_commands)}
<p>{L('A long-running service or scheduled task keeps the version it started with: restart it after an update and check both proxvn version and public traffic. Keep server and clients on compatible 9.x releases.', 'Service hoặc tác vụ chạy lâu giữ phiên bản lúc khởi động: hãy khởi động lại sau khi cập nhật rồi kiểm tra cả proxvn version và truy cập công khai. Giữ server và client ở bản 9.x tương thích.')}</p>
<p>{L('Remove a packaged client with its package manager; APT purge or DNF/zypper remove also deletes the repository entry the package added. The steps below are for a client installed with the one-line installer.', 'Gỡ client cài bằng gói bằng chính trình quản lý gói; APT purge hoặc DNF/zypper remove cũng xóa mục kho mà gói đã thêm. Các bước phía dưới dành cho client cài bằng lệnh một dòng.')}</p>
{pre('sudo apt purge proxvn        # Debian/Ubuntu\nsudo dnf remove proxvn       # Fedora/RHEL\nsudo zypper remove proxvn    # openSUSE')}
<p>{L('For Unix uninstall, stop/disable the user service if created, then remove only the binary at the destination reported by the installer. Examples below correspond to the two usual locations; run only the one that matches command -v proxvn, after confirming it is this client.', 'Để gỡ trên Unix, dừng/tắt user service nếu đã tạo rồi chỉ xóa binary tại vị trí trình cài đã báo. Ví dụ dưới tương ứng hai vị trí thường dùng; chỉ chạy dòng khớp với command -v proxvn sau khi xác nhận đúng client này.')}</p>
{pre('command -v proxvn')}
<p>{L('Only if the reported location is ~/.local/bin/proxvn:', 'Chỉ khi vị trí được báo là ~/.local/bin/proxvn:')}</p>
{pre('rm -- "$HOME/.local/bin/proxvn"')}
<p>{L('Alternatively, only if the verified location is /usr/local/bin/proxvn:', 'Hoặc, chỉ khi đã xác nhận vị trí là /usr/local/bin/proxvn:')}</p>
{pre('sudo rm -- /usr/local/bin/proxvn')}
<p>{L('On Termux the installed binary is $PREFIX/bin/proxvn. On Windows stop/remove the scheduled task if created, close running clients and remove only %LOCALAPPDATA%\\ProxVN\\proxvn.exe; remove its user PATH entry through Environment Variables if no longer needed. Keep ~/.proxvn (Windows: %USERPROFILE%\\.proxvn) unless you intentionally want to discard account config, remembered server pins and tunnel identities. Removing local files does not revoke a server-side API key; revoke/rotate it in Console if needed. Remove only service/task/config files you created for this guide.', 'Trên Termux binary đã cài là $PREFIX/bin/proxvn. Trên Windows dừng/xóa task nếu đã tạo, đóng các client rồi chỉ xóa %LOCALAPPDATA%\\ProxVN\\proxvn.exe; bỏ mục PATH của người dùng trong Environment Variables khi không còn cần. Giữ ~/.proxvn (Windows: %USERPROFILE%\\.proxvn) trừ khi chủ đích bỏ cấu hình tài khoản, pin server đã nhớ và danh tính tunnel. Xóa file tại máy không thu hồi API key phía server; hãy thu hồi/tạo lại key trong Console khi cần. Chỉ gỡ các file service/task/cấu hình bạn đã tạo theo hướng dẫn này.')}</p>
<p><a href="/blog/run-client">{L('Follow the complete first-project tutorial', 'Làm theo bài thực hành dự án đầu tiên')}</a> · <a href="/docs/self-host">{L('Deploy your own public server', 'Triển khai server công khai của riêng bạn')}</a></p>
"""
    m.docs_page("client", title, desc, content)


def blog(m):
    L, pre = m.L, m.pre
    sections = [
        ("install", L("Install and verify", "Cài và kiểm tra")),
        ("local-page", L("Create a demo page", "Tạo trang demo")),
        ("localhost", L("Check localhost", "Thử localhost")),
        ("http-tunnel", L("Open the tunnel", "Mở tunnel")),
        ("external-check", L("Test from outside", "Thử từ bên ngoài")),
        ("account", L("Link your account", "Gắn tài khoản")),
        ("real-project", L("Use your real app", "Dùng app thật")),
        ("repeatable", L("Save configuration and stop", "Lưu cấu hình và dừng")),
    ]
    toc = " · ".join(
        f'<a href="#{anchor}">{index}. {label}</a>'
        for index, (anchor, label) in enumerate(sections, 1)
    )
    tutorial_config = """{
  "server": "__TUNNEL_HOST__:__TUNNEL_PORT__",
  "host": "127.0.0.1",
  "port": 3000,
  "proto": "http",
  "ui": false,
  "lang": """ + ('"vi"' if m.LANG == "vi" else '"en"') + "\n}"
    save_config_unix = """mkdir -p "$HOME/.config/proxvn"
chmod 700 "$HOME/.config/proxvn"
cat > "$HOME/.config/proxvn/tutorial.json" <<'JSON'
""" + tutorial_config + """
JSON
chmod 600 "$HOME/.config/proxvn/tutorial.json"
proxvn --config "$HOME/.config/proxvn/tutorial.json""" + '"'
    save_config_windows = r"""$dir = Join-Path $env:USERPROFILE '.proxvn'
New-Item -ItemType Directory -Force $dir | Out-Null
$config = Join-Path $dir 'tutorial.json'
$json = @'
""" + tutorial_config + r"""
'@
[IO.File]::WriteAllText($config, $json, (New-Object Text.UTF8Encoding($false)))
$identity = [Security.Principal.WindowsIdentity]::GetCurrent().Name
icacls.exe $config /inheritance:r /grant:r "${identity}:F"
proxvn --config $config"""
    demo_unix = L("# Terminal A: create a separate, disposable project directory.\n", "# Terminal A: tạo thư mục dự án thử riêng.\n") + """demo_dir=$(mktemp -d)
cat > "$demo_dir/index.html" <<'HTML'
<!doctype html>
<html lang="en"><meta charset="utf-8">
<title>ProxVN demo</title><h1>My first ProxVN tunnel</h1>
<p>This page is served from my own computer.</p></html>
HTML
python3 -m http.server 3000 --bind 127.0.0.1 --directory "$demo_dir"
"""
    if m.LANG == "vi":
        demo_unix = demo_unix.replace('<html lang="en">', '<html lang="vi">').replace('My first ProxVN tunnel', 'Tunnel ProxVN đầu tiên của tôi').replace('This page is served from my own computer.', 'Trang này được phục vụ từ chính máy tính của tôi.')
    demo_windows = r"""$demo = Join-Path $env:TEMP ('proxvn-demo-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory $demo | Out-Null
$html = @'
<!doctype html>
<html lang="en"><meta charset="utf-8">
<title>ProxVN demo</title><h1>My first ProxVN tunnel</h1>
<p>This page is served from my own computer.</p></html>
'@
[IO.File]::WriteAllText((Join-Path $demo 'index.html'), $html, (New-Object Text.UTF8Encoding($false)))
py -3 -m http.server 3000 --bind 127.0.0.1 --directory $demo"""
    if m.LANG == "vi":
        demo_windows = demo_windows.replace('<html lang="en">', '<html lang="vi">').replace('My first ProxVN tunnel', 'Tunnel ProxVN đầu tiên của tôi').replace('This page is served from my own computer.', 'Trang này được phục vụ từ chính máy tính của tôi.')
    env_unix = r"""bash -c '
read -r -s -p "API key: " PROXVN_TOKEN || exit 1
printf "\n"
export PROXVN_TOKEN
proxvn http 3000 --host 127.0.0.1 --subdomain my-demo --ui=false
unset PROXVN_TOKEN
'"""
    env_windows = """$secureKey = Read-Host 'API key' -AsSecureString
$env:PROXVN_TOKEN = [System.Net.NetworkCredential]::new('', $secureKey).Password
try {
  proxvn http 3000 --host 127.0.0.1 --subdomain my-demo --ui=false
} finally {
  Remove-Item Env:PROXVN_TOKEN -ErrorAction SilentlyContinue
  $secureKey = $null
}"""
    content = f"""
<p class="lead">{L('Start with an empty folder on your computer and finish with a web page that a friend can open through a public HTTPS link. We will make a small test page, install ProxVN on that same computer, check the link from another network, and then apply the steps to your own project.', 'Bắt đầu từ thư mục trống trên máy, bạn sẽ có một trang web để bạn bè mở bằng đường link HTTPS công khai. Chúng ta sẽ tạo trang thử nhỏ, cài ProxVN ngay trên máy đó, kiểm tra link từ mạng khác rồi áp dụng các bước cho dự án thật.')}</p>
<p>{L('This tutorial uses an existing public ProxVN server, so you do not install a server on a VPS. Your own computer runs two programs: Python serves the sample page, and ProxVN makes it reachable from outside. Keep both running and keep the computer awake and online. Your friend only needs a web browser to view this sample.', 'Bài này dùng server ProxVN công khai có sẵn, nên bạn không phải cài server trên VPS. Máy của bạn chạy hai chương trình: Python phục vụ trang mẫu, còn ProxVN giúp người bên ngoài truy cập được. Giữ cả hai chạy, giữ máy thức và có mạng. Bạn bè chỉ cần trình duyệt để xem trang mẫu này.')}</p>
<p>{L('Open three command windows: PowerShell on Windows, or Terminal on Linux/macOS. We will label them A, B and C so you know which program to leave open. You need a supported 64-bit system, an Internet connection and Python 3 for the sample page; ProxVN itself does not require Python. Windows examples use Python’s py launcher. For Android, follow the Termux ARM64 installation in the handbook. Keep a second device or network ready for the final check. If the service requires an account, complete step 6 before opening the tunnel.', 'Mở ba cửa sổ gõ lệnh: PowerShell trên Windows hoặc Terminal trên Linux/macOS. Bài sẽ gọi chúng là A, B và C để bạn biết cửa sổ nào phải giữ mở. Bạn cần hệ điều hành 64-bit được hỗ trợ, Internet và Python 3 để chạy trang mẫu; riêng ProxVN không yêu cầu Python. Ví dụ Windows dùng py launcher của Python. Với Android, làm theo phần cài Termux ARM64 trong sổ tay. Chuẩn bị thêm một thiết bị hoặc mạng khác để kiểm tra cuối. Nếu dịch vụ yêu cầu tài khoản, hoàn thành bước 6 trước khi mở tunnel.')}</p>
{_plain_terms(m)}
<div class="callout"><p>{L('The path is: your friend’s browser → the public ProxVN server → ProxVN on your computer → your page. Your project stays on your computer; this is not an upload to a hosting service.', 'Đường đi là: trình duyệt của bạn bè → server ProxVN công khai → ProxVN trên máy của bạn → trang web của bạn. Dự án vẫn ở máy của bạn; đây không phải thao tác tải dự án lên dịch vụ lưu trữ website.')}</p></div>
<nav aria-label="{L('On this page', 'Trong trang này')}"><p><b>{L('Contents', 'Mục lục')}:</b> {toc}</p></nav>

<h2 id="install">1. {L('Install once and check the exact executable', 'Cài một lần và kiểm tra đúng file chạy')}</h2>
<p>{L('Linux/macOS: install and verify the client with the commands below. The installer verifies the executable against the published SHA-256 manifest. On Debian/Ubuntu install curl, ca-certificates and coreutils first if missing; macOS normally already includes curl and shasum.', 'Linux/macOS: cài và kiểm tra client bằng các lệnh dưới đây. Trình cài đối chiếu file chạy theo manifest SHA-256 đã công bố. Trên Debian/Ubuntu, cài curl, ca-certificates và coreutils nếu chưa có; macOS thường đã có sẵn curl và shasum.')}</p>
{pre('sudo apt-get update\nsudo apt-get install -y curl ca-certificates coreutils')}
<p>{L('Run the installer and check the installed version. To inspect the script before running, open <code>https://__SITE_DOMAIN__/install.sh</code> or save it with <code>curl -fsSL https://__SITE_DOMAIN__/install.sh -o /tmp/proxvn-install.sh</code> first.', 'Chạy lệnh dưới để cài đặt và kiểm tra phiên bản. Nếu muốn đọc script trước khi chạy, mở <code>https://__SITE_DOMAIN__/install.sh</code> hoặc lưu về bằng <code>curl -fsSL https://__SITE_DOMAIN__/install.sh -o /tmp/proxvn-install.sh</code> trước.')}</p>
{pre('curl -fsSL https://__SITE_DOMAIN__/install.sh | sh\nexport PATH="$HOME/.local/bin:$PATH"\ncommand -v proxvn\nproxvn version')}
<p>{L('On Linux/macOS, a normal-user install goes to ~/.local/bin; running the installer as root uses /usr/local/bin. The installer does not invoke sudo. The PATH command above makes the normal-user installation available in this shell.', 'Trên Linux/macOS, bản cài bằng tài khoản thông thường nằm tại ~/.local/bin; chạy trình cài bằng root sẽ dùng /usr/local/bin. Trình cài không tự gọi sudo. Lệnh PATH phía trên giúp shell hiện tại tìm được bản cài của tài khoản thông thường.')}</p>
<p>{L('Windows: inspect the downloaded script before executing it, then open a new PowerShell window for its updated user PATH.', 'Windows: đọc script tải về trước khi thực thi, rồi mở PowerShell mới để dùng PATH người dùng vừa cập nhật.')}</p>
{pre('$installer = Join-Path $env:TEMP \'proxvn-install.ps1\'\nInvoke-WebRequest -UseBasicParsing \'https://__SITE_DOMAIN__/install.ps1\' -OutFile $installer\nGet-Content -LiteralPath $installer\npowershell.exe -NoProfile -ExecutionPolicy Bypass -File $installer\n& "$env:LOCALAPPDATA\\ProxVN\\proxvn.exe" version')}
<p>{L('The current release reports <code>proxvn __VERSION__</code>. If your shell still runs a different copy, check Get-Command proxvn -All on Windows or command -v proxvn on Unix. Upgrade an old client before proceeding: 8.x cannot communicate with this server. For command-line installation, SHA-256 checks, PATH setup, macOS architectures and Termux, use the <a href="/docs/client#install">complete client handbook</a>.', 'Bản phát hành hiện tại in <code>proxvn __VERSION__</code>. Nếu shell vẫn chạy bản khác, kiểm tra Get-Command proxvn -All trên Windows hoặc command -v proxvn trên Unix. Cập nhật client cũ trước khi tiếp tục: bản 8.x không giao tiếp được với server này. Lệnh cài đặt, kiểm tra SHA-256, thiết lập PATH, chọn kiến trúc macOS và cài Termux có tại <a href="/docs/client#install">sổ tay client đầy đủ</a>.')}</p>

<h2 id="local-page">2. {L('Make a safe local page', 'Tạo trang nội bộ an toàn')}</h2>
<p>{L('In terminal A, create a new temporary folder containing only this demo page. Never run a directory HTTP server from your home folder or a repository that contains secrets. This command deliberately binds the page to loopback.', 'Tại terminal A, tạo thư mục tạm mới chỉ chứa trang demo. Không chạy HTTP server thư mục tại thư mục nhà hoặc repo có bí mật. Lệnh này chủ động chỉ lắng nghe trên loopback.')}</p>
{pre(demo_unix)}
<p>{L('Windows alternative for terminal A:', 'Lệnh thay thế trên Windows cho terminal A:')}</p>
{pre(demo_windows)}
<p>{L('Leave this process running. Expected output includes “Serving HTTP” and port 3000. If port 3000 is in use, choose 3001 and use that same port in every later local check and client command.', 'Giữ tiến trình này chạy. Kết quả có “Serving HTTP” và port 3000. Nếu 3000 đã bận, chọn 3001 và dùng cùng port đó trong mọi lệnh thử nội bộ/client về sau.')}</p>

<h2 id="localhost">3. {L('Check localhost before touching the tunnel', 'Kiểm tra localhost trước khi mở tunnel')}</h2>
<p>{L('In terminal B, request the page locally. Windows users should explicitly run curl.exe; curl can be a PowerShell alias with different behavior.', 'Tại terminal B, gọi trang ở máy nội bộ. Trên Windows hãy ghi rõ curl.exe; curl có thể là alias PowerShell hoạt động khác.')}</p>
{pre('curl -i http://127.0.0.1:3000/')}
{pre('curl.exe -i http://127.0.0.1:3000/')}
<p>{L('You need HTTP/1.0 200 OK (or another successful HTTP 200 status) and your demo heading in the body. Connection refused means the sample server is not running/listening at that address. A tunnel cannot fix a backend that fails this test.', 'Bạn cần HTTP/1.0 200 OK (hoặc trạng thái HTTP 200 thành công tương đương) và tiêu đề demo trong nội dung. Connection refused nghĩa là server mẫu chưa chạy/chưa lắng nghe đúng địa chỉ. Tunnel không sửa được backend đang lỗi ngay tại bước này.')}</p>

<h2 id="http-tunnel">4. {L('Open the public HTTPS tunnel', 'Mở tunnel HTTPS công khai')}</h2>
{pre('proxvn http 3000 --host 127.0.0.1 --ui=false')}
<p>{L('Keep terminal B open. --ui=false gives plain logs that are easy to inspect. Wait for the online message; it includes a public URL and the local target. The exact subdomain is allocated by the server. An illustrative message is:', 'Giữ terminal B mở. --ui=false in log văn bản để dễ kiểm tra. Chờ thông báo đang hoạt động; dòng này có URL công khai và đích nội bộ. Tên miền con cụ thể do server cấp. Ví dụ minh họa:')}</p>
{pre(L('[client] HTTP tunnel online: https://assigned-name.__HTTP_DOMAIN__ -> 127.0.0.1:3000', '[client] Tunnel HTTP đang hoạt động: https://assigned-name.__HTTP_DOMAIN__ -> 127.0.0.1:3000'))}
<p>{L('Copy your actual printed URL, not assigned-name from this article. If the connection times out, check outbound TCP __TUNNEL_PORT__ to __TUNNEL_HOST__. HTTPS on the website’s port 443 and the tunnel control port are separate network paths.', 'Chép URL thật được in trên máy bạn, không chép assigned-name trong bài. Nếu kết nối timeout, kiểm tra TCP đi ra __TUNNEL_HOST__:__TUNNEL_PORT__. HTTPS website trên port 443 và cổng điều khiển tunnel là hai đường mạng riêng.')}</p>

<h2 id="external-check">5. {L('Prove it works from outside your network', 'Chứng minh truy cập được từ bên ngoài mạng')}</h2>
<p>{L('On a phone using mobile data, open the printed HTTPS URL. You should see your demo heading. In terminal C, replace YOUR-ASSIGNED-NAME below with the real name and check the response headers too:', 'Trên điện thoại dùng dữ liệu di động, mở URL HTTPS vừa in. Bạn cần thấy tiêu đề demo. Tại terminal C, thay YOUR-ASSIGNED-NAME dưới đây bằng tên thực tế và kiểm tra thêm header phản hồi:')}</p>
{pre('curl -i https://YOUR-ASSIGNED-NAME.__HTTP_DOMAIN__/')}
<p>{L('Expect HTTP 200 and the same page body as localhost. Terminal A should log the incoming GET. Together these checks show that the local app, client, public routing and browser-facing TLS all work. If localhost succeeds but the public request fails, examine client logs and the assigned URL before changing your app.', 'Kết quả cần HTTP 200 và cùng nội dung như localhost. Terminal A cần ghi nhận GET đi vào. Các kiểm tra này cùng xác nhận app nội bộ, client, định tuyến công khai và TLS phía trình duyệt hoạt động. Nếu localhost tốt mà truy cập công khai lỗi, xem log client và URL được cấp trước khi sửa app.')}</p>
<p>{L('Edit only the demo HTML, refresh the public URL, and observe that it changes without uploading files to ProxVN. Your own machine is serving the content. Anyone with the public URL can reach this page; put authentication in a real application before exposing private data.', 'Chỉ sửa HTML demo, tải lại URL công khai và quan sát nội dung thay đổi mà không tải file lên ProxVN. Máy của bạn đang phục vụ nội dung. Ai có URL công khai cũng có thể truy cập trang; hãy thêm xác thực cho ứng dụng thật trước khi công khai dữ liệu riêng.')}</p>

<h2 id="account">6. {L('Attach the tunnel to your account', 'Gắn tunnel vào tài khoản của bạn')}</h2>
<p>{L('Create/sign in to your account in <a href="/console/">Console</a> on the same service, then obtain the API key in Account. Do not use your login password. Stop terminal B with Ctrl+C before replacing its tunnel. For a persistent local login the supported command is proxvn login YOUR_ACCOUNT_API_KEY; it saves the key in the home config and the next tunnel checks it with the server.', 'Đăng ký/đăng nhập <a href="/console/">Console</a> của cùng dịch vụ, rồi lấy API key tại Tài khoản. Không dùng mật khẩu đăng nhập. Nhấn Ctrl+C tại terminal B trước khi tạo tunnel thay thế. Cách đăng nhập lưu tại máy được hỗ trợ là proxvn login YOUR_ACCOUNT_API_KEY; lệnh lưu key vào cấu hình thư mục nhà và tunnel tiếp theo mới kiểm tra key với server.')}</p>
<p>{L('For this exercise you can avoid storing the key in command history or a file by entering it privately into the process environment. The Linux/macOS block below explicitly launches Bash, so it also works when your current shell is Zsh. Run it in an interactive terminal; the hidden-input read options belong to Bash, not generic sh.', 'Trong bài thử, bạn có thể tránh lưu key vào lịch sử lệnh hoặc file bằng cách nhập kín vào biến môi trường của tiến trình. Khối Linux/macOS dưới đây chủ động chạy Bash, nên dùng được cả khi shell hiện tại là Zsh. Chạy trong terminal tương tác; tùy chọn read nhập kín thuộc Bash, không phải sh dùng chung.')}</p>
{pre(env_unix)}
<p>{L('PowerShell equivalent:', 'Cách tương ứng trên PowerShell:')}</p>
{pre(env_windows)}
<p>{L('The key still exists in the process environment while the client runs; do not expose diagnostic dumps. my-demo is a requested name, not a promise. Check the actual URL and the account label in logs. If it falls back, the name may be unavailable, disallowed or reserved for someone else. Where supported, reserve an available name in Console and request that same name using its owner’s key. See <a href="/docs/account">accounts and reserved names</a>.', 'Key vẫn tồn tại trong môi trường tiến trình khi client chạy; không làm lộ bản dump chẩn đoán. my-demo là tên yêu cầu, không phải cam kết sẽ được cấp. Kiểm tra URL thật và nhãn tài khoản trong log. Nếu bị cấp tên khác, tên yêu cầu có thể không khả dụng, bị cấm hoặc đã thuộc người khác. Khi server hỗ trợ, giữ tên còn trống trong Console rồi yêu cầu đúng tên bằng key chủ sở hữu. Xem <a href="/docs/account">tài khoản và tên miền cố định</a>.')}</p>

<h2 id="real-project">7. {L('Replace the demo with your real project', 'Thay demo bằng dự án thật')}</h2>
<p>{L('Stop the demo tunnel before creating another one. Start your project with its normal development or production command, discover its actual listening port, and repeat the localhost check. For a Vite server on port 5173:', 'Dừng tunnel demo trước khi tạo tunnel khác. Chạy dự án bằng lệnh phát triển/production thông thường của nó, xác định đúng port đang lắng nghe rồi lặp lại kiểm tra localhost. Với Vite đang chạy port 5173:')}</p>
{pre('curl -i http://127.0.0.1:5173/\nproxvn http 5173 --host 127.0.0.1 --ui=false')}
<p>{L('For a service on another LAN machine, explicitly set --host. Do not write http 192.168.1.50:8080: the client expects the port as a numeric argument.', 'Với dịch vụ nằm trên máy LAN khác, ghi rõ --host. Không viết http 192.168.1.50:8080: client cần đối số port là số.')}</p>
{pre('proxvn http 8080 --host 192.168.1.50 --ui=false')}
<p>{L('If your framework rejects the public Host header, add only your assigned hostname to its documented allowlist. Configure callbacks, webhooks, OAuth redirect URLs and secure cookies for the actual public HTTPS origin. Those app settings are not changed by a tunnel. A raw HTTPS backend or an arbitrary non-HTTP protocol needs its own compatible setup; use TCP for raw byte streams.', 'Nếu framework từ chối Host công khai, chỉ thêm hostname được cấp vào allowlist theo tài liệu của framework đó. Cấu hình callback, webhook, OAuth redirect và cookie bảo mật theo đúng origin HTTPS công khai. Tunnel không tự thay các cài đặt app này. Backend HTTPS gốc hoặc giao thức không phải HTTP cần cách thiết lập phù hợp riêng; dùng TCP cho luồng byte thuần.')}</p>
<p>{L('For SSH use proxvn tcp 22, for Minecraft Java usually proxvn tcp 25565, and for Minecraft Bedrock usually proxvn udp 19132. Read the public host:port printed by each mode rather than treating it as a web URL. For folders use proxvn share ./public-files --permissions r and share the separately printed username/password only with intended recipients. The <a href="/docs/client#protocols">handbook includes executable TCP, UDP echo and WebDAV checks</a>.', 'Với SSH dùng proxvn tcp 22, Minecraft Java thường dùng proxvn tcp 25565, Minecraft Bedrock thường dùng proxvn udp 19132. Đọc host:port công khai được in theo từng chế độ thay vì coi đó là URL web. Với thư mục dùng proxvn share ./public-files --permissions r và chỉ gửi tài khoản/mật khẩu chia sẻ được in riêng cho đúng người nhận. <a href="/docs/client#protocols">Sổ tay có lệnh kiểm tra TCP, UDP echo và WebDAV chạy được</a>.')}</p>

<h2 id="repeatable">8. {L('Make it repeatable and leave a clean stopping point', 'Thiết lập để dùng lại và dừng đúng cách')}</h2>
<p>{L('Before background operation, create an explicit private JSON config with your server, protocol, local host and port, then test that exact config in the foreground. The following complete example is for the demo guest tunnel; stop the prior client first. It writes only tutorial.json at the shown path, so first check that this is not an existing file you need to keep. For your real app, change port before starting.', 'Trước khi chạy nền, tạo JSON riêng ghi rõ server, giao thức, host và port nội bộ rồi thử đúng file ấy ở foreground. Ví dụ đầy đủ dưới dùng cho tunnel khách của trang demo; dừng client trước đó trước. Lệnh chỉ ghi tutorial.json tại đường dẫn đã nêu, vì vậy hãy kiểm tra đó không phải file cũ bạn cần giữ. Với app thật, đổi port trước khi chạy.')}</p>
{pre(save_config_unix)}
<p>{L('PowerShell alternative:', 'Lệnh thay thế trên PowerShell:')}</p>
{pre(save_config_windows)}
<p>{L('Configuration files are not merged: explicit --config hides the home token created by login. For account authentication, add token to that same private JSON or supply PROXVN_TOKEN to this process/service; the temporary environment from step 6 has already been cleared after you stopped it. Do not assume a previously successful login applies to every config.', 'Các file cấu hình không trộn với nhau: --config chỉ định che token tại thư mục nhà do login tạo. Để xác thực tài khoản, thêm token vào chính JSON riêng đó hoặc cấp PROXVN_TOKEN cho tiến trình/service này; biến môi trường tạm ở bước 6 đã được xóa sau khi bạn dừng lệnh. Không mặc định đăng nhập thành công trước đó áp dụng cho mọi file cấu hình.')}</p>
<p>{L('Follow the complete <a href="/docs/client#linux-service">Linux user-systemd</a> or <a href="/docs/client#windows-startup">Windows Task Scheduler</a> procedure for startup and restart handling. The backend needs its own lifecycle too. If your self-hosted website has valid public HTTPS and its connection-discovery endpoint is configured, you can let it provide both the tunnel address and the control-certificate fingerprint. For a guest test, run <code>proxvn http 3000 --host 127.0.0.1 --discovery-url https://your-site.example/api/public/connection --token= --insecure=false --ui=false</code>; replace the site with yours. No <code>--server</code> is needed with <code>--discovery-url</code>. If discovery is not available, use the direct pinned command in the <a href="/docs/client#self-host">client handbook</a>: verify the control pin independently, then provide <code>--server</code>, <code>--cert-pin</code>, <code>--token=</code> and <code>--insecure=false</code>. An account tunnel must use a key issued by that same private server. The <a href="/docs/self-host">self-host guide</a> covers deployment, HTTPS and discovery.', 'Làm theo đầy đủ quy trình <a href="/docs/client#linux-service">user-systemd trên Linux</a> hoặc <a href="/docs/client#windows-startup">Task Scheduler trên Windows</a> để tự chạy và khởi động lại. Backend cũng cần vòng đời riêng. Nếu website tự host có HTTPS công khai hợp lệ và đã cấu hình endpoint tìm thông tin kết nối, bạn có thể để endpoint cung cấp cả địa chỉ tunnel lẫn fingerprint chứng chỉ điều khiển. Để thử dạng khách, chạy <code>proxvn http 3000 --host 127.0.0.1 --discovery-url https://your-site.example/api/public/connection --token= --insecure=false --ui=false</code>; thay website mẫu bằng website của bạn. Khi có <code>--discovery-url</code> thì không cần <code>--server</code>. Nếu chưa có discovery, dùng lệnh kết nối trực tiếp ghim chứng chỉ trong <a href="/docs/client#self-host">sổ tay client</a>: xác minh pin điều khiển độc lập, rồi truyền <code>--server</code>, <code>--cert-pin</code>, <code>--token=</code> và <code>--insecure=false</code>. Tunnel tài khoản phải dùng key do chính server riêng đó cấp. <a href="/docs/self-host">Hướng dẫn tự host</a> có phần triển khai, HTTPS và discovery.')}</p>
<p>{L('For this temporary exercise, press Ctrl+C in the client terminal and in the Python server terminal, clear any temporary token environment variable, and remove only the demo folder you created after checking its path. The public page should then stop loading. A remembered session can help recover a still-valid reservation on the next run; it does not keep a stopped app reachable.', 'Khi kết thúc bài thử, nhấn Ctrl+C tại terminal client và terminal Python, xóa biến môi trường token tạm nếu có, rồi chỉ dọn thư mục demo do bạn tạo sau khi kiểm tra đúng đường dẫn. Trang công khai sau đó phải ngừng tải. Phiên đã nhớ có thể giúp khôi phục reservation còn hợp lệ lần chạy sau; nó không giữ app đã dừng tiếp tục truy cập được.')}</p>
<p>{L('Keep these four checks for every future setup: the local request succeeds, the client reports the intended target/account, the public request returns the expected app, and stopping the client removes access. They catch the common wrong-port, wrong-config, stale-binary and duplicate-process mistakes before you share a link.', 'Giữ bốn bước kiểm tra cho những lần sau: request nội bộ thành công, client báo đúng đích/tài khoản, request công khai trả đúng app, và dừng client thì mất truy cập. Các bước này giúp bắt lỗi sai port, sai cấu hình, binary cũ và tiến trình trùng trước khi gửi link.')}</p>
<p><a href="/docs/client">{L('Complete client handbook', 'Sổ tay client đầy đủ')}</a> · <a href="/docs/cli">{L('CLI reference', 'Tra cứu CLI')}</a> · <a href="/docs/troubleshooting">{L('Troubleshooting', 'Xử lý lỗi')}</a> · <a href="/blog/self-host-server">{L('Self-host tutorial', 'Bài thực hành tự host server')}</a></p>
"""
    return {
        "slug": "run-client",
        "title": L("From localhost to public HTTPS: a complete ProxVN client walkthrough", "Từ localhost tới HTTPS công khai: thực hành ProxVN client từ đầu tới cuối"),
        "desc": L("Build a safe demo page, install and verify ProxVN, check a live HTTPS tunnel from another network, link your account and prepare your real app for repeatable use.", "Tạo trang demo an toàn, cài và kiểm tra ProxVN, thử tunnel HTTPS từ mạng khác, gắn tài khoản và chuẩn bị ứng dụng thật để dùng ổn định."),
        "content": content,
    }
