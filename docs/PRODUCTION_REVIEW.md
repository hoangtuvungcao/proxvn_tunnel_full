# Biên bản rà soát production — 2026-12-01

Phạm vi: mã nguồn hiện tại trong working tree, CLI, tunnel server, fileserver,
website, Console và cấu hình build/vận hành. Đây là kết quả sửa lỗi và kiểm tra
trước phát hành và xác minh bản 9.0.0 đã triển khai lên production bên dưới. Các thay đổi thương hiệu
và tính năng SMTP đang có trong working tree được giữ lại, không coi là phát hiện
bảo mật mới của đợt rà soát này.

## Các nhóm đã sửa

* **Đăng nhập và phân quyền:** kiểm tra chữ ký/issuer/thời hạn JWT và tài khoản,
  vai trò hiện tại trong DB; ràng buộc phiên với phiên bản mật khẩu để thu hồi
  phiên sau đổi mật khẩu hoặc xóa tài khoản. Bổ sung kiểm tra Unicode/giới hạn
  72 byte của bcrypt, Origin/CORS và giới hạn yêu cầu theo đúng nguồn gọi.
* **Client và tunnel:** kiểm tra certificate pin cả khi TLS nối lại; trust store
  hỏng bị từ chối; ghi cấu hình riêng tư theo cách thay thế nguyên tử. Giới hạn
  kích thước control frame/hàng đợi, xử lý reconnect/heartbeat/close đồng thời,
  kiểm tra quyền sở hữu proxy callback và xác thực gói UDP kèm chống phát lại.
  Reader/phiên cũ không được đóng phiên thay thế mới.
* **Fileserver:** chặn thoát thư mục gốc qua traversal/symlink; quyền truy cập
  lỗi thì từ chối; chặn mutation khác Origin và thao tác khóa khi chỉ đọc.
  Giới hạn dữ liệu đăng nhập/phiên; PUT có điều kiện/ETag chống ghi đè dữ liệu mới,
  và PUT bị hủy không làm rỗng file hiện có. Editor giới hạn dữ liệu tải/giải mã
  UTF-8 và xử lý hủy phản hồi bị treo.
* **DB và độ ổn định:** tạo DB với quyền `0600`, thư mục trạng thái mới `0700`,
  siết quyền sidecar SQLite và giữ đúng ngữ nghĩa URI/memory/read-only.
  Ràng buộc email/giới hạn reservation được thực thi trong transaction; đóng DB
  dừng tác vụ nền. Cache tách đúng host/ngôn ngữ/header và tránh lưu phản hồi
  riêng tư, có điều kiện, lỗi hoặc stream. Sửa thương lượng gzip/Vary và vòng đời
  worker pool khi submit/stop đồng thời.
* **Website và Console:** kiểm tra URL/cấu hình đầu vào, chặn symlink khi phục vụ
  static/download, giữ các trường cấu hình không được gửi trong partial update;
  xử lý phản hồi bất đồng bộ cũ, liên kết được escape, reset-password và trạng thái
  lỗi. Sửa tràn/chồng giao diện trên các viewport đã kiểm tra, bao gồm fileserver.
* **Phân phối và vận hành:** installer yêu cầu nguồn HTTPS, tải vào vùng tạm,
  đối chiếu SHA256 trước thay thế, kiểm tra đường dẫn/loại mục trong archive.
  Docker chạy UID/GID `1000`, lưu DB/secret trong `/data` được mount, dữ liệu riêng
  tư; monitoring chỉ bind loopback và Grafana yêu cầu mật khẩu khởi tạo đủ dài.

## Bằng chứng kiểm tra

