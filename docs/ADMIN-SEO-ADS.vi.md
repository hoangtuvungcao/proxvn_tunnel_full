# Vận hành admin, SEO và quảng cáo ProxVN

## Phạm vi kiểm tra

Mã nguồn đã được bổ sung kiểm tra dữ liệu cấu hình, bảo vệ quyền quản trị,
chẩn đoán kỹ thuật SEO/quảng cáo và bộ nhận diện mới. Kiểm thử trên máy phát
triển không xác nhận website production đã được Google duyệt, đã lập chỉ mục
hay đã phát sinh doanh thu. Những trạng thái đó phải kiểm tra bằng tài khoản
quản trị tương ứng.

## Trang quản trị

Đăng nhập tại `/console/` bằng tài khoản có quyền `admin`. Mục
`/console/#/site` tập trung cấu hình quảng cáo, Analytics, xác minh công cụ
tìm kiếm, thông báo, tài trợ, liên hệ và giới hạn dịch vụ.

- Bảng trạng thái phân biệt cấu hình kỹ thuật với yêu cầu kiểm tra bên ngoài.
- Những thay đổi chưa lưu được đánh dấu; không gửi trùng yêu cầu lưu.
- Danh sách người dùng hỗ trợ tìm kiếm, lọc quyền và phân trang.
- Thay đổi quyền, cấp lại API key và xóa tài khoản cần xác nhận.
- Không thể xóa hoặc hạ quyền quản trị viên cuối cùng. Phiên đăng nhập được
  đối chiếu với tài khoản trong cơ sở dữ liệu.
- `GET /api/admin/site-readiness` yêu cầu quyền admin và chỉ trả về chẩn đoán
  tại máy chủ; endpoint này không gọi Google và không xác nhận xét duyệt.

## Thêm, sửa và xóa bài viết

Mở `/console/#/posts` bằng tài khoản admin để quản lý blog. Bài viết được lưu
trong SQLite; thay đổi nội dung không cần chạy `scripts/build-site.py`, build
lại giao diện hay khởi động lại server.

1. Tạo bài mới và điền tiêu đề, slug, ngôn ngữ `en` hoặc `vi`, mô tả ngắn,
   tác giả và nội dung. Trình soạn thảo hỗ trợ Markdown; bài HTML cũ vẫn có
   thể được sửa ở chế độ HTML. Hai ngôn ngữ là các bài riêng, không tự dịch.
2. Lưu nháp khi chưa muốn công khai. Dùng xem trước để kiểm tra nội dung và
   liên kết, rồi xuất bản khi đã sẵn sàng. Sau khi sửa bài đang công khai,
   lưu để cập nhật phiên bản người đọc nhìn thấy.
3. Bỏ xuất bản để đưa bài về nháp khi cần giữ lại nội dung nhưng ngừng công
   khai. Xóa bài khi muốn loại bỏ nội dung; sao lưu cơ sở dữ liệu trước khi
   thực hiện nếu cần khả năng khôi phục.
4. Kiểm tra slug trước khi xuất bản. Đổi slug cũng đổi URL và URL cũ trả về
   404; hệ thống không tự tạo chuyển hướng. Slug của bài đã xóa được giữ chỗ,
   không thể dùng lại để tạo bài mới.

Khi khởi động lần đầu có đủ tệp frontend, server nhập một lần 8 bài HTML
mẫu hiện có vào SQLite. Dữ liệu này chỉ là nội dung khởi tạo: build lại hoặc
nâng cấp không ghi đè bài đã sửa và không làm bài đã xóa xuất hiện lại.
Sao lưu và khôi phục cùng tệp SQLite đang dùng để giữ cả bài viết, trạng thái
nháp/xuất bản và thông tin quản trị. Các trang tài liệu đóng gói trong repo
vẫn được tạo lúc build bằng `scripts/build-site.py`; trình quản lý bài viết
không thay thế quy trình cập nhật các trang tài liệu đó.

## Nội dung cho người đọc, RSS và công cụ AI

