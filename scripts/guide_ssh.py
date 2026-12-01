"""SSH tunnels (no client install), rendered in English and Vietnamese.

Server-specific values are placeholders filled in by the Go server at
request time: __SSH_P__ ("-p 443 "), __TUNNEL_HOST__, __HTTP_DOMAIN__,
__SSH_FINGERPRINT__ and __SSH_STATE__ ("on"/"off").
Importing this module does not generate pages.
"""

SSH = "ssh __SSH_P__"
HOST = "__TUNNEL_HOST__"


def build(m):
    L, cmd, pre = m.L, m.cmd, m.pre
    title = L("SSH tunnels: no install needed", "Tunnel bằng SSH: không cần cài gì")
    desc = L(
        "Open an HTTP or TCP tunnel with the ssh command already on Linux, macOS and Windows: one line, no download, optional password, IP allowlist, QR code and request inspector.",
        "Mở tunnel HTTP hoặc TCP bằng lệnh ssh có sẵn trên Linux, macOS, Windows: một dòng lệnh, không cần tải gì, có mật khẩu, giới hạn IP, mã QR và xem request.",
    )

    def row(*cells):
        return "<tr>" + "".join(f"<td>{c}</td>" for c in cells) + "</tr>"

    options = [
        ("<code>b:user:pass</code>", L("Ask visitors for a username and password (basic auth). Repeat for more users.", "Bắt người xem nhập tài khoản/mật khẩu (basic auth). Lặp lại để thêm người."), "<code>'b:team:Mat-Khau-Manh'</code>"),
        ("<code>k:token</code>", L("Require <code>Authorization: Bearer token</code>, handy for APIs and webhooks. At least 8 characters.", "Yêu cầu header <code>Authorization: Bearer token</code>, hợp cho API và webhook. Tối thiểu 8 ký tự."), "<code>'k:s3cret-token'</code>"),
        ("<code>w:ip/cidr,…</code>", L("Only these addresses may connect. Works for HTTP, TCP and TLS.", "Chỉ các địa chỉ này được kết nối. Dùng được cho HTTP, TCP và TLS."), "<code>'w:203.0.113.0/24,198.51.100.7'</code>"),
        ("<code>a:Name:Value</code>", L("Add a request header for your app.", "Thêm header vào request gửi tới ứng dụng."), "<code>'a:X-Env:staging'</code>"),
        ("<code>u:Name:Value</code>", L("Replace a request header. <code>u:Host:…</code> changes the Host your app sees.", "Thay header. <code>u:Host:…</code> đổi Host mà ứng dụng nhìn thấy."), "<code>'u:Host:myapp.local'</code>"),
        ("<code>r:Name</code>", L("Remove a request header.", "Xóa một header."), "<code>'r:Cookie'</code>"),
        ("<code>co</code>", L("Answer CORS preflight requests and add <code>Access-Control-Allow-Origin</code>.", "Tự trả lời CORS preflight và thêm <code>Access-Control-Allow-Origin</code>."), "<code>co</code>"),
        ("<code>x:passpreflight</code>", L("Let CORS preflight (OPTIONS) through without the password or token.", "Cho CORS preflight (OPTIONS) đi qua mà không cần mật khẩu/token."), "<code>x:passpreflight</code>"),
        ("<code>x:xff[:Header]</code>", L("Put the visitor IP in a header of your choice (<code>X-Forwarded-For</code> is always sent).", "Đưa IP người xem vào header bạn chọn (<code>X-Forwarded-For</code> luôn có sẵn)."), "<code>x:xff:X-Client-IP</code>"),
        ("<code>x:localtls[:sni]</code>", L("Your local app speaks HTTPS (self-signed is fine).", "Ứng dụng local chạy HTTPS (chứng chỉ tự ký vẫn được)."), "<code>x:localtls</code>"),
        ("<code>qr</code>", L("Print a QR code of the public URL, to open it on a phone.", "In mã QR của URL để mở nhanh trên điện thoại."), "<code>qr</code>"),
        ("<code>x:nolog</code>", L("Do not print each request in the terminal.", "Không in từng request ra terminal."), "<code>x:nolog</code>"),
    ]
    opt_rows = "".join(row(o, d, e) for o, d, e in options)

    content = f"""
<h1>{title}</h1>
<p class="lead">{L('If a computer has the <code>ssh</code> command (built into Linux, macOS and Windows 10/11), it can publish a local app with one line. Nothing to download, no account needed to try it.', 'Máy nào có lệnh <code>ssh</code> (có sẵn trên Linux, macOS và Windows 10/11) là đưa được ứng dụng local ra Internet bằng một dòng lệnh. Không cần tải gì, không cần tài khoản để dùng thử.')}</p>
<div class="callout warn" data-ssh-state="__SSH_STATE__"><p>{L('<b>This server has not enabled SSH tunnels.</b> The commands below will not work here; use the <a href="/download">ProxVN client</a>, or ask the operator to enable the SSH gateway (see <a href="/docs/self-host#ssh">self-hosting</a>).', '<b>Server này chưa bật tunnel SSH.</b> Các lệnh bên dưới sẽ không chạy ở đây; hãy dùng <a href="/download">ProxVN client</a>, hoặc nhờ người quản trị bật SSH gateway (xem <a href="/docs/self-host#ssh">tự dựng server</a>).')}</p></div>

<h2 id="quick">{L('1. Your first tunnel', '1. Tunnel đầu tiên')}</h2>
<p>{L('Start your app (here on port 3000), then run:', 'Chạy ứng dụng của bạn (ví dụ ở cổng 3000), rồi chạy:')}</p>
{cmd(f"{SSH}-R0:localhost:3000 {HOST}")}
<p>{L('The terminal prints a link such as <code>https://abc123.__HTTP_DOMAIN__</code>, the limits that apply and then every request as it arrives. Keep the window open; press <kbd>Ctrl</kbd>+<kbd>C</kbd> to stop.', 'Terminal in ra link dạng <code>https://abc123.__HTTP_DOMAIN__</code>, các giới hạn đang áp dụng, rồi từng request khi có người truy cập. Giữ cửa sổ mở; bấm <kbd>Ctrl</kbd>+<kbd>C</kbd> để dừng.')}</p>
<div class="callout"><p>{L('<code>-R0:localhost:3000</code> means “publish my local port 3000”. Change <code>3000</code> to your app’s port. The <code>-p</code> port goes through firewalls that only allow web traffic.', '<code>-R0:localhost:3000</code> nghĩa là “đưa cổng 3000 trên máy tôi ra ngoài”. Đổi <code>3000</code> thành cổng của ứng dụng. Cổng sau <code>-p</code> đi qua được cả mạng chỉ cho phép truy cập web.')}</p></div>

<h2 id="modes">{L('2. HTTP, TCP and your own name', '2. HTTP, TCP và tên riêng')}</h2>
<div class="table-wrap"><table>
<tr><th>{L('You want', 'Bạn muốn')}</th><th>{L('Command', 'Lệnh')}</th></tr>
{row(L('Website, API, webhook', 'Web, API, webhook'), f"<code>{SSH}-R0:localhost:3000 {HOST}</code>")}
{row(L('SSH, RDP, database, Minecraft Java (TCP)', 'SSH, RDP, database, Minecraft Java (TCP)'), f"<code>{SSH}-R0:localhost:22 tcp@{HOST}</code>")}
{row(L('Use your account (type the API key when asked)', 'Dùng tài khoản (nhập API key khi được hỏi)'), f"<code>{SSH}-R0:localhost:3000 login@{HOST}</code>")}
{row(L('Use your account without prompting', 'Dùng tài khoản không cần nhập lại key'), f"<code>{SSH}-R0:localhost:3000 pvn_KEY@{HOST}</code>")}
{row(L('Fixed name <code>myshop</code> (account)', 'Tên cố định <code>myshop</code> (tài khoản)'), f"<code>{SSH}-R myshop:80:localhost:3000 pvn_KEY@{HOST}</code>")}
{row(L('QR code for your phone', 'Mã QR để mở trên điện thoại'), f"<code>{SSH}-R0:localhost:3000 qr@{HOST}</code>")}
</table></div>
<p>{L('HTTP tunnels share the HTTPS port and are told apart by name, so they never use a public TCP port. Only <code>tcp@</code> receives a port, shown as <code>tcp://__TUNNEL_HOST__:PORT</code>. Words in the user name can be combined with <code>+</code>, e.g. <code>tcp+qr+login@</code>.', 'Tunnel HTTP dùng chung cổng HTTPS và được phân biệt theo tên, nên không chiếm cổng TCP công khai nào. Chỉ <code>tcp@</code> mới được cấp cổng, hiển thị dạng <code>tcp://__TUNNEL_HOST__:PORT</code>. Các từ trong tên người dùng ghép được bằng <code>+</code>, ví dụ <code>tcp+qr+login@</code>.')}</p>

<h2 id="anonymous">{L('3. Without an account vs. with an API key', '3. Không tài khoản và có API key')}</h2>
<div class="table-wrap"><table>
<tr><th></th><th>{L('Without an account', 'Không tài khoản')}</th><th>{L('With an API key', 'Có API key')}</th></tr>
{row(L('Time limit', 'Thời gian'), L('Ends automatically (60 minutes by default)', 'Tự hết hạn (mặc định 60 phút)'), L('Unlimited', 'Không giới hạn'))}
{row(L('Tunnels at once', 'Số tunnel cùng lúc'), L('2 per IP by default', 'Mặc định 2 mỗi IP'), L('Your account limit', 'Theo giới hạn tài khoản'))}
{row(L('Speed / traffic', 'Tốc độ / dung lượng'), L('Capped per tunnel', 'Có giới hạn mỗi tunnel'), L('Unlimited', 'Không giới hạn'))}
{row(L('Name', 'Tên miền con'), L('Random', 'Ngẫu nhiên'), L('Your choice', 'Tự chọn'))}
{row(L('Visitors with a browser', 'Người xem bằng trình duyệt'), L('See a safety warning page first', 'Thấy trang cảnh báo an toàn trước'), L('Go straight to your app', 'Vào thẳng ứng dụng'))}
</table></div>
<p>{L('The exact limits of this server are printed when the tunnel opens. The warning page protects visitors from phishing on anonymous links; API clients, webhooks and <code>curl</code> are not affected. Get an API key by <a href="/docs/account">creating a free account</a>.', 'Giới hạn chính xác của server này được in ra khi tunnel mở. Trang cảnh báo giúp người xem tránh lừa đảo qua link ẩn danh; API, webhook và <code>curl</code> không bị ảnh hưởng. Lấy API key bằng cách <a href="/docs/account">tạo tài khoản miễn phí</a>.')}</p>

<h2 id="options">{L('4. Password, IP allowlist, headers and more', '4. Mật khẩu, giới hạn IP, header và hơn nữa')}</h2>
<p>{L('Write options after the host name. The server applies them before the first visitor gets through, and the terminal lists any option it did not understand.', 'Viết tùy chọn sau tên host. Server áp dụng chúng trước khi người xem đầu tiên vào được, và terminal liệt kê tùy chọn nào bị viết sai.')}</p>
{cmd(f"{SSH}-R0:localhost:3000 {HOST} 'b:team:Mat-Khau-Manh' 'w:203.0.113.0/24' co qr")}
<div class="table-wrap"><table>
<tr><th>{L('Option', 'Tùy chọn')}</th><th>{L('What it does', 'Tác dụng')}</th><th>{L('Example', 'Ví dụ')}</th></tr>
{opt_rows}
</table></div>
<div class="callout"><p>{L('Wrap options in single quotes so your shell keeps them intact. Options that only make sense for HTTP are ignored for <code>tcp@</code> tunnels, with a note in the terminal.', 'Đặt tùy chọn trong dấu nháy đơn để shell giữ nguyên. Tùy chọn chỉ dành cho HTTP sẽ bị bỏ qua với tunnel <code>tcp@</code>, kèm thông báo trong terminal.')}</p></div>

<h2 id="inspector">{L('5. See every request in the browser', '5. Xem từng request trên trình duyệt')}</h2>
<p>{L('Add <code>-L4300:localhost:4300</code> and open <a href="http://localhost:4300">http://localhost:4300</a> on your computer: the last 200 requests with method, path, status, timing and headers, updated live.', 'Thêm <code>-L4300:localhost:4300</code> rồi mở <a href="http://localhost:4300">http://localhost:4300</a> trên máy bạn: 200 request gần nhất với method, đường dẫn, mã trạng thái, thời gian và header, tự cập nhật.')}</p>
{cmd(f"{SSH}-L4300:localhost:4300 -R0:localhost:3000 {HOST}")}
<p>{L('The inspector exists only inside your own SSH connection. Nobody else can open it, and ProxVN does not accept any other <code>-L</code> forward.', 'Trang xem request chỉ tồn tại trong kết nối SSH của bạn. Người khác không mở được, và ProxVN không chấp nhận <code>-L</code> nào khác.')}</p>

<h2 id="keep-running">{L('6. Keep it running and reconnect automatically', '6. Chạy liên tục và tự kết nối lại')}</h2>
<p><b>Linux / macOS</b></p>
{cmd(f"while true; do {SSH}-o ServerAliveInterval=30 -o ExitOnForwardFailure=yes -R0:localhost:3000 {HOST}; sleep 3; done")}
<p><b>Windows (PowerShell)</b></p>
{cmd(f"while ($true) {{ {SSH}-o ServerAliveInterval=30 -o ExitOnForwardFailure=yes -R0:localhost:3000 {HOST}; Start-Sleep 3 }}", "PS>")}
<p>{L('Anonymous tunnels get a new random name after each reconnect. For a link that never changes, use an API key with your own name (<code>-R myshop:80:…</code>) or the <a href="/download">ProxVN client</a>, which also reconnects by itself.', 'Tunnel ẩn danh nhận tên ngẫu nhiên mới sau mỗi lần kết nối lại. Muốn link không đổi, dùng API key với tên riêng (<code>-R myshop:80:…</code>) hoặc <a href="/download">ProxVN client</a>, vốn tự kết nối lại.')}</p>

<h2 id="verify">{L('7. Check the server key', '7. Kiểm tra khóa của server')}</h2>
<p>{L('The first time, ssh asks whether to trust the server. Continue only if the fingerprint it shows matches this one:', 'Lần đầu kết nối, ssh hỏi có tin server không. Chỉ đồng ý nếu dấu vân tay hiện ra trùng với:')}</p>
{pre("ED25519 __SSH_FINGERPRINT__")}

<h2 id="client-or-ssh">{L('8. SSH or the ProxVN client?', '8. Dùng SSH hay ProxVN client?')}</h2>
<div class="table-wrap"><table>
<tr><th></th><th>SSH</th><th>{L('ProxVN client', 'ProxVN client')}</th></tr>
{row(L('Install', 'Cài đặt'), L('Nothing', 'Không cần'), L('One small file', 'Một file nhỏ'))}
{row('HTTP / TCP', '✓', '✓')}
{row(L('UDP (game servers, VoIP)', 'UDP (server game, VoIP)'), L('Not possible over SSH', 'SSH không hỗ trợ'), '✓')}
{row(L('Folder sharing, MCP, background service', 'Chia sẻ thư mục, MCP, chạy nền'), '—', '✓')}
{row(L('Best for', 'Hợp nhất khi'), L('Quick demos, borrowed or locked-down machines', 'Demo nhanh, máy mượn hoặc máy không được cài phần mềm'), L('Daily use, best speed', 'Dùng hằng ngày, tốc độ tốt nhất'))}
</table></div>
<p>{L('<b>Advanced:</b> <code>tls+login@</code> relays raw TLS to your own HTTPS server (end-to-end encryption, your own certificate). It needs an API key and only works on servers whose tunnel names are not behind a CDN proxy.', '<b>Nâng cao:</b> <code>tls+login@</code> chuyển nguyên luồng TLS tới server HTTPS của bạn (mã hóa đầu-cuối, chứng chỉ của bạn). Cần API key và chỉ chạy trên server mà tên tunnel không đi qua proxy CDN.')}</p>

<h2 id="problems">{L('9. Common problems', '9. Lỗi thường gặp')}</h2>
<div class="table-wrap"><table>
<tr><th>{L('Message', 'Thông báo')}</th><th>{L('What to do', 'Cách xử lý')}</th></tr>
{row("<code>Connection refused</code> / <code>timed out</code>", L('Check the <code>-p</code> port and the host name. Without <code>-p</code>, ssh uses port 22, which is not ProxVN.', 'Kiểm tra cổng <code>-p</code> và tên host. Thiếu <code>-p</code> thì ssh dùng cổng 22, không phải ProxVN.'))}
{row("<code>Permission denied</code>", L('Wrong API key, or this server only accepts accounts. Try <code>login@</code> and paste the key again.', 'Sai API key, hoặc server chỉ nhận tài khoản. Thử <code>login@</code> và dán lại key.'))}
{row("<code>remote port forwarding failed</code>", L('A limit was reached (tunnels per IP, server capacity) or <code>tcp@</code> is not allowed without an account. The terminal shows the reason when opened without <code>-N</code>.', 'Đã chạm giới hạn (số tunnel mỗi IP, sức chứa server) hoặc <code>tcp@</code> không cho phép khi không có tài khoản. Chạy không kèm <code>-N</code> để terminal hiện lý do.'))}
{row(L('Browser shows 502', 'Trình duyệt báo 502'), L('Your app is not running on the port after <code>localhost:</code>, or it only speaks HTTPS (add <code>x:localtls</code>).', 'Ứng dụng chưa chạy ở cổng sau <code>localhost:</code>, hoặc chỉ chạy HTTPS (thêm <code>x:localtls</code>).'))}
{row(L('Tunnel closed after a while', 'Tunnel tự đóng sau một lúc'), L('Anonymous time or traffic limit; use an API key or the reconnect loop above.', 'Hết thời gian hoặc dung lượng ẩn danh; dùng API key hoặc vòng lặp kết nối lại ở trên.'))}
</table></div>
"""
    m.docs_page("ssh", title, desc, content)