| Hạng mục | Kết quả đã xác nhận |
|---|---|
| `scripts/quality.sh` | PASS khi chạy lại trên mã chốt 9.0.0, gồm kiểm tra version peer: gofmt, module verify, vet, toàn bộ Go test với race detector, gosec, govulncheck |
| gosec `v2.27.1` | 0 issue theo cấu hình hiện hành; vẫn loại trừ toàn cục **G104** như ghi chú bên dưới |
| govulncheck `v1.10.0` | `No vulnerabilities found` tại thời điểm quét 2026-12-01 |
| Regression cho quality gate | 7 test Python: lỗi formatter/Go/cài scanner/scanner được truyền thành lỗi gate |
| Installer | 20 test PASS; tổng cộng 27 test Python gồm installer và quality gate |
| JavaScript | Kiểm tra cú pháp các file được ship; 10 test regression frontend PASS |
| Website công khai | 160 trạng thái viewport/ngôn ngữ/chủ đề bằng browser tự động PASS |
| Console | 144 trạng thái và 9 workflow bằng browser tự động PASS |
| Fileserver | 80 trạng thái và 8 workflow bằng browser tự động PASS |
| Tương thích protocol 9 | PASS trên mã chốt: race test và vet cho `internal/tunnel`, `cmd/client`, `cmd/server`; từ chối peer thiếu version, 8.x hoặc khác major |
| E2E binary protocol 9 | PASS trong môi trường cô lập: TCP pinned-TLS 30 KiB byte-exact, UDP đã xác thực, HTTPS/HTTP body, reconnect, admin kick và graceful shutdown |
| Cross-compile protocol 9 | 11 target PASS với `CGO_ENABLED=0`: 6 client và 5 server; chỉ xác nhận biên dịch, chưa chạy trên từng hệ điều hành/thiết bị |
| Docker production protocol 9 | Build và strict smoke PASS: UID 1000, quyền dữ liệu, HTTPS/website/Console/health, giữ DB/JWT sau recreate; tài nguyên test đã dọn |

CI dùng cùng quality gate và phiên bản scanner được pin. Scanner thiếu, cài lỗi
hoặc chạy lỗi làm gate thất bại. CI kiểm tra JavaScript/Compose, build image và
chạy smoke qua `scripts/docker-smoke.sh`; script dùng dữ liệu tổng hợp, mạng
container cô lập, không publish port và tự dọn container/volume của lần chạy.
Build cuối dùng Go `1.26.11`; image local được kiểm tra có ID
`sha256:1d9e76ab5c20712712e45c45430d295096f158eae0009bcd7a9adcce6b839818`.
Cross-compile gồm client Windows amd64, Linux amd64/arm64, macOS amd64/arm64,
Android arm64; server Linux amd64/arm64, Windows amd64, macOS amd64/arm64.
E2E xác nhận Host routing HTTPS, phiên reconnect cũ không ngắt phiên đang chạy,
generation mới giữ public port, peer 8.x/thiếu version nhận lỗi yêu cầu 9.x,
admin kick đóng stream đã kết nối và shutdown checkpoint WAL hoàn tất; mọi tiến
trình test đã dừng. Đây là binary chạy thật với endpoint cục bộ, không phải chứng
nhận đường truyền hoặc hạ tầng Internet production.

## Triển khai production đã xác nhận

Sau khi các tab phát triển hoàn tất, bản `9.0.0-20261201-docsync` được triển khai
lên VPS `15.235.254.191` lúc **01:42 ngày 2026-12-01, Asia/Ho_Chi_Minh**
(`2026-11-30 18:42 UTC`). Systemd `proxvn` chạy binary mới tại
`/opt/proxvn/proxvn-server`; website và toàn bộ gói tải client/server được thay
cùng đợt. Tài liệu phát hành nằm tại `/opt/proxvn/documentation/`.

| Kiểm tra sau triển khai | Kết quả |
|---|---|
| Health và systemd | `version=9.0.0`, `status=ok`, service active, không tự restart trong lượt xác minh |
| Database | schema 5 → 7; không có nhóm email trùng trước migration; `PRAGMA quick_check=ok` trên DB hiện tại và bản sao lưu |
| Trạng thái được giữ | 1 tài khoản cùng thông tin đăng nhập/API key không đổi; control/wildcard certificate và key khớp bản sao lưu; environment và unit không đổi; JWT secret tiếp tục lấy từ environment đã giữ nguyên |
| Build và gói tải | Build mới đủ 6 client + 5 server; mọi SHA256 trên VPS khớp; manifest công khai và binary Linux amd64/web archive tải qua HTTPS khớp bản local |
| Website công khai | 38 URL trong sitemap trả thành công, đúng asset revision 9.0.0; HTTPS xác minh CA/hostname; Console có `noindex`; placeholder runtime đã được thay |
| Tài liệu và giao diện | EN/VI đủ 11 trang tài liệu mỗi ngôn ngữ; không thiếu liên kết nội bộ; ảnh mới chụp từ preview 9.0.0 chạy binary/API thật; browser smoke, 10 test JavaScript và 27 test Python PASS |
| HTTP production | Guest tunnel dùng client 9.0.0 và pin tích hợp: GET 48 byte, POST 257/8.192 byte, HTTP 200 và body khớp |
| TCP production | 3 kết nối echo 33/513/16.384 byte, nội dung khớp hoàn toàn |
| UDP production | Echo 33/257/1.024 byte, đều thành công ngay lần đầu |