Người đọc dùng các trang HTML công khai: blog tiếng Anh tại `/blog` và tiếng
Việt tại `/vi/blog`. Các đầu ra sau phục vụ ứng dụng đọc tin và công cụ thu
thập nội dung:

- RSS tiếng Anh: `/rss.xml` (bí danh `/feed.xml`); RSS tiếng Việt:
  `/vi/rss.xml` (bí danh `/vi/feed.xml`).
- `/sitemap.xml` tự cập nhật danh sách bài đã xuất bản từ SQLite. Bài nháp,
  bài đã bỏ xuất bản và bài đã xóa không được đưa vào sitemap hay RSS.
- `/robots.txt` cung cấp chỉ dẫn thu thập và đường dẫn sitemap.
- `/llms.txt` hướng dẫn tới các nội dung hữu ích; bản Markdown có tại
  `/docs/client.md`, `/blog/<slug>.md` và `/vi/blog/<slug>.md`. Bản Markdown
  của bài viết cũng chỉ được công khai khi bài đã xuất bản và dẫn về trang
  HTML canonical tương ứng.

Khi lưu, xuất bản, bỏ xuất bản hoặc xóa bài, các trang blog, RSS, sitemap và
bản Markdown liên quan phản ánh trạng thái trong cơ sở dữ liệu. `/llms.txt`
và các bản Markdown là tiện ích bổ sung giúp công cụ đọc nội dung thuận
tiện hơn; chúng không bảo đảm AI sẽ trích dẫn, dùng để huấn luyện hoặc lập
chỉ mục website. Vẫn cần nội dung HTML rõ ràng, tiêu đề/mô tả phù hợp và liên
kết nội bộ cho người đọc.

## SEO sau khi triển khai

1. Đặt `SITE_DOMAIN` thành tên miền công khai thực tế; kiểm tra chứng chỉ HTTPS
   và chuyển hướng HTTP. Không đưa địa chỉ localhost vào canonical.
2. Kiểm tra `/robots.txt`, `/sitemap.xml`, canonical và các liên kết ngôn ngữ
   trên cả trang tiếng Anh và `/vi/`. Sitemap chỉ công bố trang đang tồn tại;
   Console và trang lỗi không được lập chỉ mục.
3. Điền mã xác minh Google Search Console/Bing trong admin, lưu rồi kiểm tra
   thẻ trong HTML phản hồi của trang công khai. Chỉ nhập giá trị token,
   không dán nguyên thẻ `<meta>`.
4. Thêm property phù hợp trong Search Console, xác minh quyền sở hữu rồi gửi
   `/sitemap.xml`. Dùng URL Inspection để kiểm tra trang chủ, tài liệu và bài
   viết. Có sitemap hoặc gửi IndexNow không bảo đảm sẽ được lập chỉ mục.
5. Kiểm tra ảnh chia sẻ mới `/assets/img/og.png` và biểu tượng trình duyệt sau
   khi xóa cache CDN khi phát hành.

## Keyword map và kiểm tra trước khi phát hành

`config/seo-keywords.json` ánh xạ một ý định tìm kiếm chính và các cụm hỗ trợ
cho từng trang EN/VI. Đây là giả thuyết biên tập dựa trên tính năng thật của
ProxVN, không phải dữ liệu volume/ranking. Google không dùng thẻ `meta
keywords` để xếp hạng; hãy viết nội dung hữu ích cho đúng ý định tìm kiếm,
không lặp cụm từ máy móc hoặc tạo nhiều trang gần như giống nhau.

Các cụm trọng tâm hiện tại gồm: đưa localhost ra Internet; cài và dùng client;
test webhook trên localhost; tunnel bằng SSH; mở server game tương thích không
cần mở port; chia sẻ thư mục qua link/WebDAV; tự host server trên VPS; và so
sánh ProxVN với ngrok. Mỗi trang có một mục đích riêng. Dùng báo cáo hiệu suất
trong Search Console để thay giả thuyết bằng truy vấn thật, rồi cập nhật tiêu
đề, đoạn mở đầu, tiêu đề phụ và liên kết nội bộ phù hợp.

