"""Plain-language ProxVN basics, rendered in English and Vietnamese.

The shared generator owns navigation, localization of internal links and output.
Importing this module does not generate pages or modify application settings.
"""


def build(m):
    """Render the beginner glossary through the existing documentation wrapper."""
    L = m.L
    title = L("ProxVN basics: what the words mean", "Kiến thức cơ bản: hiểu các khái niệm ProxVN")
    desc = L(
        "Understand clients, servers, tunnels, localhost, ports and public links, then choose the right first steps for using ProxVN or hosting your own server.",
        "Hiểu client, server, tunnel, localhost, cổng mạng và liên kết công khai; biết bắt đầu từ đâu khi dùng ProxVN hoặc tự dựng server.",
    )
    groups = [
        (
            "machines", L("1. The computers involved", "1. Các máy tham gia"),
            [
                ("client", L("Client — the program on your computer", "Client — chương trình trên máy của bạn"), L(
                    "The ProxVN client connects the computer running your app to a ProxVN server. Run it on your laptop, PC or another machine that can reach the app. Keep both the app and the client running while people use the public address.",
                    "ProxVN client kết nối máy đang chạy ứng dụng của bạn với server ProxVN. Chạy client trên laptop, PC hoặc máy có thể truy cập ứng dụng đó. Giữ cả ứng dụng và client hoạt động khi người khác dùng địa chỉ công khai.",
                )),
                ("server", L("Server — the public relay", "Server — máy chuyển tiếp công khai"), L(
                    "The ProxVN server receives connections from the Internet and passes them to your client. You can use the existing public ProxVN service, or install your own server on a publicly reachable machine. Your app continues to run on its original computer.",
                    "Server ProxVN nhận kết nối từ Internet rồi chuyển tới client của bạn. Bạn có thể dùng dịch vụ ProxVN công cộng có sẵn hoặc cài server riêng trên máy truy cập được từ Internet. Ứng dụng vẫn chạy ở máy ban đầu của bạn.",
                )),
                ("tunnel", L("Tunnel — the connection that carries requests", "Tunnel — đường kết nối chuyển yêu cầu"), L(
                    "A tunnel joins a public address to a service on your computer. For example, <code>proxvn http 3000</code> gives visitors a public web address that leads to the app on your computer’s port 3000. Start that app before testing the public address.",
                    "Tunnel nối một địa chỉ công khai tới dịch vụ trên máy bạn. Ví dụ, <code>proxvn http 3000</code> cấp địa chỉ web công khai dẫn tới ứng dụng đang nghe ở cổng 3000 trên máy bạn. Ứng dụng cần được chạy trước khi sử dụng tunnel.",
                )),
                ("vps", L("VPS — a rented computer on the Internet", "VPS — máy thuê trên Internet"), L(
                    "A VPS is a computer you rent from a hosting provider and manage remotely. It can run your own ProxVN server continuously. Self-hosting puts the VPS, domain, backups and maintenance under your responsibility; provider charges are separate from using the public service.",
                    "VPS là máy tính bạn thuê từ nhà cung cấp và quản lý từ xa. Nó có thể chạy server ProxVN riêng liên tục. Khi tự host, bạn chịu trách nhiệm về VPS, domain, sao lưu và bảo trì; chi phí nhà cung cấp tách riêng với việc dùng dịch vụ công cộng.",
                )),
            ],
        ),
        (
            "addresses", L("2. Addresses and ports", "2. Địa chỉ và cổng mạng"),
            [
                ("localhost", L("Localhost — this computer", "Localhost — chính máy đang dùng"), L(
                    "<code>localhost</code> and <code>127.0.0.1</code> point back to the computer making the request. A friend opening <code>http://localhost:3000</code> reaches their own computer. Give them the public HTTPS address printed by ProxVN instead.",
                    "<code>localhost</code> và <code>127.0.0.1</code> chỉ về chính máy đang gửi yêu cầu. Nếu bạn bè mở <code>http://localhost:3000</code>, họ sẽ truy cập máy của họ. Hãy gửi địa chỉ HTTPS công khai do ProxVN in ra.",
                )),
                ("port", L("Port — a numbered entrance to an app", "Port — cổng có số để tìm ứng dụng"), L(
                    "One computer can run several services, each listening on a port number. In <code>http://127.0.0.1:3000</code>, 3000 identifies the local web service. Use your app’s actual port in the tunnel command; public TCP/UDP tunnels may receive a different public port.",
                    "Một máy có thể chạy nhiều dịch vụ, mỗi dịch vụ nghe ở một cổng có số. Trong <code>http://127.0.0.1:3000</code>, số 3000 xác định dịch vụ web local. Dùng đúng cổng ứng dụng trong lệnh tunnel; tunnel TCP/UDP có thể được cấp cổng công khai khác số cổng local.",
                )),
                ("domain", L("Domain and subdomain — readable Internet names", "Domain và subdomain — tên dễ đọc trên Internet"), L(
                    "A domain is a readable address such as <code>example.com</code>. A subdomain adds a name in front, such as <code>demo.example.com</code>. ProxVN prints the actual assigned web address; copy that result rather than guessing a name. See <a href=\"/docs/addresses\">how addresses are assigned</a> if you need a stable name.",
                    "Domain là tên miền dễ đọc như <code>example.com</code>. Subdomain thêm tên phía trước, như <code>demo.example.com</code>. ProxVN in ra địa chỉ web thực sự được cấp; hãy chép kết quả đó thay vì tự đoán tên. Xem <a href=\"/docs/addresses\">cách cấp địa chỉ</a> nếu cần giữ tên ổn định.",
                )),
                ("dns", L("DNS — the directory for domain names", "DNS — nơi tra cứu tên miền"), L(
                    "DNS tells computers where a domain name leads. The public ProxVN service already has its own DNS setup. When you host a server yourself, you configure the domain records to direct visitors and clients to your VPS; the self-host tutorial shows which records to create.",
                    "DNS giúp máy tính tra cứu tên miền dẫn tới đâu. Dịch vụ ProxVN công cộng đã có cấu hình DNS riêng. Khi tự host server, bạn cấu hình bản ghi tên miền để người truy cập và client tìm tới VPS của mình; bài hướng dẫn tự host chỉ rõ các bản ghi cần tạo.",
                )),
            ],
        ),
        (
            "connections", L("3. What you can share", "3. Những thứ có thể chia sẻ"),
            [
                ("http-https", L("HTTP and HTTPS — websites and web APIs", "HTTP và HTTPS — website và API web"), L(
                    "These are the ways browsers and web tools exchange requests and responses. HTTPS encrypts the visitor’s connection. Use <code>proxvn http 3000</code> for a web app on local port 3000, then open the printed HTTPS URL. Your app still controls its own login and access rules.",
                    "Đây là cách trình duyệt và công cụ web trao đổi yêu cầu, phản hồi. HTTPS mã hóa kết nối của người truy cập. Dùng <code>proxvn http 3000</code> cho ứng dụng web ở cổng local 3000, rồi mở URL HTTPS được in ra. Ứng dụng vẫn tự quản lý đăng nhập và quyền truy cập.",
                )),
                ("tcp-udp", L("TCP and UDP — the connection type a service uses", "TCP và UDP — kiểu kết nối dịch vụ sử dụng"), L(
                    "Services choose how to exchange data. SSH commonly uses TCP; some game servers use UDP. Select the type your actual service needs, for example <code>proxvn tcp 22</code> for an existing SSH service or <code>proxvn udp 19132</code> for a game server using that UDP port. Visitors use a compatible app and the printed host and port.",
                    "Mỗi dịch vụ dùng một cách trao đổi dữ liệu. SSH thường dùng TCP; một số game server dùng UDP. Chọn đúng kiểu mà dịch vụ thực tế cần, ví dụ <code>proxvn tcp 22</code> cho SSH đã chạy hoặc <code>proxvn udp 19132</code> cho game server dùng cổng UDP đó. Người truy cập dùng ứng dụng tương ứng và đúng host, cổng được in ra.",
                )),
                ("webhook", L("Webhook — another service calls your app", "Webhook — dịch vụ khác gọi tới ứng dụng của bạn"), L(
                    "A webhook is an automatic web request sent when something happens, such as a test payment event. An HTTP tunnel gives that external service an address it can reach while your app runs locally. Use test events and keep the sender’s signature checks enabled. See the <a href=\"/docs/webhook\">webhook guide</a>.",
                    "Webhook là yêu cầu web tự động được gửi khi có sự kiện, chẳng hạn một thanh toán thử. Tunnel HTTP cung cấp địa chỉ để dịch vụ bên ngoài gọi tới ứng dụng đang chạy local. Dùng sự kiện thử và giữ bước kiểm tra chữ ký của bên gửi. Xem <a href=\"/docs/webhook\">hướng dẫn webhook</a>.",
                )),
                ("webdav", L("WebDAV — open a shared folder like a network drive", "WebDAV — mở thư mục chia sẻ như ổ đĩa mạng"), L(
                    "ProxVN’s folder-sharing mode provides a browser link and a WebDAV address ending in <code>/webdav</code>. WebDAV lets a compatible file manager browse the shared folder. Use the username and password printed by the client; choose read-only sharing if recipients should only view or download. See <a href=\"/docs/file-sharing\">folder sharing</a>.",
                    "Chế độ chia sẻ thư mục của ProxVN cung cấp link trình duyệt và địa chỉ WebDAV có đuôi <code>/webdav</code>. WebDAV cho phép trình quản lý file tương thích duyệt thư mục đã chia sẻ. Cần tài khoản, mật khẩu được cung cấp; chọn quyền chỉ đọc nếu người nhận chỉ được xem hoặc tải xuống. Xem <a href=\"/docs/file-sharing\">chia sẻ thư mục</a>.",
                )),
            ],
        ),
        (
            "access", L("4. Accounts and trust", "4. Tài khoản và độ tin cậy"),
            [
                ("console", L("Console — the management website", "Console — trang web quản lý"), L(
                    "The Console is the browser page for your account, active tunnels, reserved names and API key. The server operator also has administration screens. Use the Console belonging to the server you connect to; accounts on separate servers are separate.",
                    "Console là trang trên trình duyệt để quản lý tài khoản, tunnel đang chạy, tên đã đăng ký và API key. Người quản trị server có thêm màn hình quản trị. Dùng Console của đúng server bạn kết nối; tài khoản trên các server khác nhau là riêng biệt.",
                )),
                ("api-key", L("API key — the client’s account credential", "API key — thông tin để client nhận diện tài khoản"), L(
                    "An API key tells the ProxVN server which account owns a tunnel. Copy your own key from the correct Console and save it using the account instructions. Treat it like a password. It identifies the tunnel owner; visitor login remains your app’s responsibility.",
                    "API key cho server ProxVN biết tunnel thuộc tài khoản nào. Lấy key của bạn từ đúng Console rồi lưu theo hướng dẫn tài khoản. Giữ kín key như mật khẩu. Key nhận diện chủ tunnel; ứng dụng của bạn vẫn chịu trách nhiệm đăng nhập của người truy cập.",
                )),
                ("certificate-pin", L("Certificate pin — a check for the server’s identity", "Certificate pin — dấu kiểm tra danh tính server"), L(
                    "A certificate pin is a public fingerprint the client uses to recognize the server it is connecting to. For the official server, the client fetches the current pins from a trusted HTTPS discovery address. For your own server, obtain and verify its fingerprint through a trusted channel. If the client warns that it changed, check with the operator before reconnecting; the <a href=\"/docs/self-host#client\">self-host reference</a> explains this step.",
                    "Certificate pin là dấu vân tay công khai để client nhận ra đúng server đang kết nối. Với server chính thức, client tự lấy pin hiện hành qua địa chỉ HTTPS đáng tin (discovery). Với server riêng, lấy và đối chiếu dấu vân tay qua kênh đáng tin. Nếu client báo dấu này thay đổi, xác minh với người quản trị trước khi kết nối lại; <a href=\"/docs/self-host#client\">tài liệu tự host</a> giải thích bước này.",
                )),
                ("checksum", L("Checksum — check that a download matches", "Checksum — kiểm tra file tải về có khớp"), L(
                    "A SHA-256 checksum is a fingerprint of a file. Comparing a downloaded file with the published checksum detects a different or damaged download. Use a trusted download source as well: a matching checksum alone does not establish who published the file. The installer checks the provided download checksums for you.",
                    "Checksum SHA-256 là dấu vân tay của file. So sánh file tải về với checksum được công bố giúp phát hiện file khác bản hoặc bị hỏng. Đồng thời chọn nguồn tải đáng tin: chỉ khớp checksum chưa chứng minh ai đã phát hành file. Installer kiểm tra checksum các file tải về cho bạn.",
                )),
            ],
        ),
        (
            "everyday", L("5. Running the tools", "5. Chạy các công cụ"),
            [
                ("terminal", L("Terminal — where you type commands", "Terminal — nơi nhập lệnh"), L(
                    "A terminal is a text window for running programs. On Windows you can use PowerShell; on macOS or Linux use the Terminal app. In a command example, copy the command rather than a printed <code>$</code> prompt. Commands marked local run on your app computer; VPS commands run in your server’s SSH session.",
                    "Terminal là cửa sổ văn bản để chạy chương trình. Trên Windows có thể dùng PowerShell; trên macOS hoặc Linux dùng ứng dụng Terminal. Trong ví dụ, chép lệnh thay vì dấu nhắc <code>$</code> được in kèm. Lệnh ghi local chạy trên máy có ứng dụng; lệnh ghi VPS chạy trong phiên SSH của máy chủ.",
                )),
                ("config", L("Configuration — saved choices", "Cấu hình — các lựa chọn được lưu lại"), L(
                    "A configuration file saves choices such as the server address, local port or language so you can reuse them. Command flags can override saved choices, and credentials may also come from the environment. Follow the <a href=\"/docs/client#config\">client configuration instructions</a> before editing an existing file, especially one containing your API key.",
                    "File cấu hình lưu lựa chọn như địa chỉ server, cổng local hoặc ngôn ngữ để dùng lại. Tham số lệnh có thể ghi đè lựa chọn đã lưu; thông tin tài khoản cũng có thể đến từ biến môi trường. Đọc <a href=\"/docs/client#config\">hướng dẫn cấu hình client</a> trước khi sửa file hiện có, nhất là file chứa API key.",
                )),
                ("background", L("Background service — keep a program running", "Chạy nền — duy trì chương trình hoạt động"), L(
                    "A background service runs without an open terminal and can be configured to start again after a reboot. Use the guide for your operating system once a normal tunnel works. Your computer, network and target app still need to stay available; putting the computer to sleep interrupts access.",
                    "Dịch vụ chạy nền hoạt động mà không cần giữ cửa sổ terminal, có thể được cấu hình chạy lại sau khi khởi động máy. Khi tunnel thông thường đã chạy được, làm theo hướng dẫn đúng hệ điều hành. Máy tính, mạng và ứng dụng đích vẫn cần hoạt động; để máy ngủ sẽ làm gián đoạn truy cập.",
                )),
                ("docker", L("Docker — package a program and its dependencies", "Docker — đóng gói chương trình cùng thành phần cần thiết"), L(
                    "Docker runs a program inside a container with a defined environment. It is an optional way to run ProxVN, useful when you already manage containers. You still need persistent storage, network access and backups. Beginners can start with the regular client installer; the server guide includes a separate Docker path.",
                    "Docker chạy chương trình trong container có môi trường xác định. Đây là cách chạy ProxVN tùy chọn, phù hợp khi bạn đã quản lý container. Vẫn cần nơi lưu dữ liệu bền vững, kết nối mạng và sao lưu. Người mới có thể bắt đầu bằng installer client thông thường; hướng dẫn server có phần Docker riêng.",
                )),
            ],
        ),
    ]
    toc = " · ".join(f'<a href="#{slug}">{heading}</a>' for slug, heading, _ in groups)
    toc += ' · <a href="#questions">' + L("Common questions", "Câu hỏi thường gặp") + '</a>'
    toc += ' · <a href="#start">' + L("Where to start", "Bắt đầu từ đâu") + '</a>'
    definitions = "".join(
        f'<h2 id="{slug}">{heading}</h2>' + "".join(
            f'<h3 id="{term_id}">{term}</h3><p>{meaning}</p>'
            for term_id, term, meaning in terms
        )
        for slug, heading, terms in groups
    )
    content = f"""
<h1>{title}</h1>
<p class="lead">{L('ProxVN gives people on the Internet a way to reach an app or folder on your computer. This page explains the words you will see before you follow the installation commands.', 'ProxVN giúp người trên Internet truy cập ứng dụng hoặc thư mục trên máy của bạn. Trang này giải thích các khái niệm sẽ gặp trước khi bạn làm theo lệnh cài đặt.')}</p>
<div class="callout"><p>{L('<b>The usual starting point:</b> your app and the ProxVN client run on your own computer; the existing public ProxVN server relays visitors to it. Install the client locally, start your app, then open a tunnel. Rent and configure a VPS only if you choose to operate your own server.', '<b>Cách bắt đầu thông thường:</b> ứng dụng và ProxVN client chạy trên máy của bạn; server ProxVN công cộng có sẵn chuyển tiếp người truy cập tới đó. Cài client trên máy local, chạy ứng dụng rồi mở tunnel. Chỉ thuê và cấu hình VPS khi bạn chọn tự vận hành server riêng.')}</p></div>
<nav aria-label="{L('On this page', 'Trong trang này')}"><p>{toc}</p></nav>
{definitions}
<h2 id="questions">{L('6. Common workflow questions', '6. Câu hỏi thường gặp khi sử dụng')}</h2>
<h3 id="need-server">{L('Do I need to install both a client and a server?', 'Có cần cài cả client lẫn server không?')}</h3>
<p>{L('To use the existing public service, install the client on the computer running your app. The public server is already operated for you. Follow the self-host tutorial when you want to manage your own relay, website and accounts.', 'Để dùng dịch vụ công cộng có sẵn, cài client trên máy đang chạy ứng dụng. Server công cộng đã được vận hành sẵn. Làm theo bài tự host khi bạn muốn tự quản lý máy chuyển tiếp, website và tài khoản riêng.')}</p>
<h3 id="stay-online">{L('Can I turn off my computer after sharing the link?', 'Gửi link rồi có thể tắt máy không?')}</h3>
<p>{L('Your app computer must stay on and connected, with both the app and client running. Visitors reach the app on that computer through the relay. Sleep, shutdown, a disconnected client or a stopped app interrupts access. A background service helps keep the client running but cannot keep a sleeping computer online.', 'Máy có ứng dụng phải luôn bật, có mạng, đồng thời chạy cả ứng dụng và client. Người truy cập đi qua máy chuyển tiếp để tới ứng dụng trên máy đó. Máy ngủ, tắt máy, client mất kết nối hoặc ứng dụng dừng đều làm gián đoạn truy cập. Chạy nền giúp duy trì client nhưng không giữ một máy đang ngủ hoạt động trên mạng.')}</p>
<h3 id="cost">{L('Which option costs money?', 'Phương án nào có chi phí?')}</h3>
<p>{L('The public ProxVN service is offered free; check its current account limits in the Console. Running your own server means arranging and paying for your VPS, domain and any other provider services you choose. You also maintain updates and backups. Ordinary Internet or mobile-data charges remain with your own provider.', 'Dịch vụ ProxVN công cộng được cung cấp miễn phí; xem giới hạn tài khoản hiện tại trong Console. Tự chạy server nghĩa là bạn tự chuẩn bị và thanh toán VPS, domain cùng dịch vụ nhà cung cấp khác mà bạn chọn. Bạn cũng tự bảo trì cập nhật và sao lưu. Cước Internet hoặc dữ liệu di động vẫn theo nhà cung cấp của bạn.')}</p>
<h3 id="visitor-access">{L('Who can open the public address?', 'Ai có thể mở địa chỉ công khai?')}</h3>
<p>{L('Anyone with network access to the address can attempt to reach the exposed service. An HTTPS link or an account API key does not add a visitor password to an ordinary web app. Keep the app’s own authentication and permissions in place for private content. Folder-sharing mode has its own username/password. A browser is enough to visit an ordinary web tunnel; TCP/UDP services require their corresponding client apps.', 'Bất kỳ ai truy cập mạng tới địa chỉ đó đều có thể thử kết nối dịch vụ được mở. Link HTTPS hoặc API key tài khoản không tự thêm mật khẩu cho người xem ứng dụng web thông thường. Giữ cơ chế đăng nhập và phân quyền của ứng dụng đối với nội dung riêng tư. Chế độ chia sẻ thư mục có tài khoản, mật khẩu riêng. Trình duyệt đủ để xem tunnel web thông thường; dịch vụ TCP/UDP cần ứng dụng client tương ứng.')}</p>
<h3 id="first-check">{L('What should I check before opening a tunnel?', 'Nên kiểm tra gì trước khi mở tunnel?')}</h3>
<p>{L('First open your app locally and confirm its port. Next run the ProxVN client on a machine that can reach that app. Copy the actual public address printed by the client and try it from another network. If it fails, keep the client output and follow the <a href="/docs/troubleshooting">troubleshooting guide</a>; remove credentials before sharing logs.', 'Trước tiên mở ứng dụng bằng địa chỉ local và xác nhận cổng. Sau đó chạy ProxVN client trên máy truy cập được ứng dụng đó. Chép đúng địa chỉ công khai client in ra rồi thử từ mạng khác. Nếu lỗi, giữ thông báo client và xem <a href="/docs/troubleshooting">hướng dẫn xử lý sự cố</a>; che thông tin đăng nhập trước khi chia sẻ log.')}</p>
<h2 id="start">{L('7. Choose your next step', '7. Chọn bước tiếp theo')}</h2>
<ul>
<li>{L('<a href="/blog/run-client">First public link, step by step</a>: install the client, run a small test app and verify the shared address.', '<a href="/blog/run-client">Tạo link công khai đầu tiên, từng bước</a>: cài client, chạy ứng dụng thử nhỏ và kiểm tra địa chỉ đã chia sẻ.')}</li>
<li>{L('<a href="/docs/client">Complete client handbook</a>: platform-specific commands, accounts, file sharing and background operation.', '<a href="/docs/client">Hướng dẫn client đầy đủ</a>: lệnh theo hệ điều hành, tài khoản, chia sẻ file và chạy nền.')}</li>
<li>{L('<a href="/blog/self-host-server">Build your own server, step by step</a>: prepare a VPS and domain, then connect your local client to it.', '<a href="/blog/self-host-server">Tự dựng server, từng bước</a>: chuẩn bị VPS, domain rồi kết nối client local tới server đó.')}</li>
</ul>
"""
    m.docs_page("glossary", title, desc, content)