Các tunnel, container và dịch vụ echo tạm của lượt smoke đã được dọn. Riêng lượt
smoke tunnel không dùng `--insecure`, không thay DNS/nginx/firewall, không bật
gửi SMTP hay quảng cáo để thực hiện phép thử.

Bản sao lưu trước chuyển bản nằm tại
`/var/backups/proxvn/9.0.0-20261201-docsync/`, quyền thư mục cha `0700`, gồm
`application/`, toàn bộ `data/` được copy khi service đã dừng và `config/`
(environment + systemd unit). Rollout có nhánh tự khôi phục ứng dụng và dữ liệu
nếu health/migration thất bại; nhánh này không bị kích hoạt. Đã kiểm tra tính
toàn vẹn của DB trong snapshot; chưa diễn tập khôi phục toàn bộ production.

## Xác minh SMTP bổ sung — 2026-12-01

Gmail SMTP đã được cấu hình trên VPS sau đợt triển khai. Kết nối
`smtp.gmail.com:587` dùng STARTTLS, xác minh CA/hostname và xác thực bằng mật khẩu
ứng dụng thành công trước khi cập nhật cấu hình. Sau khi restart, service
`proxvn` hoạt động, health trả `version=9.0.0`, `status=ok` và runtime đã nạp
cấu hình SMTP mới.

Đã gửi đúng một thư thử đến hộp thư của người vận hành qua chức năng thật
`POST /api/admin/mail/test`; ứng dụng báo thành công và Gmail SMTP chấp nhận
thư. Kết quả này xác nhận khả năng gửi từ VPS, chưa xác nhận thư xuất hiện trong
Inbox hay Spam. Chưa kiểm thử riêng các luồng xác minh email, đặt lại mật khẩu
hoặc thông báo bảo mật.

Giới hạn gửi được đặt ở 450 thư/ngày trong ứng dụng; đây không phải cam kết hạn
mức từ Gmail. Chính sách `require_email_verification=false` và các cấu hình
khác được giữ nguyên. Mật khẩu chỉ lưu trong `/etc/proxvn/proxvn.env`, ownership
`root:proxvn`, quyền `0640`; không đưa thông tin đăng nhập vào mã nguồn hoặc
tài liệu. Bản sao lưu cấu hình trước thay đổi nằm trong thư mục root-only
`/var/backups/proxvn/smtp-20261201T020754Z/`.

## Điều kiện nâng cấp

1. Sao lưu nhất quán DB, certificate và secret; giữ `JWT_SECRET` trong environment
   hoặc `jwt.secret` khi được server tạo. Phiên Console/API
   cũ phải đăng nhập lại; đổi mật khẩu thu hồi các phiên của tài khoản đó.
2. Kiểm tra email trùng sau `lower(trim(email))` trước migration 7. Migration dừng
   rõ ràng khi có xung đột, không tự gộp hoặc xóa tài khoản.
3. Nâng server và **mọi client TCP/HTTP/UDP** cùng nhánh protocol `9.x`, thay cả
   binary được cung cấp qua download. Không trộn binary cũ; đồng bộ giờ hai phía
   trong 30 giây để UDP có timestamp hợp lệ.
4. Với Docker cũ, kiểm tra dữ liệu có nằm trong `/app/data` chưa được mount hay
   không; dừng và sao lưu toàn bộ thư mục trước recreate container. Xác minh DB,
   WAL, certificate, secret và ownership trước khi chuyển sang bind mount `/data`.