Chạy kiểm tra tĩnh sau khi sinh lại site:

```sh
python3 scripts/build-site.py
python3 scripts/seo-audit.py
```

Công cụ chỉ đọc HTML dưới `src/frontend` và file keyword map; không gửi lượt
truy cập, không gọi URL, không dùng proxy và không xác nhận site đã được Google
lập chỉ mục. `PASS` chỉ cho biết kiểm tra biên tập/cấu trúc cơ bản; hãy kiểm
tra domain thật, sitemap và trạng thái lập chỉ mục theo phần “SEO sau khi triển
khai” ở trên.

Các URL `.html` và URL thư mục không chuẩn chuyển hướng 301 về URL chuẩn.
Các route SEO hỗ trợ cả GET và HEAD. Nội dung tải xuống và tệp tĩnh không
được phép đi ra ngoài thư mục cung cấp bằng liên kết tượng trưng.

## Thiết lập kiếm tiền bằng AdSense

1. Thêm website vào tài khoản AdSense của chủ website và hoàn tất quy trình
   xác minh/xét duyệt của Google.
2. Nhập publisher ID thật có dạng `ca-pub-` và 16 chữ số. Dạng `pub-` sẽ được
   chuẩn hóa khi lưu. Không dùng ID ví dụ để triển khai production.
3. Tạo ad unit trong AdSense và điền slot dạng số cho vị trí cần dùng:
   `home_mid`, `docs_bottom`, `docs_side`. Chỉ vị trí có mặt trên trang mới
   được yêu cầu hiển thị; điền slot không tự tạo thêm vị trí trên giao diện.
4. Bật quảng cáo và lưu. Mở `/ads.txt` ở tên miền gốc; dòng Google dùng
   `pub-…`, không phải `ca-pub-…`. Trường ads.txt bổ sung chỉ dùng cho bản ghi
   nhà bán hợp lệ; không dán JavaScript hoặc mã nhúng quảng cáo vào đó.
5. Điền email liên hệ/báo lạm dụng thực tế và rà soát nội dung `/privacy`,
   `/terms`, `/about` để khớp hoạt động thực tế của đơn vị vận hành.
6. Nếu phục vụ quảng cáo cá nhân hóa cho người dùng tại EEA, Anh hoặc Thụy
   Sĩ, cấu hình CMP được Google chứng nhận, chẳng hạn thông qua AdSense
   **Privacy & messaging**, rồi kiểm tra luồng đồng ý/từ chối. Cảnh báo trong
   admin và chính sách riêng tư không thay thế CMP. Mã nguồn không triển khai
   một CMP được chứng nhận và không mặc định coi người dùng đã đồng ý.
7. Kiểm tra mục Sites, Policy center, trạng thái ads.txt và báo cáo phân phát
   quảng cáo trong AdSense. Không tự bấm quảng cáo hoặc yêu cầu người dùng
   bấm để thử doanh thu.

Trình duyệt chỉ tải script quảng cáo khi có slot hợp lệ gần vùng nhìn thấy,
dùng chung một script cho các vị trí. Máy chủ giữ chỗ cho slot ngay trong
HTML ban đầu; slot không có quảng cáo hoặc lỗi tải được ẩn nhưng giữ nguyên
kích thước để không đẩy nội dung khi người dùng đang đọc. Trang không có slot
không phát sinh tải script từ bộ nạp này. Quảng cáo và Analytics không được
nhúng trong Console hoặc lưu lượng tunnel. Trình duyệt bật Do Not Track hoặc
Global Privacy Control không tải hai bộ mã này. Đây là lựa chọn bảo vệ riêng
tư của ứng dụng, không thay thế CMP hay việc kiểm tra yêu cầu áp dụng cho
đơn vị vận hành.