Xem lệnh kiểm tra, sao lưu, migration và phục hồi trong [OPERATIONS.md](OPERATIONS.md).

## Giới hạn và phần cần xác minh tại staging

* **G104 vẫn là backlog:** quality gate còn loại trừ unchecked-error toàn cục;
  0 issue gosec không có nghĩa mọi lỗi trả về đều đã được xử lý. Các loại trừ khác
  cần annotation hẹp kèm lý do. Race detector và scanner chỉ bao phủ mã/đường chạy
  được kiểm tra; không chứng nhận không còn lỗi hoặc lỗ hổng.
* Browser chạy engine thật với viewport giả lập và API/network fixture cục bộ;
  chưa chứng nhận trên điện thoại vật lý, mọi phiên bản browser hay mạng di động.
  Các số trạng thái/workflow không thay thế kiểm thử end-to-end trên hạ tầng thật.
* Gmail SMTP đã được xác minh như phần bổ sung bên trên; các luồng email nghiệp
  vụ còn cần kiểm thử riêng. Chưa xác nhận phê duyệt quảng cáo, kết quả gửi
  IndexNow hay thứ hạng tìm kiếm. HTTPS và tunnel công khai đã được smoke như
  phần triển khai; không thực hiện audit cấu hình tài khoản Cloudflare/DNS.
  Quảng cáo cần cấu hình staging riêng để xác minh.
* Chưa có chứng nhận tải duy trì/soak test hoặc giới hạn dung lượng production.
  Cần đo tải theo kiểu tunnel, concurrency, băng thông và tài nguyên máy đích.
* SHA256 manifest và binary đến từ **cùng nguồn HTTPS**, chưa có chữ ký độc lập
  hoặc chuỗi provenance. Checksum phát hiện sai lệch/hỏng dữ liệu nhưng không
  bảo vệ khi nguồn phân phối bị chiếm và cả manifest lẫn binary bị thay cùng lúc.

Khi đóng gói nguồn phát hành khác với working tree được kiểm tra, chạy lại các
gate tương ứng. Trước đợt triển khai tiếp theo, thử restore backup và các luồng
HTTPS/đăng nhập/reconnect/tải file trên staging.

## Bổ sung hướng dẫn và blog song ngữ — 2026-12-01

Đã thay hướng dẫn tự host ngắn bằng tài liệu vận hành đầy đủ, thêm sổ tay
client và hai bài thực hành riêng. Cả bốn nội dung có bản EN/VI tương ứng:
`/docs/client`, `/docs/self-host`, `/blog/run-client`,
`/blog/self-host-server`; bản tiếng Việt dùng tiền tố `/vi`.
README hai ngôn ngữ, mục lục tài liệu, trang blog và các liên kết liên quan
đã đồng bộ với những trang này.

Các ví dụ được đối chiếu với mã nguồn 9.0.0: cài và xác minh SHA-256,
HTTP/TCP/UDP/chia sẻ thư mục, tài khoản và thứ tự chọn cấu hình, Linux
user-systemd, Windows Task Scheduler, server Ubuntu/systemd hoặc Docker,
DNS/TLS, pin chứng chỉ điều khiển, SMTP, sao lưu, phục hồi và nâng cấp.
Lệnh thử server riêng xóa token kế thừa và bật lại xác minh TLS; phục hồi
dừng ngay khi tiền kiểm archive thất bại. Nút sao chép giữ nguyên chú thích
và nội dung nhiều dòng, có nhãn EN/VI và khoảng trống riêng phía trên mã.

Kiểm tra cho đợt cập nhật nội dung này:

* 7 bài kiểm tra sinh site/liên kết/metadata/flag CLI đạt; liên kết nội bộ
  và fragment trên toàn bộ trang được sinh đều có đích hợp lệ.
* 20 bài kiểm tra installer và 10 bài hồi quy JavaScript đạt; Python
  compile và JavaScript syntax check đạt.
* 66 ca trình duyệt Chromium đạt, không có lỗi JavaScript/console hoặc
  request fixture chưa xử lý. Bao gồm tám trang hướng dẫn EN/VI ở viewport
  375/1440, mục lục, chuyển ngôn ngữ qua lại, sao chép nguyên lệnh và
  fallback clipboard. Ca Console tiếng Anh được cô lập khỏi ngôn ngữ lưu
  bởi ca chuyển bài Việt–Anh.
* Các khối lệnh shell và PowerShell được kiểm tra cú pháp; ba ca phục hồi
  giả lập archive thiếu, hỏng hoặc thiếu thành phần đều thoát trước thao tác
  dừng/di chuyển hệ thống. Đây không phải xác nhận đã thực thi mọi quy trình
  trên máy Windows/macOS/Termux thật hoặc thử phục hồi production.

Đã cập nhật tĩnh trên `ubuntu@15.235.254.191`, không khởi động lại dịch vụ.
Sau cập nhật, `proxvn` vẫn active, health `status=ok`, `version=9.0.0`,
PID giữ nguyên `193543`, `NRestarts=0`. Checksum trước/sau xác nhận binary,
environment SMTP, chứng chỉ điều khiển, Console và client Linux amd64
không bị thay đổi. 53 file của gói cập nhật được kiểm tra checksum tại đích.

Kiểm tra qua HTTPS công khai đạt **44 trang** và **44 URL sitemap**, gồm tám
trang hướng dẫn EN/VI; canonical, liên kết ngôn ngữ và các placeholder runtime
đều đúng. CSS, JavaScript sau thay placeholder và hai file tải web/manifest
khớp nội dung đóng gói. Gói `bin/server/proxvn-web.tar.gz` đã được tạo lại để
cài server mới cũng nhận tài liệu này; SHA-256:
`a6b2b9479c8810d033d034ab1bf095e4fbb3a9db41ac7917e5e93c611a1541ee`.
Không build hoặc triển khai lại binary trong đợt cập nhật tài liệu này.

Bản sao lưu frontend, tài liệu triển khai, gói web và manifest trước cập nhật
được giữ root-only tại
`/var/backups/proxvn/site-guides-20261201T045504Z/`; archive đã kiểm tra đọc
được. Các giới hạn kiểm thử và yêu cầu staging trong báo cáo bên trên vẫn áp dụng.

## Triển khai 9.1.0 — SSH gateway và tự discovery — 2026-12-01

Bản `9.1.0` (cùng giao thức 9.x) được triển khai lên `ubuntu@15.235.254.191`
lúc **15:14 ngày 2026-12-01, Asia/Ho_Chi_Minh** (`08:14 UTC`). Thay binary
server, website, gói tải client/server cùng manifest cập nhật `releases/9.1.0`
và `stable.json`, tài liệu tại `/opt/proxvn/documentation/`. Bổ sung khối
`SSH_*` vào `/etc/proxvn/proxvn.env` (mỗi comment một dòng riêng): SSH dùng
chung cổng 443, cho phép ẩn danh với giới hạn mặc định. Dịch vụ gián đoạn
khoảng 1 giây.

Trước triển khai: `bash scripts/quality.sh` đạt (gofmt, vet, race test,
gosec 0 vấn đề, govulncheck không có lỗ hổng); toàn bộ test Go, 67 test Python,
4 bộ test JavaScript đạt.

| Kiểm tra sau triển khai | Kết quả |
|---|---|
| Health và systemd | `version=9.1.0`, `status=ok`, PID 208441, `NRestarts=0`, không có panic/fatal trong log |
| Database | migration 8 và 9 chạy thành công khi khởi động |
| SSH gateway | Khóa host mới `SHA256:VwvGwTliVCJKAGeD/cWpLD5V5V1C5tqxevAoMh6e8GU`; `ssh-keyscan -p 443`, `/docs/ssh` và known_hosts của ssh trùng nhau |
| Website | `/`, `/vi/`, `/docs/ssh`, `/vi/docs/ssh`, `/docs/self-host`, `/console/` trả 200; sitemap 48 URL gồm hai trang SSH; trang SSH điền đúng `-p 443`, host và dấu vân tay |
| Discovery / cập nhật | `/api/public/connection` trả pin hiện tại; `/bin/releases/stable.json` là 9.1.0 với 12 asset; client 9.1.0 báo `is current` |
| SSH HTTP ẩn danh qua Internet (qua Cloudflare) | Banner tiếng Việt; GET 200, POST 201; trình duyệt nhận trang cảnh báo; response có `X-Robots-Tag: noindex`; inspector `-L4300` và log trực tiếp ghi đủ request |
| SSH TCP ẩn danh | Echo 33 B / 4 KB / 64 KB khớp |
| Bảo vệ | `-L` tới `127.0.0.1:8881` bị từ chối; `tls@` ẩn danh bị từ chối |
| Client 9.1.0, `--server tunnel.proxvn.io.vn:8882` | Tự lấy pin xác thực từ `https://proxvn.io.vn/api/public/connection`, ghi vào `known_servers.json`, tunnel HTTP 200 |
| Client mặc định (hồi quy) | TCP echo 33 B / 16 KB khớp; UDP echo 33 B / 1 KB thành công ngay lần đầu |