HTML công khai chứa một bản cấu hình giới hạn đã mã hóa JSON an toàn, chỉ
gồm các trường mà API công khai đang cung cấp, để tránh thêm một lượt gọi
mạng trước khi hiển thị cấu hình. Các script/cài đặt chứa host hoặc cert pin
động phải kiểm tra lại cache; việc đổi VPS không bị kẹt bởi cache `immutable`
của URL script cũ.

## Đo hiệu quả trước khi tăng số quảng cáo

1. Cấu hình GA4 bằng ID thật rồi kiểm tra Realtime/DebugView với trình duyệt
   thử nghiệm phù hợp. Không dùng dữ liệu phát triển làm số liệu kinh doanh.
   Mã ứng dụng loại bỏ query/hash khỏi URL trang gửi lên Analytics, chỉ giữ
   origin của referrer, tắt Google signals và tín hiệu cá nhân hóa quảng cáo.
   Nên rà soát cấu hình Enhanced measurement/Google tags trong tài khoản để
   tránh bật thêm bộ thu thập ngoài ý muốn.
2. Các link quan trọng có thể gắn `data-analytics-event="install_click"` và
   `data-analytics-value="windows"`. Giá trị phải là nhãn cố định ngắn; không
   điền email, API key, mật khẩu, URL hay nội dung người dùng. Chỉ đánh dấu
   chuyển đổi phù hợp với hành vi thật, không coi lượt mở trang là doanh thu.
3. Dùng báo cáo AdSense để so sánh doanh thu thực tế, page RPM, tỷ lệ khớp
   quảng cáo và Active View theo trang/vị trí/thiết bị. Dùng Analytics để so
   sánh lượt đọc hướng dẫn, lượt cài đặt và tỷ lệ thoát của cùng phân khúc.
4. Thay đổi một vị trí trong mỗi đợt thử nghiệm, ghi lại thời điểm và so sánh
   các khoảng thời gian đủ dữ liệu. Nếu nội dung khó đọc hơn, quảng cáo gần
   nút điều hướng hoặc tốc độ giảm, giảm mật độ thay vì thêm slot.
5. Kiểm tra Core Web Vitals từ dữ liệu thực tế và kiểm thử điện thoại băng
   thông thấp. Bộ kiểm thử cục bộ chỉ xác minh hành vi kỹ thuật; không thay
   thế dữ liệu Search Console/AdSense ngoài production.

Không có cam kết về mức thu nhập, tỷ lệ lấp đầy hoặc thời gian xét duyệt.

Tài liệu chính thức để đối chiếu khi vận hành:

- [Hướng dẫn ads.txt của Google](https://support.google.com/adsense/answer/7532444?hl=vi)
- [Yêu cầu CMP của Google](https://support.google.com/adsense/answer/13554116?hl=vi)
- [Canonical và URL trùng lặp](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)
- [Hướng dẫn sitemap](https://developers.google.com/search/docs/crawling-indexing/sitemaps/overview)

## Logo và phát hành

Logo mới dùng chữ **P** hình học đơn sắc trên nền tối. Tài nguyên web, Console,
favicon, file server, icon ứng dụng và ảnh chia sẻ dùng cùng bộ nhận diện. Xem
[hướng dẫn thương hiệu](brand.md) và ảnh [kiểm tra kích thước nhỏ](brand-preview.png).

```sh
python3 scripts/build-brand.py  # cần CairoSVG và Pillow
python3 scripts/build-site.py
node --test scripts/frontend-regression.test.js
python3 scripts/browser-smoke.py  # cần Playwright và trình duyệt tương thích
cd src/backend
go test -race ./...
go vet ./...
```

Khi triển khai, phát hành cả binary server và thư mục `src/frontend` đã tạo
lại; chỉ thay binary sẽ không cập nhật giao diện và nhận diện. Sao lưu dữ liệu,
thử trên staging và kiểm tra lại tài khoản admin, gửi mail, tunnel đang hoạt
động, layout điện thoại và cache CDN trước khi chuyển bản mới sang production.