Bản sao lưu trước chuyển bản: `/var/backups/proxvn/9.1.0-20261201T081421Z/`
(quyền 0700) gồm `application/`, `config/` (env + unit) và `data/` chép khi
dịch vụ đã dừng. Script triển khai kiểm checksum trước khi dừng dịch vụ và tự
khôi phục ứng dụng, cấu hình, dữ liệu nếu health không đạt; nhánh này không bị
kích hoạt. Thư mục tạm đã xóa; tunnel và dịch vụ echo thử nghiệm đã dọn.

Lưu ý: bản phát hành được build từ working tree có cả thay đổi chưa commit của
các phiên làm việc song song (blog, email, cập nhật); toàn bộ test nói trên
chạy trên đúng working tree đó. Muốn tắt SSH ẩn danh: đặt
`SSH_ANONYMOUS=false` rồi `systemctl restart proxvn`; muốn gỡ SSH khỏi cổng
443: `SSH_ON_HTTPS=false`. Rollback toàn bộ: dừng dịch vụ, chép lại ba thư mục
trong bản sao lưu, khởi động.

## Triển khai 9.1.1 — Console — 2026-12-01

Bản `9.1.1` được triển khai lúc **15:36 ngày 2026-12-01, Asia/Ho_Chi_Minh**
(`08:36 UTC`) bằng cùng quy trình (kiểm checksum, sao lưu, dừng, thay, khởi động,
health, tự khôi phục). Gián đoạn khoảng 1 giây; không đổi cấu hình môi trường.
Sao lưu: `/var/backups/proxvn/9.1.1-20261201T083647Z/`.

Nội dung: sửa lỗi trang Tài khoản không hiển thị lại tên/ảnh đại diện (hàm
`loadProfile` cũ bị hoisting ghi đè; CSP chặn ảnh `blob:`), tách Tài khoản
thành 4 trang con, trang Tổng quan cho người dùng, trang Hoạt động và
`/api/admin/events` cho admin, các panel mới ở trang Hệ thống, bộ lọc nguồn và
sắp xếp ở Tất cả tunnel, hiệu ứng và cải thiện độ ổn định.

| Kiểm tra | Kết quả |
|---|---|
| Trước triển khai | 14 package Go, 67 test Python, 4 bộ test JavaScript đạt; kiểm thử Chrome headless với tài khoản thường và admin trên server local: lưu tên + ảnh, tải lại trang, 4 trang con, xuất dữ liệu, Tổng quan, Hoạt động, Hệ thống, không có lỗi JavaScript/HTTP |
| Health | `version=9.1.1`, PID 209503, `NRestarts=0` |
| Console công khai | `console.js?v=9.1.1-…` chứa các view mới, chỉ còn một `loadProfile`; CSP `img-src 'self' data: blob:` |
| API | `/api/admin/events` trả 401 khi chưa đăng nhập; `stable.json` = 9.1.1 (giữ 9.1.0) |
| Hồi quy SSH | Tunnel HTTP ẩn danh qua `ssh -p 443` trả 200 |

Chưa thao tác Console bằng tài khoản trên production để tránh tạo dữ liệu thử
trong database thật; luồng giao diện đã được kiểm thử trên server local cùng
binary.
