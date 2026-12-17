/* ProxVN Console — single-page app for CLI users and administrators.
   No dependencies, CSP-friendly (no inline handlers), EN/VI. */
(function () {
  "use strict";

  // ------------------------------------------------------------------ i18n
  var DICT = {
    en: {
      signin: "Sign in", signup: "Create account", username: "Username", email: "Email", password: "Password",
      signin_sub: "Manage your tunnels, reserved names and API key.", signup_sub: "Free. Reserve subdomains and manage your tunnels.",
      profile_identity: "Personal profile", display_name: "Display name", display_name_hint: "Shown in your Console; your username stays fixed for sign-in.", save_profile: "Save display name", avatar: "Profile picture", avatar_hint: "Optional JPEG or PNG, up to 2 MiB. The image is stored privately with your account.", choose_avatar: "Choose image", upload_avatar: "Upload picture", remove_avatar: "Remove picture", avatar_invalid: "Choose a JPEG or PNG image no larger than 2 MiB.", avatar_saved: "Profile picture updated", avatar_removed: "Profile picture removed", preferences: "Preferences", language_preference: "Language", marketing_opt_in: "Email me occasional product updates", private_data: "Private account data", private_data_hint: "Your email, profile picture and settings are private to your signed-in account. We do not ask for your birth date, phone, address or identity document.", profile_error: "The profile could not be updated.", profile_export: "Download my data", profile_export_hint: "Get a copy of your account profile and settings. Passwords and API keys are excluded.", email_change: "Change email address", current_email: "Current email", pending_email: "Awaiting confirmation", pending_email_hint: "Your current email remains active until you confirm the link sent to the new inbox.", new_email: "New email address", current_password: "Current password", request_email_change: "Send confirmation link", cancel_email_change: "Cancel email change", email_change_sent: "Confirmation link requested. Your current email stays active until the new address is verified.", email_change_canceled: "Pending email change canceled", password_required: "Enter your current password.", export_ready: "Your account data is ready to download.", name_required: "Enter a display name, or clear the field to use your username.", upload_in_progress: "Uploading…", save_profile_prefs: "Save preferences", preference_saved: "Preferences saved", profile_name_saved: "Display name updated", profile_delete_support: "Need to close your account? Contact support so we can verify ownership and safely release account-linked resources.", contact_support: "Contact support",
      no_account: "No account yet?", have_account: "Already have an account?", reg_closed: "Registration is currently closed.",
      forgot_password: "Forgot password?", forgot_title: "Reset your password", forgot_sub: "Enter your account email and we’ll send a one-time reset link.", send_reset: "Send reset link", forgot_sent: "If an account matches, a reset link has been sent. Check your inbox.", auth_enter_login: "Enter your username or email first.",
      login_id: "Username or email", resend_verification: "Resend verification email", resend_sent: "Request received. If this account needs verification and mail delivery is available, check its inbox and spam folder. Wait 60 seconds before trying again.", verification_required: "Account created. Check this email address and open the verification link before signing in:", email_not_verified: "This email is not verified yet. Open the link in your inbox or request another email below.",
      email_status: "Email verification", email_verified: "Verified", email_unverified: "Not verified", verification_optional: "You can currently use your account without verifying. Verify your email to receive security alerts.", verification_limits: "Verify your email to use your account key, linked connections and reserved names. Your profile and account recovery remain available. Guest connections follow the service’s separate policy.", verification_unavailable: "Verification emails are unavailable right now. Contact the service administrator. You can still refresh the status after opening an existing link.", verification_help: "Already registered but missing the email? Enter your username or email above, then request another message.", verification_refresh: "I verified my email — refresh", resend_wait: "Try again in {seconds}s", account_created: "Account created", verification_synced: "Verification status refreshed.",
      verify_title: "Verify your email", verify_wait: "Checking your verification link…", verify_ok: "Your email is verified. You can sign in now.", verify_changed: "Your email address has been updated.", verify_failed: "This verification link is invalid or has expired. Request a new one from the sign-in page.",
      reset_title: "Choose a new password", reset_sub: "The reset link can only be used once and expires after 30 minutes.", confirm_password: "Confirm new password", reset_password: "Set new password", reset_ok: "Your password has been changed. You can sign in with it now.", reset_mismatch: "The passwords do not match.", reset_failed: "This reset link is invalid or has expired. Request a new one and try again.", auth_back_signin: "Back to sign in", auth_back_site: "Back to website",
      back_site: "Back to website", logout: "Sign out",
      g_me: "My workspace", g_admin: "Administration",
      nav_tunnels: "My tunnels", nav_subdomains: "Subdomains", nav_account: "Account & API key",
      nav_system: "System overview", nav_all: "All tunnels", nav_users: "Users", nav_security: "Security & ports", nav_site: "Ads, SEO & policy", nav_connection: "Connection & certificates", nav_posts: "Posts",
      posts_sub: "Write, edit and publish articles. Published posts appear on the blog, RSS, sitemap and AI reading index.", post_new: "New post", post_edit: "Edit post", post_title: "Title", post_slug: "URL slug", post_slug_hint: "Lowercase letters, numbers and hyphens. Changing this changes the public URL.", post_description: "Summary", post_description_hint: "A short, useful description for readers, search results and RSS (up to 320 characters).", post_language: "Language", post_author: "Author", post_author_hint: "Leave empty to use ProxVN.", post_content: "Article content", post_format: "Content format", post_markdown_hint: "Write Markdown: headings, lists, links and code blocks. Preview before publishing.", post_html_hint: "This article uses HTML. Edit its HTML source; unsafe markup is removed when displayed. Changing format does not convert the content.", post_draft: "Draft", post_published: "Published", post_all_status: "All statuses", post_all_languages: "All languages", post_filter: "Filter posts", post_search: "Search titles or URLs", post_none: "No posts yet", post_none_hint: "Create a draft, review the preview, then publish it.", post_no_matches: "Try another search or clear the filters.", post_count: "posts", post_updated: "Updated", post_preview: "Preview", post_preview_hint: "Preview uses your current edits. Drafts are visible only to administrators.", post_preview_loading: "Preparing preview…", post_preview_stale: "The article has changed. Refresh the preview to see your latest edits.", post_save_draft: "Save draft", post_publish: "Publish", post_update: "Update article", post_unpublish: "Unpublish", post_unpublish_q: "Unpublish this article?", post_unpublish_d: "The article is saved as a private draft and removed from the public blog and feeds.", post_view: "View article", post_back: "Back to posts", post_delete_q: "Delete this article?", post_delete_d: "The article and its draft are permanently removed. Its public URL will no longer be available.", post_deleted: "Article deleted", post_saved: "Article saved", post_error_title: "Check the article", post_required: "Fill in this field.", post_title_invalid: "Use a title of no more than 180 characters.", post_description_invalid: "Use a summary of no more than 320 characters.", post_slug_invalid: "Use lowercase letters and numbers separated by single hyphens, up to 120 characters.", post_author_invalid: "Use an author name of no more than 120 characters.", post_content_invalid: "Keep the article content within 256 KiB of UTF-8 text.", post_format_invalid: "Choose Markdown or HTML.", post_language_invalid: "Choose English or Vietnamese.", post_status_invalid: "Choose draft or published.", post_unsaved_q: "Discard unsaved article changes?", post_unsaved_d: "Your latest edits have not been saved. Save the article before leaving to keep them.", post_discard: "Discard changes", post_public_hint: "Only published articles are included in these public resources.", post_status_draft: "Private draft — readers and crawlers cannot access it.", post_status_published: "Published — available to readers and crawlers.",
      connection_sub: "Publish connection settings centrally so supported clients can follow a server migration.", connection_endpoint: "Tunnel endpoint", connection_host: "Tunnel host", connection_port: "Tunnel port", connection_public_host: "Public host", connection_host_hint: "Enter a DNS name or IP address, without a protocol, port or path.", connection_public_hint: "Host advertised for public TCP and UDP addresses.", connection_certificates: "Certificate trust", connection_current_pin: "Current certificate pin", connection_next_pin: "Next certificate pin", connection_current_hint: "SHA-256 fingerprint: 64 hexadecimal characters. Leave empty to use the installed certificate.", connection_next_hint: "Optional. Add the new server’s fingerprint before moving clients, then promote it after the migration.", connection_installed_pin: "Installed certificate fingerprint", connection_discovery: "Client discovery", connection_discovery_ready: "HTTPS discovery available", connection_discovery_unavailable: "HTTPS discovery needs configuration", connection_discovery_hint: "Keep this website’s HTTPS domain and DNS stable. Supported clients retrieve the endpoint and certificate fingerprints from this address.", connection_no_pin: "No installed fingerprint detected", connection_migration: "Move to another VPS", connection_step_1: "Prepare the new server and its certificate. Keep the website’s HTTPS discovery address available.", connection_step_2: "Publish the new certificate fingerprint as the next pin before switching the tunnel host.", connection_step_3: "Move DNS or update the tunnel endpoint here. Check client reconnection, then promote the new pin and remove the old one.", connection_legacy: "Older client binaries need one update to support discovery. Clients started with an explicit server keep using that server.", connection_validate_host: "Enter a valid DNS name or IP address without a protocol, port or path.", connection_validate_port: "Enter a whole port number from 1 to 65535.", connection_validate_pin: "Use exactly 64 hexadecimal characters, or leave this field empty.", connection_validate_duplicate_pin: "The next certificate pin must differ from the current pin.", connection_error_title: "Check these connection settings", connection_saved: "Connection settings saved", menu: "Open navigation", navigation_close: "Close navigation", switch_theme: "Switch light or dark theme", connection_save_hint: "Changes affect newly established connections. Existing connections keep running.",
      my_tunnels_sub: "Tunnels started with your API key. Updates every few seconds.",
      none_tunnels: "No active tunnels", none_tunnels_hint: "Log in from your terminal, then start a tunnel:",
      public: "Public address", target: "Forwarding to", proto: "Protocol", traffic: "Traffic", conns: "Conns", since: "Online", client: "Client", owner: "Owner", ip: "IP", actions: "",
      anon_ssh: "anonymous", expires_in: "expires in", ssh_off: "off", ssh_anon: "SSH anonymous", ssh_anon_off: "disabled (API key only)", ssh_warning: "warning page", stop: "Stop", kick: "Disconnect", block: "Block IP", copy: "Copy", copied: "Copied", save: "Save changes", saved: "Saved", cancel: "Cancel", confirm: "Confirm", del: "Delete", create: "Create", refresh: "Refresh", search: "Search…",
      limits: "Limits", limit_tunnels: "Concurrent tunnels", limit_subs: "Reserved subdomains",
      subs_sub: "Reserved names can only be used by your account.", reserve: "Reserve", sub_ph: "e.g. myshop", none_subs: "No reserved subdomains yet",
      usage: "Usage",
      apikey: "API key", apikey_sub: "Run this once on each machine to link tunnels to your account.", rotate: "Rotate key", rotate_q: "Rotate API key?", rotate_d: "The current key stops working immediately. Machines using it must run proxvn login again.",
      show: "Show", hide: "Hide", profile: "Profile", role: "Role", change_pw: "Change password", cur_pw: "Current password", new_pw: "New password (min 8 chars)", pw_ok: "Password updated",
      quick: "Quick commands",
      sys_sub: "Live health of this server.", live: "Live", offline: "Reconnecting…",
      k_tunnels: "Active tunnels", k_conns: "Open connections", k_cpu: "CPU", k_mem: "Memory", k_rss: "ProxVN RSS", k_up: "Uptime", k_traffic: "Traffic (total)", k_ports: "Free public ports",
      bw: "Bandwidth", bw_up: "Out (to visitors)", bw_down: "In (from visitors)", tunnels_hist: "Tunnels", server_info: "Server", runtime: "Runtime",
      all_sub: "Every tunnel connected to this server.", all_proto: "All",
      users_sub: "Accounts that can sign in to the Console and link CLI tunnels.", new_user: "New user", created: "Created", make_admin: "Make admin", make_user: "Make user", reset_key: "Reset API key", new_key: "New API key",
      del_user_q: "Delete user?", del_user_d: "The account and its reserved subdomains are removed. Running tunnels keep going until they disconnect.",
      sec_sub: "Block abusive IPs, manage reserved names and review port allocation.", blocked: "Blocked IPs", block_add: "Block an IP", minutes: "Minutes", reason: "Reason", until: "Until", unblock: "Unblock", none_blocked: "No blocked IPs",
      claims: "Reserved subdomains (all users)", release: "Release", ports: "Public port pool", range: "Range", excluded: "Excluded", in_use: "In use", host_busy: "Busy on host (auto-skipped)", available: "Available",
      kick_q: "Disconnect tunnel?", kick_d: "The client is disconnected immediately. Optionally block its IP to stop it reconnecting.", block_for: "Also block IP for",
      no_block: "Don't block", m60: "1 hour", m1440: "24 hours", m10080: "7 days", m43200: "30 days",
      site_sub: "Monetisation, SEO and service policy. Changes apply instantly — no redeploy.",
      ads: "Google AdSense", ads_on: "Show ads on the public website", ads_client: "Publisher ID", ads_client_h: "ca-pub-XXXXXXXXXXXXXXXX — ads.txt is generated automatically.",
      slot_home: "Slot ID · Home (mid-page)", slot_docs: "Slot ID · Docs & blog (bottom)", ads_txt: "Extra ads.txt lines",
      slot_side_h: "Reserved for custom sidebar templates. Standard pages use the home and bottom slots.",
      seo: "SEO & analytics", indexnow: "Submit all pages to IndexNow (Bing, Yandex…)", indexnow_h: "Runs automatically after each deploy. Google: submit /sitemap.xml once in Search Console.", indexnow_ok: "Submitted URLs:", ga: "Google Analytics 4 ID", gsv: "Google Search Console verification", bing: "Bing Webmaster verification",
      sponsor: "Sponsor slot", sp_on: "Show sponsor card (website + CLI)", sp_label: "Label", sp_text: "Text", sp_url: "Link",
      ann: "Announcement bar", ann_on: "Show announcement at the top of the website", ann_text: "Message", ann_url: "Link (optional)", ann_level: "Style",
      policy: "Service policy", reg_on: "Allow public sign-ups", max_t: "Max concurrent tunnels per account", max_s: "Max reserved subdomains per account", idle_days: "Release reserved names unused for (days, 0 = never)",
      contact: "Contact", c_email: "Contact email", a_email: "Abuse email", donate: "Donate URL",
      email_settings: "Email & security", require_email_verification: "Require email verification before sign-in", security_alerts: "Security alert emails", alert_new_login: "New sign-in from an unfamiliar IP", alert_password_changed: "Password changed", alert_api_key: "API key created or reset", mail_status: "Mail delivery", mail_status_loading: "Checking mail configuration…", mail_enabled: "Mail sending is enabled", mail_disabled: "Mail sending is not configured", mail_test_to: "Test recipient", mail_test_to_hint: "Enter a real inbox. Leave blank only if your account email is deliverable.", mail_test: "Send test email", mail_test_sent: "Test email sent", mail_test_failed: "Could not send test email.", mail_test_invalid: "Enter a valid email address.", email_settings_hint: "Email verification requires a working mail configuration. Security alerts are sent only to verified addresses.",
      err_generic: "Something went wrong", err_net: "Network error — check your connection", session_exp: "Session expired, please sign in again",
      err_timeout: "The server took too long to respond. Please retry.", loading: "Loading…", retry: "Try again", no_results: "No matching results", previous: "Previous", next: "Next", page: "Page", all_roles: "All roles", own_account: "You", saving: "Saving…", unsaved: "Unsaved changes", saved_state: "All changes saved", settings_error: "Settings could not be loaded.", readiness: "Publishing checklist", configured: "Configured", needs_setup: "Needs setup", disabled: "Disabled", ads_ready: "Ads are configured locally. AdSense approval, consent requirements and earnings must be verified in your publisher account.", ads_incomplete: "Enable ads only after entering a valid publisher ID and at least one numeric ad slot.", seo_hint: "Verification codes connect your webmaster accounts; they do not guarantee indexing or rankings.", public_checks: "Public checks", slot_side: "Slot ID · Docs sidebar", valid_publisher: "Use ca-pub- followed by 16 digits.", valid_slot: "Ad slot IDs must contain digits only (up to 20).", valid_analytics: "Use a Google Analytics ID such as G-XXXXXXXXXX.", valid_url: "Use an absolute HTTP or HTTPS URL.", sponsor_required: "An active sponsor needs text and a destination URL.", announcement_required: "Enter a message for the active announcement.", key_reset_q: "Reset this user's API key?", role_change_q: "Change this user's role?", role_change_d: "Administrator access allows changes to all users, security settings and the public website.", key_reset_d: "Their current API key will stop working immediately. They must log in again on every device.", release_q: "Release this reserved name?", release_d: "The current owner loses exclusive use of this name. Another account may reserve it.", skip_content: "Skip to content", close: "Close", limits_hint: "Use 0 for unlimited.", idle_hint: "Use 0 to keep reserved names indefinitely.", contact_ready: "Contact and abuse addresses", account_status: "Accounts", tunnel_status: "Live tunnels",
      captcha_label: "Security check", captcha_ph: "Enter the 6 characters", captcha_refresh: "New code", captcha_loading: "Loading…",
      lang: "Tiếng Việt", theme: "Theme", ago: "ago", na: "—", guest_note: "Tip: anonymous tunnels (without proxvn login) are not listed here."
    },
    vi: {
      signin: "Đăng nhập", signup: "Tạo tài khoản", username: "Tên đăng nhập", email: "Email", password: "Mật khẩu",
      signin_sub: "Quản lý tunnel, tên miền cố định và API key.", signup_sub: "Miễn phí. Giữ tên miền con cố định và quản lý tunnel của bạn.",
      profile_identity: "Hồ sơ cá nhân", display_name: "Tên hiển thị", display_name_hint: "Tên này hiện trong Console; tên đăng nhập vẫn được giữ nguyên.", save_profile: "Lưu tên hiển thị", avatar: "Ảnh đại diện", avatar_hint: "Không bắt buộc, JPEG hoặc PNG tối đa 2 MiB. Ảnh được lưu riêng trong tài khoản.", choose_avatar: "Chọn ảnh", upload_avatar: "Tải ảnh lên", remove_avatar: "Xóa ảnh", avatar_invalid: "Chọn ảnh JPEG hoặc PNG không lớn hơn 2 MiB.", avatar_saved: "Đã cập nhật ảnh đại diện", avatar_removed: "Đã xóa ảnh đại diện", preferences: "Tùy chọn", language_preference: "Ngôn ngữ", marketing_opt_in: "Nhận email cập nhật sản phẩm không thường xuyên", private_data: "Dữ liệu tài khoản riêng tư", private_data_hint: "Email, ảnh đại diện và cài đặt chỉ dành cho tài khoản đã đăng nhập của bạn. Chúng tôi không yêu cầu ngày sinh, số điện thoại, địa chỉ hay giấy tờ tùy thân.", profile_error: "Không cập nhật được hồ sơ.", profile_export: "Tải dữ liệu của tôi", profile_export_hint: "Tải bản sao hồ sơ và cài đặt tài khoản. Mật khẩu và API key không được đưa vào.", email_change: "Đổi địa chỉ email", current_email: "Email hiện tại", pending_email: "Đang chờ xác nhận", pending_email_hint: "Email hiện tại tiếp tục hoạt động cho đến khi bạn xác nhận liên kết gửi đến hộp thư mới.", new_email: "Địa chỉ email mới", current_password: "Mật khẩu hiện tại", request_email_change: "Gửi liên kết xác nhận", cancel_email_change: "Hủy đổi email", email_change_sent: "Đã yêu cầu liên kết xác nhận. Email hiện tại tiếp tục hoạt động cho đến khi email mới được xác thực.", email_change_canceled: "Đã hủy yêu cầu đổi email", password_required: "Nhập mật khẩu hiện tại.", export_ready: "Đã chuẩn bị dữ liệu tài khoản để tải xuống.", name_required: "Nhập tên hiển thị hoặc xóa trống để dùng tên đăng nhập.", upload_in_progress: "Đang tải lên…", save_profile_prefs: "Lưu tùy chọn", preference_saved: "Đã lưu tùy chọn", profile_name_saved: "Đã cập nhật tên hiển thị", profile_delete_support: "Muốn đóng tài khoản? Hãy liên hệ hỗ trợ để xác minh quyền sở hữu và xử lý an toàn các tài nguyên gắn với tài khoản.", contact_support: "Liên hệ hỗ trợ",
      no_account: "Chưa có tài khoản?", have_account: "Đã có tài khoản?", reg_closed: "Hiện đang tạm đóng đăng ký.",
      forgot_password: "Quên mật khẩu?", forgot_title: "Đặt lại mật khẩu", forgot_sub: "Nhập email tài khoản để nhận liên kết đặt lại mật khẩu một lần.", send_reset: "Gửi liên kết đặt lại", forgot_sent: "Nếu thông tin khớp với tài khoản, liên kết đặt lại đã được gửi. Hãy kiểm tra hộp thư.", auth_enter_login: "Hãy nhập tên đăng nhập hoặc email trước.",
      login_id: "Tên đăng nhập hoặc email", resend_verification: "Gửi lại email xác thực", resend_sent: "Đã nhận yêu cầu. Nếu tài khoản cần xác thực và dịch vụ gửi thư đang hoạt động, hãy kiểm tra hộp thư đến và thư rác. Chờ 60 giây trước khi thử lại.", verification_required: "Đã tạo tài khoản. Hãy kiểm tra địa chỉ email này và mở liên kết xác thực trước khi đăng nhập:", email_not_verified: "Email chưa được xác thực. Hãy mở liên kết trong hộp thư hoặc yêu cầu gửi lại bên dưới.",
      email_status: "Xác thực email", email_verified: "Đã xác thực", email_unverified: "Chưa xác thực", verification_optional: "Hiện bạn có thể dùng tài khoản khi chưa xác thực. Hãy xác thực email để nhận cảnh báo bảo mật.", verification_limits: "Hãy xác thực email để dùng khóa tài khoản, quản lý kết nối gắn với tài khoản và giữ tên miền. Bạn vẫn có thể xem hồ sơ và khôi phục tài khoản. Kết nối khách tuân theo chính sách riêng của dịch vụ.", verification_unavailable: "Hiện chưa thể gửi email xác thực. Hãy liên hệ quản trị viên dịch vụ. Bạn vẫn có thể làm mới trạng thái sau khi mở liên kết đã nhận trước đó.", verification_help: "Đã có tài khoản nhưng chưa nhận được email? Nhập tên đăng nhập hoặc email ở trên rồi yêu cầu gửi lại.", verification_refresh: "Tôi đã xác thực — làm mới", resend_wait: "Thử lại sau {seconds} giây", account_created: "Đã tạo tài khoản", verification_synced: "Đã làm mới trạng thái xác thực.",
      verify_title: "Xác thực email", verify_wait: "Đang kiểm tra liên kết xác thực…", verify_ok: "Email đã được xác thực. Bạn có thể đăng nhập.", verify_changed: "Địa chỉ email đã được cập nhật.", verify_failed: "Liên kết xác thực không hợp lệ hoặc đã hết hạn. Hãy yêu cầu gửi lại từ trang đăng nhập.",
      reset_title: "Chọn mật khẩu mới", reset_sub: "Liên kết chỉ dùng một lần và hết hạn sau 30 phút.", confirm_password: "Xác nhận mật khẩu mới", reset_password: "Đặt mật khẩu mới", reset_ok: "Mật khẩu đã được thay đổi. Bạn có thể đăng nhập bằng mật khẩu mới.", reset_mismatch: "Hai mật khẩu không khớp.", reset_failed: "Liên kết đặt lại không hợp lệ hoặc đã hết hạn. Hãy yêu cầu liên kết mới.", auth_back_signin: "Quay lại đăng nhập", auth_back_site: "Về trang chủ",
      back_site: "Về trang chủ", logout: "Đăng xuất",
      g_me: "Không gian của tôi", g_admin: "Quản trị hệ thống",
      nav_tunnels: "Tunnel của tôi", nav_subdomains: "Tên miền", nav_account: "Tài khoản & API key",
      nav_system: "Tổng quan hệ thống", nav_all: "Tất cả tunnel", nav_users: "Người dùng", nav_security: "Bảo mật & port", nav_site: "Quảng cáo, SEO & chính sách", nav_connection: "Kết nối & chứng chỉ", nav_posts: "Bài viết",
      posts_sub: "Thêm, sửa và xuất bản bài viết. Bài đã xuất bản tự xuất hiện trên blog, RSS, sitemap và chỉ mục cho AI.", post_new: "Thêm bài viết", post_edit: "Sửa bài viết", post_title: "Tiêu đề", post_slug: "Đường dẫn bài viết", post_slug_hint: "Chữ thường không dấu, số và dấu gạch ngang. Đổi giá trị này sẽ đổi URL công khai.", post_description: "Tóm tắt", post_description_hint: "Mô tả ngắn, rõ nghĩa cho người đọc, kết quả tìm kiếm và RSS (tối đa 320 ký tự).", post_language: "Ngôn ngữ", post_author: "Tác giả", post_author_hint: "Để trống để dùng ProxVN.", post_content: "Nội dung bài viết", post_format: "Định dạng nội dung", post_markdown_hint: "Viết Markdown: tiêu đề, danh sách, liên kết và khối mã. Xem trước khi xuất bản.", post_html_hint: "Bài này dùng HTML. Sửa mã HTML; nội dung không an toàn sẽ được lọc khi hiển thị. Đổi định dạng không tự chuyển đổi nội dung.", post_draft: "Bản nháp", post_published: "Đã xuất bản", post_all_status: "Mọi trạng thái", post_all_languages: "Mọi ngôn ngữ", post_filter: "Lọc bài viết", post_search: "Tìm tiêu đề hoặc đường dẫn", post_none: "Chưa có bài viết", post_none_hint: "Tạo bản nháp, kiểm tra bản xem trước rồi xuất bản.", post_no_matches: "Thử từ khóa khác hoặc bỏ bộ lọc.", post_count: "bài viết", post_updated: "Cập nhật", post_preview: "Xem trước", post_preview_hint: "Bản xem trước dùng nội dung bạn đang sửa. Chỉ quản trị viên xem được bản nháp.", post_preview_loading: "Đang tạo bản xem trước…", post_preview_stale: "Bài viết đã thay đổi. Làm mới bản xem trước để đọc nội dung mới nhất.", post_save_draft: "Lưu bản nháp", post_publish: "Xuất bản", post_update: "Cập nhật bài viết", post_unpublish: "Gỡ xuất bản", post_unpublish_q: "Gỡ xuất bản bài này?", post_unpublish_d: "Bài được lưu thành bản nháp riêng tư và gỡ khỏi blog, RSS công khai.", post_view: "Xem bài công khai", post_back: "Về danh sách bài", post_delete_q: "Xóa bài viết này?", post_delete_d: "Bài viết và bản nháp sẽ bị xóa vĩnh viễn. Đường dẫn công khai sẽ không còn truy cập được.", post_deleted: "Đã xóa bài viết", post_saved: "Đã lưu bài viết", post_error_title: "Kiểm tra lại bài viết", post_required: "Vui lòng nhập nội dung này.", post_title_invalid: "Tiêu đề không được quá 180 ký tự.", post_description_invalid: "Tóm tắt không được quá 320 ký tự.", post_slug_invalid: "Dùng chữ thường không dấu và số, ngăn cách bằng một dấu gạch ngang, tối đa 120 ký tự.", post_author_invalid: "Tên tác giả không được quá 120 ký tự.", post_content_invalid: "Nội dung không được vượt quá 256 KiB văn bản UTF-8.", post_format_invalid: "Chọn Markdown hoặc HTML.", post_language_invalid: "Chọn tiếng Việt hoặc tiếng Anh.", post_status_invalid: "Chọn bản nháp hoặc đã xuất bản.", post_unsaved_q: "Bỏ các thay đổi chưa lưu?", post_unsaved_d: "Nội dung vừa sửa chưa được lưu. Hãy lưu bài trước khi rời trang để giữ thay đổi.", post_discard: "Bỏ thay đổi", post_public_hint: "Các tài nguyên công khai này chỉ bao gồm bài đã xuất bản.", post_status_draft: "Bản nháp riêng tư — người đọc và trình thu thập không truy cập được.", post_status_published: "Đã xuất bản — người đọc và trình thu thập có thể truy cập.",
      connection_sub: "Cấu hình kết nối tập trung để client hỗ trợ tự cập nhật khi chuyển máy chủ.", connection_endpoint: "Máy chủ tunnel", connection_host: "Địa chỉ máy chủ tunnel", connection_port: "Cổng tunnel", connection_public_host: "Địa chỉ công khai", connection_host_hint: "Nhập tên miền hoặc IP, không kèm giao thức, cổng hay đường dẫn.", connection_public_hint: "Địa chỉ được công bố cho kết nối TCP và UDP.", connection_certificates: "Xác thực chứng chỉ", connection_current_pin: "Pin chứng chỉ hiện tại", connection_next_pin: "Pin chứng chỉ kế tiếp", connection_current_hint: "Dấu vân tay SHA-256 gồm 64 ký tự thập lục phân. Để trống để dùng chứng chỉ đang cài trên server.", connection_next_hint: "Không bắt buộc. Thêm pin của máy chủ mới trước khi chuyển, rồi đặt làm pin hiện tại sau khi hoàn tất.", connection_installed_pin: "Dấu vân tay chứng chỉ đang cài", connection_discovery: "Tự cập nhật kết nối", connection_discovery_ready: "Đã có discovery qua HTTPS", connection_discovery_unavailable: "Cần cấu hình discovery qua HTTPS", connection_discovery_hint: "Giữ cố định tên miền HTTPS và DNS của website. Client hỗ trợ lấy địa chỉ máy chủ và pin chứng chỉ từ liên kết này.", connection_no_pin: "Chưa phát hiện dấu vân tay chứng chỉ", connection_migration: "Chuyển sang VPS khác", connection_step_1: "Chuẩn bị máy chủ mới và chứng chỉ. Duy trì liên kết discovery HTTPS của website.", connection_step_2: "Lưu dấu vân tay chứng chỉ mới vào pin kế tiếp trước khi đổi máy chủ tunnel.", connection_step_3: "Chuyển DNS hoặc cập nhật địa chỉ tunnel tại đây. Kiểm tra client kết nối lại, sau đó thay pin hiện tại bằng pin mới và bỏ pin cũ.", connection_legacy: "Client phiên bản cũ cần cập nhật một lần để hỗ trợ discovery. Client dùng địa chỉ server chỉ định vẫn giữ địa chỉ đó.", connection_validate_host: "Nhập tên miền hoặc IP hợp lệ, không kèm giao thức, cổng hay đường dẫn.", connection_validate_port: "Nhập số cổng nguyên từ 1 đến 65535.", connection_validate_pin: "Nhập đúng 64 ký tự thập lục phân hoặc để trống.", connection_validate_duplicate_pin: "Pin chứng chỉ kế tiếp phải khác pin hiện tại.", connection_error_title: "Kiểm tra lại cấu hình kết nối", connection_saved: "Đã lưu cấu hình kết nối", menu: "Mở điều hướng", navigation_close: "Đóng điều hướng", switch_theme: "Đổi giao diện sáng hoặc tối", connection_save_hint: "Thay đổi áp dụng cho kết nối mới. Kết nối đang chạy vẫn tiếp tục hoạt động.",
      my_tunnels_sub: "Các tunnel chạy bằng API key của bạn. Tự cập nhật vài giây một lần.",
      none_tunnels: "Chưa có tunnel nào đang chạy", none_tunnels_hint: "Đăng nhập trên terminal rồi mở tunnel:",
      public: "Địa chỉ công khai", target: "Chuyển tới", proto: "Giao thức", traffic: "Lưu lượng", conns: "Kết nối", since: "Online", client: "Client", owner: "Chủ sở hữu", ip: "IP", actions: "",
      anon_ssh: "ẩn danh", expires_in: "hết hạn sau", ssh_off: "tắt", ssh_anon: "SSH ẩn danh", ssh_anon_off: "tắt (chỉ API key)", ssh_warning: "trang cảnh báo", stop: "Dừng", kick: "Ngắt kết nối", block: "Chặn IP", copy: "Sao chép", copied: "Đã chép", save: "Lưu thay đổi", saved: "Đã lưu", cancel: "Hủy", confirm: "Xác nhận", del: "Xóa", create: "Tạo", refresh: "Làm mới", search: "Tìm kiếm…",
      limits: "Giới hạn", limit_tunnels: "Tunnel đồng thời", limit_subs: "Tên miền cố định",
      subs_sub: "Tên đã đăng ký chỉ tài khoản của bạn mới dùng được.", reserve: "Đăng ký", sub_ph: "vd: myshop", none_subs: "Chưa đăng ký tên miền nào",
      usage: "Cách dùng",
      apikey: "API key", apikey_sub: "Chạy lệnh này một lần trên mỗi máy để gắn tunnel với tài khoản.", rotate: "Tạo key mới", rotate_q: "Tạo API key mới?", rotate_d: "Key hiện tại mất hiệu lực ngay. Các máy đang dùng phải chạy lại proxvn login.",
      show: "Hiện", hide: "Ẩn", profile: "Hồ sơ", role: "Vai trò", change_pw: "Đổi mật khẩu", cur_pw: "Mật khẩu hiện tại", new_pw: "Mật khẩu mới (tối thiểu 8 ký tự)", pw_ok: "Đã đổi mật khẩu",
      quick: "Lệnh nhanh",
      sys_sub: "Tình trạng server theo thời gian thực.", live: "Trực tiếp", offline: "Đang kết nối lại…",
      k_tunnels: "Tunnel đang chạy", k_conns: "Kết nối đang mở", k_cpu: "CPU", k_mem: "Bộ nhớ", k_rss: "RAM ProxVN", k_up: "Thời gian chạy", k_traffic: "Lưu lượng (tổng)", k_ports: "Port công khai trống",
      bw: "Băng thông", bw_up: "Ra (tới người xem)", bw_down: "Vào (từ người xem)", tunnels_hist: "Số tunnel", server_info: "Server", runtime: "Runtime",
      all_sub: "Mọi tunnel đang kết nối tới server.", all_proto: "Tất cả",
      users_sub: "Tài khoản đăng nhập Console và gắn tunnel CLI.", new_user: "Người dùng mới", created: "Ngày tạo", make_admin: "Cấp quyền admin", make_user: "Hạ xuống user", reset_key: "Tạo lại API key", new_key: "API key mới",
      del_user_q: "Xóa người dùng?", del_user_d: "Tài khoản và tên miền đã đăng ký sẽ bị xóa. Tunnel đang chạy vẫn hoạt động tới khi ngắt.",
      sec_sub: "Chặn IP lạm dụng, quản lý tên miền đã đăng ký và kiểm tra cấp phát port.", blocked: "IP bị chặn", block_add: "Chặn một IP", minutes: "Số phút", reason: "Lý do", until: "Đến", unblock: "Bỏ chặn", none_blocked: "Không có IP bị chặn",
      claims: "Tên miền đã đăng ký (mọi người dùng)", release: "Thu hồi", ports: "Dải port công khai", range: "Dải", excluded: "Loại trừ", in_use: "Đang dùng", host_busy: "Bận trên máy (tự bỏ qua)", available: "Còn trống",
      kick_q: "Ngắt tunnel?", kick_d: "Client bị ngắt ngay lập tức. Có thể chặn IP để không cho kết nối lại.", block_for: "Chặn IP trong",
      no_block: "Không chặn", m60: "1 giờ", m1440: "24 giờ", m10080: "7 ngày", m43200: "30 ngày",
      site_sub: "Kiếm tiền, SEO và chính sách dịch vụ. Áp dụng ngay, không cần deploy lại.",
      ads: "Google AdSense", ads_on: "Hiển thị quảng cáo trên website", ads_client: "Publisher ID", ads_client_h: "ca-pub-XXXXXXXXXXXXXXXX — ads.txt được tạo tự động.",
      slot_home: "Slot ID · Trang chủ (giữa trang)", slot_docs: "Slot ID · Tài liệu & blog (cuối trang)", ads_txt: "Dòng ads.txt bổ sung",
      slot_side_h: "Dành cho mẫu giao diện thanh bên tùy chỉnh. Trang hiện tại dùng vị trí trang chủ và cuối bài.",
      seo: "SEO & thống kê", indexnow: "Gửi mọi trang lên IndexNow (Bing, Yandex…)", indexnow_h: "Tự chạy sau mỗi lần deploy. Google: gửi /sitemap.xml một lần trong Search Console.", indexnow_ok: "Đã gửi số URL:", ga: "Google Analytics 4 ID", gsv: "Mã xác minh Google Search Console", bing: "Mã xác minh Bing Webmaster",
      sponsor: "Ô tài trợ", sp_on: "Hiện thẻ tài trợ (website + CLI)", sp_label: "Nhãn", sp_text: "Nội dung", sp_url: "Liên kết",
      ann: "Thanh thông báo", ann_on: "Hiện thông báo đầu trang website", ann_text: "Nội dung", ann_url: "Liên kết (tùy chọn)", ann_level: "Kiểu",
      policy: "Chính sách dịch vụ", reg_on: "Cho phép đăng ký công khai", max_t: "Số tunnel đồng thời tối đa / tài khoản", max_s: "Số tên miền cố định tối đa / tài khoản", idle_days: "Thu hồi tên miền cố định không dùng sau (ngày, 0 = không bao giờ)",
      contact: "Liên hệ", c_email: "Email liên hệ", a_email: "Email báo lạm dụng", donate: "Link ủng hộ",
      email_settings: "Email & bảo mật", require_email_verification: "Bắt buộc xác thực email trước khi đăng nhập", security_alerts: "Email cảnh báo bảo mật", alert_new_login: "Đăng nhập từ IP lạ", alert_password_changed: "Đổi mật khẩu", alert_api_key: "Tạo hoặc cấp lại API key", mail_status: "Trạng thái gửi mail", mail_status_loading: "Đang kiểm tra cấu hình mail…", mail_enabled: "Đã bật gửi mail", mail_disabled: "Chưa cấu hình gửi mail", mail_test_to: "Email nhận thử", mail_test_to_hint: "Nhập một hộp thư thật; chỉ để trống nếu email tài khoản nhận được thư.", mail_test: "Gửi mail thử", mail_test_sent: "Đã gửi mail thử", mail_test_failed: "Không gửi được mail thử.", mail_test_invalid: "Nhập địa chỉ email hợp lệ.", email_settings_hint: "Xác thực email cần cấu hình gửi mail hoạt động. Cảnh báo bảo mật chỉ gửi tới địa chỉ đã xác thực.",
      err_generic: "Đã có lỗi xảy ra", err_net: "Lỗi mạng — kiểm tra kết nối", session_exp: "Phiên đăng nhập hết hạn, vui lòng đăng nhập lại",
      err_timeout: "Máy chủ phản hồi quá lâu. Vui lòng thử lại.", loading: "Đang tải…", retry: "Thử lại", no_results: "Không có kết quả phù hợp", previous: "Trước", next: "Tiếp", page: "Trang", all_roles: "Mọi vai trò", own_account: "Bạn", saving: "Đang lưu…", unsaved: "Có thay đổi chưa lưu", saved_state: "Đã lưu mọi thay đổi", settings_error: "Không tải được cấu hình.", readiness: "Kiểm tra trước khi xuất bản", configured: "Đã cấu hình", needs_setup: "Cần thiết lập", disabled: "Đang tắt", ads_ready: "Đã cấu hình quảng cáo trên hệ thống. Cần kiểm tra phê duyệt AdSense, yêu cầu đồng ý và doanh thu trong tài khoản nhà xuất bản.", ads_incomplete: "Chỉ bật quảng cáo sau khi nhập Publisher ID hợp lệ và ít nhất một mã vị trí quảng cáo dạng số.", seo_hint: "Mã xác minh kết nối tài khoản quản trị tìm kiếm; không bảo đảm được lập chỉ mục hoặc thứ hạng.", public_checks: "Kiểm tra trang công khai", slot_side: "Slot ID · Thanh bên tài liệu", valid_publisher: "Dùng ca-pub- theo sau bởi 16 chữ số.", valid_slot: "Mã vị trí quảng cáo chỉ gồm chữ số (tối đa 20).", valid_analytics: "Dùng mã Google Analytics như G-XXXXXXXXXX.", valid_url: "Dùng liên kết HTTP hoặc HTTPS đầy đủ.", sponsor_required: "Ô tài trợ đang bật cần nội dung và liên kết đích.", announcement_required: "Nhập nội dung cho thông báo đang bật.", key_reset_q: "Tạo lại API key của người dùng?", role_change_q: "Đổi vai trò người dùng?", role_change_d: "Quyền quản trị cho phép thay đổi mọi người dùng, cấu hình bảo mật và website công khai.", key_reset_d: "API key hiện tại mất hiệu lực ngay. Người dùng phải đăng nhập lại trên mỗi thiết bị.", release_q: "Thu hồi tên miền cố định này?", release_d: "Chủ sở hữu hiện tại mất quyền sử dụng riêng. Tài khoản khác có thể đăng ký tên này.", skip_content: "Đến nội dung", close: "Đóng", limits_hint: "Nhập 0 để không giới hạn.", idle_hint: "Nhập 0 để giữ tên miền vô thời hạn.", contact_ready: "Email liên hệ và báo lạm dụng", account_status: "Tài khoản", tunnel_status: "Tunnel trực tiếp",
      captcha_label: "Mã xác nhận chống bot", captcha_ph: "Nhập 6 ký tự trong ảnh", captcha_refresh: "Đổi mã", captcha_loading: "Đang tải…",
      lang: "English", theme: "Giao diện", ago: "trước", na: "—", guest_note: "Lưu ý: tunnel ẩn danh (chưa proxvn login) không hiển thị ở đây."
    }
  };
  var store = {
    get: function (k) { try { return localStorage.getItem(k); } catch (e) { return null; } },
    set: function (k, v) { try { if (v === null) localStorage.removeItem(k); else localStorage.setItem(k, v); } catch (e) {} }
  };
  var lang = store.get("pv-lang");
  if (lang !== "en" && lang !== "vi") lang = (navigator.language || "").toLowerCase().indexOf("vi") === 0 ? "vi" : "en";
  // 9.1 overview / activity strings (kept separate from the main dictionary).
  [["en", {
    nav_home: "Overview", home_hi: "Hi", home_sub: "Your live tunnels, limits and the exact commands to start one.",
    k_active: "Active tunnels", k_traffic_now: "Traffic (live tunnels)", k_conns_now: "Open connections", k_names: "Reserved names",
    limit_of: "limit", total_conns: "total connections", start_title: "Start a tunnel", tab_client: "ProxVN client", tab_ssh: "SSH · no install",
    step_install: "Install", step_login: "Link this account — copy your API key from", step_run: "Publish",
    ssh_intro: "Works with the ssh command already on Linux, macOS and Windows. Omit login@ (or use tcp@) to run without a password, or use login@ and paste your API key to skip limits and the warning page.",
    ssh_http: "Website or API — random or your reserved name", ssh_tcp: "SSH, RDP, databases", ssh_insp: "With the live request inspector at http://localhost:4300",
    ssh_off_user: "SSH tunnels are not enabled on this server.", ssh_fp: "Server key", live_list: "Live tunnels", see_all: "See all",
    no_live: "Run one of the commands on this page — it appears here within seconds.", names_title: "Reserved names", no_names: "No reserved names yet.", manage: "Manage",
    help_title: "Guides", g_client: "Client handbook", g_ssh: "SSH tunnels", g_addresses: "Addresses & reconnects", g_trouble: "Troubleshooting",
    nav_activity: "Activity", activity_sub: "Recent server events: tunnels opened, closed, refused or stopped, and IP blocks. Kept in memory (last 500); repeated events are grouped.",
    search_events: "Search address, IP, user…", ev_all: "All events", ev_event: "Event", ev_time: "Time", ev_detail: "Details",
    ev_tunnel_open: "Opened", ev_tunnel_close: "Closed", ev_tunnel_refused: "Refused", ev_tunnel_kick: "Stopped by admin", ev_ip_block: "IP blocked", ev_ip_unblock: "IP unblocked",
    no_events: "No events yet.", block_d: "New tunnels and visitors from this address are refused until the block expires.", from_activity: "blocked from activity",
    top_tunnels: "Top tunnels by traffic", top_ips: "Top source addresses", recent_events: "Recent events", ssh_gw: "SSH gateway", ssh_sessions: "SSH sessions",
    ssh_enable_hint: "Set SSH_ON_HTTPS=true in the server environment and restart to accept ssh -p 443.", tunnels_n: "tunnels", anon: "anonymous", on: "on", off: "off",
    via_all: "All sources", via_client: "Client", via_ssh: "SSH", via_anon: "Anonymous SSH", sort_new: "Newest first", sort_traffic: "Most traffic",
    acct_profile: "Profile", acct_email: "Email & preferences", acct_security: "Security & API key", acct_data: "Data & privacy",
    acct_profile_sub: "Your picture, display name and account details.", acct_email_sub: "Change your sign-in email and choose language and mail preferences.",
    acct_security_sub: "Your API key links tunnels to this account; change your password here.", acct_data_sub: "Download a copy of your data or ask for deletion.",
    avatar_pick: "Choose an image", avatar_drop: "You can also drop a JPEG or PNG onto the picture.", avatar_preview_ready: "preview, press Upload to save",
    avatar_remove_q: "Remove your profile picture? Your initials are shown instead.", ssh_listen: "Listening on", ssh_warn_label: "Visitor warning",
    offline: "You are offline. Data refreshes automatically when the connection is back.", back_online: "Back online",
    twofa_title: "Two-factor authentication (2FA)", twofa_sub: "Protect sign-ins with a 6-digit authenticator app code.", twofa_on: "Enabled", twofa_off: "Off",
    twofa_enable: "Enable 2FA", twofa_disable: "Disable 2FA", twofa_scan: "Scan this QR code with Google Authenticator / Authy, or copy the key below:",
    twofa_secret: "Manual key", twofa_code: "6-digit authenticator code", twofa_confirm: "Verify & enable", twofa_enabled_ok: "Two-factor authentication enabled",
    twofa_disabled_ok: "Two-factor authentication disabled", twofa_login_sub: "Enter the 6-digit code from your authenticator app.", twofa_verify_btn: "Verify & sign in", twofa_back: "Back to sign in"
  }], ["vi", {
    nav_home: "Tổng quan", home_hi: "Xin chào", home_sub: "Tunnel đang chạy, giới hạn và đúng lệnh để mở tunnel của bạn.",
    k_active: "Tunnel đang chạy", k_traffic_now: "Lưu lượng (tunnel đang chạy)", k_conns_now: "Kết nối đang mở", k_names: "Tên miền đã giữ",
    limit_of: "giới hạn", total_conns: "kết nối tổng cộng", start_title: "Mở tunnel", tab_client: "ProxVN client", tab_ssh: "SSH · không cần cài",
    step_install: "Cài đặt", step_login: "Gắn tài khoản — chép API key ở trang", step_run: "Đưa ra Internet",
    ssh_intro: "Dùng lệnh ssh có sẵn trên Linux, macOS và Windows. Bỏ login@ (hoặc dùng tcp@) để chạy ngay không cần mật khẩu; dùng login@ và dán API key để bỏ giới hạn và trang cảnh báo.",
    ssh_http: "Web hoặc API — tên ngẫu nhiên hoặc tên đã giữ", ssh_tcp: "SSH, RDP, database", ssh_insp: "Kèm trang xem request tại http://localhost:4300",
    ssh_off_user: "Server này chưa bật tunnel SSH.", ssh_fp: "Khóa server", live_list: "Tunnel đang chạy", see_all: "Xem tất cả",
    no_live: "Chạy một lệnh trên trang này — tunnel sẽ hiện ở đây sau vài giây.", names_title: "Tên miền đã giữ", no_names: "Chưa giữ tên miền nào.", manage: "Quản lý",
    help_title: "Hướng dẫn", g_client: "Hướng dẫn client", g_ssh: "Tunnel bằng SSH", g_addresses: "Địa chỉ & kết nối lại", g_trouble: "Xử lý sự cố",
    nav_activity: "Hoạt động", activity_sub: "Sự kiện gần đây của server: tunnel mở, đóng, bị từ chối hoặc bị dừng, và chặn IP. Lưu trong bộ nhớ (500 mục gần nhất); sự kiện lặp lại được gộp.",
    search_events: "Tìm địa chỉ, IP, người dùng…", ev_all: "Mọi sự kiện", ev_event: "Sự kiện", ev_time: "Thời gian", ev_detail: "Chi tiết",
    ev_tunnel_open: "Mở", ev_tunnel_close: "Đóng", ev_tunnel_refused: "Từ chối", ev_tunnel_kick: "Admin dừng", ev_ip_block: "Chặn IP", ev_ip_unblock: "Bỏ chặn IP",
    no_events: "Chưa có sự kiện.", block_d: "Tunnel mới và người truy cập từ địa chỉ này bị từ chối cho tới khi hết hạn chặn.", from_activity: "chặn từ trang hoạt động",
    top_tunnels: "Tunnel nhiều lưu lượng nhất", top_ips: "Địa chỉ nguồn nhiều tunnel nhất", recent_events: "Sự kiện gần đây", ssh_gw: "SSH gateway", ssh_sessions: "Phiên SSH",
    ssh_enable_hint: "Đặt SSH_ON_HTTPS=true trong môi trường server rồi khởi động lại để nhận ssh -p 443.", tunnels_n: "tunnel", anon: "ẩn danh", on: "bật", off: "tắt",
    via_all: "Mọi nguồn", via_client: "Client", via_ssh: "SSH", via_anon: "SSH ẩn danh", sort_new: "Mới nhất", sort_traffic: "Nhiều lưu lượng",
    acct_profile: "Hồ sơ", acct_email: "Email & tùy chọn", acct_security: "Bảo mật & API key", acct_data: "Dữ liệu & quyền riêng tư",
    acct_profile_sub: "Ảnh đại diện, tên hiển thị và thông tin tài khoản.", acct_email_sub: "Đổi email đăng nhập, chọn ngôn ngữ và tùy chọn nhận thư.",
    acct_security_sub: "API key gắn tunnel với tài khoản này; đổi mật khẩu tại đây.", acct_data_sub: "Tải bản sao dữ liệu hoặc yêu cầu xóa tài khoản.",
    avatar_pick: "Chọn ảnh", avatar_drop: "Có thể kéo thả ảnh JPEG hoặc PNG vào khung ảnh.", avatar_preview_ready: "xem trước, bấm Tải lên để lưu",
    avatar_remove_q: "Xóa ảnh đại diện? Chữ viết tắt tên sẽ hiển thị thay thế.", ssh_listen: "Đang nghe", ssh_warn_label: "Cảnh báo người xem",
    offline: "Bạn đang offline. Dữ liệu sẽ tự cập nhật khi có mạng lại.", back_online: "Đã có mạng lại",
    twofa_title: "Xác thực 2 lớp (2FA)", twofa_sub: "Bảo vệ đăng nhập bằng mã 6 số từ ứng dụng Authenticator.", twofa_on: "Đang bật", twofa_off: "Chưa bật",
    twofa_enable: "Bật 2FA", twofa_disable: "Tắt 2FA", twofa_scan: "Quét mã QR bằng Google Authenticator / Authy, hoặc chép mã thủ công:",
    twofa_secret: "Khóa thủ công", twofa_code: "Mã xác thực 6 số", twofa_confirm: "Xác nhận & bật", twofa_enabled_ok: "Đã bật xác thực 2 lớp (2FA)",
    twofa_disabled_ok: "Đã tắt xác thực 2 lớp (2FA)", twofa_login_sub: "Nhập mã 6 số trong ứng dụng Authenticator của bạn.", twofa_verify_btn: "Xác thực & đăng nhập", twofa_back: "Quay lại đăng nhập"
  }]].forEach(function (entry) { var d = DICT[entry[0]]; Object.keys(entry[1]).forEach(function (k) { if (!(k in d)) d[k] = entry[1][k]; }); });
  [["en", {"nav_shield": "L4 shield (anti-DDoS)", "nav_link": "NovaWAF link", "sh_sub": "Kernel-level filtering for the tunnel ports: SYN floods, connection floods, UDP floods and malformed packets are dropped before they reach ProxVN. Other services on this machine are never touched.", "sh_no_helper": "The shield helper is not reachable.", "sh_last_error": "Last error", "sh_state": "Status", "sh_on": "Protecting", "sh_off": "Off", "sh_pending": "Not applied", "sh_since": "since", "sh_mode": "Mode", "sh_mode_normal": "Normal", "sh_mode_attack": "Under attack", "sh_mode_hint": "Under attack uses the stricter limits on the right. Switch back once the attack is over.", "sh_dropped": "Packets dropped", "sh_dropped_s": "since the shield was turned on", "sh_by_kind": "Dropped by kind", "sh_c_banned": "blocked", "sh_c_malformed": "malformed", "sh_c_syn": "SYN", "sh_c_conn": "connections", "sh_c_udp": "UDP", "sh_conntrack": "Connection table", "sh_banned_n": "Blocked addresses", "sh_tracking": "tracked", "sh_control": "Control", "sh_enable": "Turn on the L4 shield", "sh_enable_hint": "Applies only to ProxVN's ports. Cloudflare's addresses are never rate-limited on 443.", "sh_allow": "Always allowed (IP or CIDR)", "sh_allow_hint": "One per line: your office, monitoring, NovaWAF edges. These are never limited or blocked.", "sh_ports_tcp": "TCP ports protected", "sh_ports_client": "Client port", "sh_ports_udp": "UDP ports protected", "sh_ports_skip": "Ports left alone (other services)", "sh_limits": "Limits per source address", "sh_limits_hint": "IPv6 sources are counted per /64. Client-port limits are higher because the ProxVN client opens one connection per stream.", "sh_syn_rate": "New TCP connections / s", "sh_syn_burst": "TCP burst", "sh_conn_max": "Open TCP connections", "sh_client_rate": "Client port: new connections / s", "sh_client_burst": "Client port: burst", "sh_client_conns": "Client port: open connections", "sh_udp_rate": "UDP packets / s", "sh_udp_burst": "UDP burst", "sh_feed": "Blocklist feed", "sh_feed_hint": "Optional: a list of addresses (one IP or CIDR per line) fetched every 10 minutes and dropped in the kernel, for example from your honeypot. Private ranges are ignored.", "sh_feed_url": "Feed address (https)", "sh_feed_token": "Access token (optional)", "sh_feed_enable": "Use this feed", "sh_feed_last": "Last update", "sh_feed_entries": "addresses", "sh_feed_refresh": "Fetch now", "sh_feed_ok": "Feed loaded: {n} addresses", "sh_save_hint": "Saving applies the rules immediately.", "sh_confirm_on": "Turn on the L4 shield?", "sh_confirm_on_d": "Rules are applied to the tunnel ports right away. Add your own address to the allow list first if you test from one machine with many connections.", "sh_enable_btn": "Turn on", "lk_sub": "Link ProxVN with NovaWAF so protected websites reach their origin through a hidden tunnel and L4 apps get a fixed protected port. Both products keep working on their own if the link stops.", "lk_state": "Link status", "lk_mode": "Link mode", "lk_mode_active": "Active", "lk_mode_paused": "Paused", "lk_mode_revoking": "Disconnecting", "lk_mode_off": "Off", "lk_mode_active_d": "NovaWAF can create and change services.", "lk_mode_paused_d": "Services keep running; no changes accepted.", "lk_mode_revoking_d": "Services keep running until the grace period ends, then they are suspended (not deleted).", "lk_mode_off_d": "All linked services are suspended now; turning the link back on restores them unchanged.", "lk_revoke_at": "suspends on", "lk_last_call": "last call", "lk_never": "never contacted", "lk_origins": "Protected origins", "lk_origins_s": "hidden website tunnels", "lk_apps": "L4 apps", "lk_apps_s": "fixed protected ports", "lk_suspended": "Suspended", "lk_control": "Settings", "lk_peer": "NovaWAF address", "lk_peer_hint": "For reference and notifications, e.g. https://novawaf.tech", "lk_grace": "Grace period (days)", "lk_grace_hint": "Used when you choose Disconnecting. 0 to 90.", "lk_key": "Link key", "lk_key_cur": "Current key", "lk_key_none": "not created yet", "lk_key_prev": "Previous key valid until", "lk_tls": "Port 443 hand-off", "lk_tls_off": "not configured", "lk_api": "Link API", "lk_key_hint": "Paste the key into NovaWAF's admin page. A new key replaces the old one; the old key keeps working for 24 hours so nothing drops.", "lk_key_rotate": "Replace the key", "lk_key_make": "Create a key", "lk_key_rotate_d": "The current key stops working in 24 hours. Update NovaWAF with the new key before then.", "lk_key_once": "Copy this key now. It is shown only once.", "lk_confirm_off": "Turn the link off now?", "lk_confirm_off_d": "Every linked website origin and L4 app is suspended immediately. Nothing is deleted.", "lk_confirm_revoke": "Start disconnecting?", "lk_confirm_revoke_d": "Linked services keep running for {d} days, then they are suspended. You can cancel by choosing Active again."}], ["vi", {"nav_shield": "Lá chắn L4 (chống DDoS)", "nav_link": "Liên kết NovaWAF", "sh_sub": "Lọc ngay trong nhân hệ điều hành cho các cổng tunnel: tấn công SYN, ngập kết nối, ngập UDP và gói tin dị dạng bị loại bỏ trước khi đến ProxVN. Không đụng tới các dịch vụ khác trên máy.", "sh_no_helper": "Chưa kết nối được tiến trình lá chắn.", "sh_last_error": "Lỗi gần nhất", "sh_state": "Trạng thái", "sh_on": "Đang bảo vệ", "sh_off": "Đang tắt", "sh_pending": "Chưa áp dụng", "sh_since": "từ", "sh_mode": "Chế độ", "sh_mode_normal": "Bình thường", "sh_mode_attack": "Đang bị tấn công", "sh_mode_hint": "Chế độ đang bị tấn công dùng giới hạn chặt hơn ở cột bên phải. Chuyển lại khi hết tấn công.", "sh_dropped": "Gói tin đã chặn", "sh_dropped_s": "kể từ khi bật lá chắn", "sh_by_kind": "Đã chặn theo loại", "sh_c_banned": "bị cấm", "sh_c_malformed": "dị dạng", "sh_c_syn": "SYN", "sh_c_conn": "kết nối", "sh_c_udp": "UDP", "sh_conntrack": "Bảng kết nối", "sh_banned_n": "Địa chỉ bị cấm", "sh_tracking": "đang theo dõi", "sh_control": "Điều khiển", "sh_enable": "Bật lá chắn L4", "sh_enable_hint": "Chỉ áp dụng cho các cổng của ProxVN. Địa chỉ của Cloudflare không bao giờ bị giới hạn trên cổng 443.", "sh_allow": "Luôn cho phép (IP hoặc CIDR)", "sh_allow_hint": "Mỗi dòng một địa chỉ: văn phòng, hệ thống giám sát, edge của NovaWAF. Không bao giờ bị giới hạn hay chặn.", "sh_ports_tcp": "Cổng TCP được bảo vệ", "sh_ports_client": "Cổng client", "sh_ports_udp": "Cổng UDP được bảo vệ", "sh_ports_skip": "Cổng bỏ qua (dịch vụ khác)", "sh_limits": "Giới hạn cho mỗi địa chỉ nguồn", "sh_limits_hint": "Nguồn IPv6 được tính theo dải /64. Giới hạn cổng client cao hơn vì client ProxVN mở một kết nối cho mỗi luồng.", "sh_syn_rate": "Kết nối TCP mới / giây", "sh_syn_burst": "TCP tăng đột biến", "sh_conn_max": "Kết nối TCP đang mở", "sh_client_rate": "Cổng client: kết nối mới / giây", "sh_client_burst": "Cổng client: tăng đột biến", "sh_client_conns": "Cổng client: kết nối đang mở", "sh_udp_rate": "Gói UDP / giây", "sh_udp_burst": "UDP tăng đột biến", "sh_feed": "Nguồn danh sách chặn", "sh_feed_hint": "Tùy chọn: danh sách địa chỉ (mỗi dòng một IP hoặc CIDR) được tải mỗi 10 phút và chặn trong nhân, ví dụ từ honeypot của bạn. Dải mạng nội bộ bị bỏ qua.", "sh_feed_url": "Địa chỉ nguồn (https)", "sh_feed_token": "Token truy cập (không bắt buộc)", "sh_feed_enable": "Dùng nguồn này", "sh_feed_last": "Cập nhật gần nhất", "sh_feed_entries": "địa chỉ", "sh_feed_refresh": "Tải ngay", "sh_feed_ok": "Đã tải nguồn: {n} địa chỉ", "sh_save_hint": "Lưu là áp dụng luật ngay.", "sh_confirm_on": "Bật lá chắn L4?", "sh_confirm_on_d": "Luật được áp dụng ngay cho các cổng tunnel. Nếu bạn thử nghiệm với nhiều kết nối từ một máy, hãy thêm địa chỉ của mình vào danh sách cho phép trước.", "sh_enable_btn": "Bật", "lk_sub": "Liên kết ProxVN với NovaWAF để website được bảo vệ đi tới máy chủ gốc qua tunnel ẩn và ứng dụng L4 có cổng cố định được bảo vệ. Nếu liên kết dừng, mỗi sản phẩm vẫn chạy độc lập.", "lk_state": "Trạng thái liên kết", "lk_mode": "Chế độ liên kết", "lk_mode_active": "Đang hoạt động", "lk_mode_paused": "Tạm dừng", "lk_mode_revoking": "Đang ngắt", "lk_mode_off": "Đã tắt", "lk_mode_active_d": "NovaWAF được tạo và thay đổi dịch vụ.", "lk_mode_paused_d": "Dịch vụ vẫn chạy, không nhận thay đổi.", "lk_mode_revoking_d": "Dịch vụ vẫn chạy tới hết thời gian chờ, sau đó bị tạm ngưng (không xóa).", "lk_mode_off_d": "Mọi dịch vụ liên kết bị tạm ngưng ngay; bật lại liên kết sẽ khôi phục nguyên trạng.", "lk_revoke_at": "tạm ngưng lúc", "lk_last_call": "lần gọi gần nhất", "lk_never": "chưa kết nối lần nào", "lk_origins": "Máy chủ gốc được bảo vệ", "lk_origins_s": "tunnel ẩn cho website", "lk_apps": "Ứng dụng L4", "lk_apps_s": "cổng cố định được bảo vệ", "lk_suspended": "Đang tạm ngưng", "lk_control": "Cài đặt", "lk_peer": "Địa chỉ NovaWAF", "lk_peer_hint": "Để tham chiếu và gửi thông báo, ví dụ https://novawaf.tech", "lk_grace": "Thời gian chờ (ngày)", "lk_grace_hint": "Dùng khi chọn Đang ngắt. Từ 0 đến 90.", "lk_key": "Khóa liên kết", "lk_key_cur": "Khóa hiện tại", "lk_key_none": "chưa tạo", "lk_key_prev": "Khóa cũ còn hiệu lực tới", "lk_tls": "Chuyển tiếp cổng 443", "lk_tls_off": "chưa cấu hình", "lk_api": "API liên kết", "lk_key_hint": "Dán khóa vào trang quản trị NovaWAF. Khóa mới thay khóa cũ; khóa cũ vẫn dùng được 24 giờ để không gián đoạn.", "lk_key_rotate": "Thay khóa", "lk_key_make": "Tạo khóa", "lk_key_rotate_d": "Khóa hiện tại hết hiệu lực sau 24 giờ. Hãy cập nhật khóa mới vào NovaWAF trước thời điểm đó.", "lk_key_once": "Sao chép khóa ngay. Khóa chỉ hiện một lần.", "lk_confirm_off": "Tắt liên kết ngay?", "lk_confirm_off_d": "Mọi máy chủ gốc và ứng dụng L4 liên kết bị tạm ngưng ngay. Không có gì bị xóa.", "lk_confirm_revoke": "Bắt đầu ngắt liên kết?", "lk_confirm_revoke_d": "Dịch vụ liên kết vẫn chạy thêm {d} ngày rồi bị tạm ngưng. Có thể hủy bằng cách chọn lại Đang hoạt động."}]].forEach(function (entry) { var d = DICT[entry[0]]; Object.keys(entry[1]).forEach(function (k) { if (!(k in d)) d[k] = entry[1][k]; }); });
  function t(k) { return (DICT[lang] && DICT[lang][k]) || DICT.en[k] || k; }
  document.documentElement.lang = lang;
  var theme = store.get("pv-theme");
  if (theme === "light" || theme === "dark") document.documentElement.setAttribute("data-theme", theme);

  // ------------------------------------------------------------------ utils
  var app = document.getElementById("app");
  function esc(s) { return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]; }); }
  function ic(n) { return '<svg aria-hidden="true"><use href="/assets/img/icons.svg?v=8#' + n + '"/></svg>'; }
  function bytes(n) {
    n = Number(n) || 0;
    var u = ["B", "KB", "MB", "GB", "TB"], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i === 0 ? Math.round(n) : n.toFixed(n < 10 ? 2 : 1)) + " " + u[i];
  }
  function rate(n) { return bytes(n) + "/s"; }
  function dur(s) {
    s = Math.max(0, Math.floor(s || 0));
    var d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60);
    if (d) return d + "d " + h + "h";
    if (h) return h + "h " + m + "m";
    if (m) return m + "m " + (s % 60) + "s";
    return s + "s";
  }
  function since(unix) { return dur(Date.now() / 1000 - unix); }
  function date(v) { if (!v) return t("na"); var d = new Date(v); return isNaN(d) ? esc(v) : d.toLocaleString(lang === "vi" ? "vi-VN" : "en-GB"); }
  function pct(a, b) { return b > 0 ? Math.min(100, Math.round(a / b * 100)) : 0; }
  function pagerControls(page, pages, attr) {
    attr = attr || "data-go-page";
    if (pages <= 1) return "<span>" + t("page") + " " + page + " / " + pages + "</span><div></div>";
    var nums = [], seen = {};
    [1, page - 1, page, page + 1, pages].forEach(function (n) { if (n >= 1 && n <= pages && !seen[n]) { seen[n] = true; nums.push(n); } });
    nums.sort(function (a, b) { return a - b; });
    var html = "<span>" + t("page") + " " + page + " / " + pages + "</span><div class=\"toolbar\">";
    html += '<button type="button" class="btn btn-ghost btn-sm" ' + attr + '="' + (page - 1) + '"' + (page <= 1 ? " disabled" : "") + ">" + t("previous") + "</button>";
    for (var i = 0; i < nums.length; i++) {
      if (i > 0 && nums[i] - nums[i - 1] > 1) html += '<span class="muted">…</span>';
      var n = nums[i];
      html += '<button type="button" class="btn ' + (n === page ? "btn-primary" : "btn-ghost") + ' btn-sm" ' + attr + '="' + n + '"' + (n === page ? ' aria-current="page" disabled' : "") + ">" + n + "</button>";
    }
    html += '<button type="button" class="btn btn-ghost btn-sm" ' + attr + '="' + (page + 1) + '"' + (page >= pages ? " disabled" : "") + ">" + t("next") + "</button></div>";
    return html;
  }
  function toast(msg, bad) {
    if (!msg) return;
    var el = document.createElement("div"); el.className = "toast"; el.textContent = msg;
    el.setAttribute("role", "status");
    if (bad) el.style.background = "var(--err)";
    document.body.appendChild(el); requestAnimationFrame(function () { el.classList.add("show"); });
    setTimeout(function () { el.classList.remove("show"); setTimeout(function () { el.remove(); }, 300); }, 2200);
  }
  function copy(text) {
    var done = function () { toast(t("copied")); };
    var fallback = function () {
      var ta = document.createElement("textarea"); ta.value = text; ta.setAttribute("readonly", ""); ta.style.position = "fixed"; ta.style.opacity = "0"; document.body.appendChild(ta); ta.select();
      var copied = false; try { copied = document.execCommand("copy"); } catch (e) {} ta.remove();
      if (copied) done(); else toast(lang === "vi" ? "Không thể sao chép. Hãy chọn và chép nội dung thủ công." : "Could not copy. Select and copy the text manually.", true);
    };
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text).then(done, fallback);
    fallback();
  }

  function validateNewPassword(input) {
    var value = input.value || "";
    var valid = !value || (Array.from(value).length >= 8 && new Blob([value]).size <= 72);
    input.setCustomValidity(valid ? "" : (lang === "vi" ? "Mật khẩu cần ít nhất 8 ký tự và không quá 72 byte UTF-8." : "Use at least 8 characters and at most 72 UTF-8 bytes."));
    return valid;
  }
  // Match bcrypt's byte limit and the API's Unicode character minimum.
  document.addEventListener("input", function (event) {
    if (event.target.matches('input[autocomplete="new-password"]')) validateNewPassword(event.target);
  });
  document.addEventListener("submit", function (event) {
    var input = event.target.querySelector('input[autocomplete="new-password"]');
    if (!input) return;
    var username = event.target.querySelector('input[name="username"]');
    if (username) { username.pattern = "(?:[A-Za-z0-9._]|-){3,50}"; username.maxLength = 50; }
    validateNewPassword(input);
    if (!event.target.reportValidity()) { event.preventDefault(); event.stopImmediatePropagation(); }
  }, true);
  function runAction(button, task) {
    if (button.disabled) return;
    button.disabled = true;
    return Promise.resolve().then(task).catch(function (error) { toast(error.message, true); }).then(function () { button.disabled = false; });
  }
  function loadError(container, error, retry) {
    if (!container || !container.isConnected || !error.message) return;
    container.innerHTML = '<div class="empty" role="alert"><b>' + esc(error.message) + '</b><button type="button" class="btn btn-ghost btn-sm">' + t("retry") + '</button></div>';
    container.querySelector("button").addEventListener("click", retry);
  }

  // Only an expiry is persisted; no account name or email is stored here.
  var verificationUntil = Math.min(Number(store.get("pv-verification-until")) || 0, Date.now() + 60000);
  function verificationRemaining() { return Math.max(0, Math.ceil((verificationUntil - Date.now()) / 1000)); }
  function startVerificationCooldown() {
    verificationUntil = Date.now() + 60000;
    store.set("pv-verification-until", verificationUntil);
  }
  function bindVerificationResend(button, status, request) {
    var busy = false;
    function paint() {
      var remaining = verificationRemaining();
      button.disabled = busy || remaining > 0 || button.dataset.unavailable === "true";
      button.textContent = remaining > 0 ? t("resend_wait").replace("{seconds}", remaining) : t("resend_verification");
    }
    paint();
    var timer = setInterval(function () {
      if (!button.isConnected) { clearInterval(timer); return; }
      paint();
    }, 1000);
    button.addEventListener("click", function () {
      if (busy || verificationRemaining() || button.dataset.unavailable === "true") return;
      var task = request();
      if (!task) return;
      busy = true; paint(); status.textContent = "";
      Promise.resolve(task).then(function () {
        startVerificationCooldown(); status.textContent = t("resend_sent");
      }).catch(function (error) {
        if (error.status === 429) {
          startVerificationCooldown(); status.textContent = t("resend_wait").replace("{seconds}", 60);
        } else status.textContent = error.message;
      }).then(function () { busy = false; paint(); });
    });
    return paint;
  }

  // ------------------------------------------------------------------ API
  var token = store.get("pv-token");
  var me = null;
  var avatarObjectURL = null;
  var pub = { allow_registration: false };
  var renderVersion = 0;
  function api(method, path, body, timeoutMS) {
    var version = renderVersion, requestToken = token;
    var controller = typeof AbortController !== "undefined" ? new AbortController() : null;
    var timeout = controller ? setTimeout(function () { controller.abort(); }, timeoutMS || 20000) : null;
    var opt = { method: method, headers: { "Accept": "application/json" }, credentials: "same-origin" };
    if (controller) opt.signal = controller.signal;
    if (token) opt.headers.Authorization = "Bearer " + token;
    opt.headers["X-Lang"] = lang;
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        // Responses from a previous route/session must never paint the new view.
        if (version !== renderVersion || requestToken !== token) throw new Error("");
        if (r.status === 401 && token && path.indexOf("/api/auth/") !== 0) { logout(true); throw new Error(t("session_exp")); }
        if (!r.ok || j.success === false) {
          var failure = new Error(j.error || (t("err_generic") + " (" + r.status + ")"));
          failure.code = j.code || "";
          failure.status = r.status;
          if (failure.code === "verification_unavailable") failure.message = t("verification_unavailable");
          if (failure.code === "verification_request_limited") failure.message = t("resend_wait").replace("{seconds}", 60);
          if (failure.code === "email_not_verified") {
            failure.message = t("email_not_verified");
            if (token && path.indexOf("/api/auth/") !== 0) {
              if (me) me.email_verification_blocked = true;
              if (route().indexOf("account") !== 0) location.hash = "#/account";
            }
          }
          throw failure;
        }
        return j.data !== undefined ? j.data : j;
      });
    }, function (error) { throw new Error(version !== renderVersion || requestToken !== token ? "" : t(error && error.name === "AbortError" ? "err_timeout" : "err_net")); }).then(function (result) {
      clearTimeout(timeout); return result;
    }, function (err) { clearTimeout(timeout); throw err; });
  }
  // Private binary endpoints must use the authenticated fetch path. A plain
  // <img src> cannot attach the bearer token, so profile images are painted
  // from short-lived object URLs and revoked whenever they are replaced.
  function apiBlob(method, path, body, timeoutMS) {
    var version = renderVersion, requestToken = token;
    var controller = typeof AbortController !== "undefined" ? new AbortController() : null;
    var timeout = controller ? setTimeout(function () { controller.abort(); }, timeoutMS || 20000) : null;
    var opt = { method: method, headers: { "Accept": "application/json, image/jpeg, image/png" }, credentials: "same-origin" };
    if (controller) opt.signal = controller.signal;
    if (token) opt.headers.Authorization = "Bearer " + token;
    opt.headers["X-Lang"] = lang;
    if (body !== undefined) opt.body = body;
    return fetch(path, opt).then(function (r) {
      return r.blob().then(function (blob) {
        if (version !== renderVersion || requestToken !== token) throw new Error("");
        if (r.status === 401 && token && path.indexOf("/api/auth/") !== 0) { logout(true); throw new Error(t("session_exp")); }
        if (!r.ok) {
          return blob.text().then(function (raw) {
            var message = t("err_generic") + " (" + r.status + ")";
            try { var parsed = JSON.parse(raw); if (parsed.error) message = parsed.error; } catch (e) {}
            var failure = new Error(message); failure.status = r.status; throw failure;
          });
        }
        return { blob: blob, headers: r.headers };
      });
    }, function (error) { throw new Error(version !== renderVersion || requestToken !== token ? "" : t(error && error.name === "AbortError" ? "err_timeout" : "err_net")); }).then(function (result) {
      clearTimeout(timeout); return result;
    }, function (err) { clearTimeout(timeout); throw err; });
  }
  function logout(expired) {
    token = null; me = null; snapshot = null; store.set("pv-token", null); stopLive();
    if (avatarObjectURL) { try { URL.revokeObjectURL(avatarObjectURL); } catch (e) {} avatarObjectURL = null; }
    avatarSource = null;
    if (expired) toast(t("session_exp"), true);
    location.hash = "#/login"; render();
  }

  // ------------------------------------------------------------------ modal
  var openModals = [];
  function modal(html, onMount, onClose) {
    var previousFocus = document.activeElement, closed = false;
    var bg = document.createElement("div"); bg.className = "modal-bg";
    bg.innerHTML = '<div class="modal" role="dialog" aria-modal="true">' + html + "</div>";
    document.body.appendChild(bg);
    document.body.classList.add("modal-open");
    var close = function (confirmed) {
      if (closed) return; closed = true;
      bg.remove(); document.removeEventListener("keydown", onKey);
      openModals.splice(openModals.indexOf(close), 1);
      if (!openModals.length) document.body.classList.remove("modal-open");
      if (previousFocus && previousFocus.isConnected) previousFocus.focus();
      if (onClose) onClose(confirmed === true);
    };
    openModals.push(close);
    var onKey = function (e) {
      if (openModals[openModals.length - 1] !== close) return;
      if (e.key === "Escape") { e.preventDefault(); close(); }
      if (e.key === "Tab") {
        var focusable = Array.prototype.filter.call(bg.querySelectorAll('button, [href], input, select, textarea, [tabindex="0"]'), function (node) { return !node.disabled && node.offsetParent !== null; });
        if (!focusable.length) return;
        var first = focusable[0], last = focusable[focusable.length - 1];
        if (e.shiftKey && (document.activeElement === first || !bg.contains(document.activeElement))) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && (document.activeElement === last || !bg.contains(document.activeElement))) { e.preventDefault(); first.focus(); }
      }
    };
    document.addEventListener("keydown", onKey);
    bg.addEventListener("click", function (e) { if (e.target === bg || e.target.closest("[data-close]")) close(); });
    if (onMount) onMount(bg, close);
    var heading = bg.querySelector("h3"); if (heading) { heading.id = "dialog-title-" + openModals.length; bg.firstElementChild.setAttribute("aria-labelledby", heading.id); }
    var f = bg.querySelector("input,select,button.btn-primary"); if (f) f.focus();
    return close;
  }
  function confirmBox(title, desc, label, danger) {
    return new Promise(function (res) {
      modal('<h3>' + esc(title) + '</h3><p>' + esc(desc) + '</p><div class="row"><button class="btn btn-ghost" data-close>' + t("cancel") + '</button><button class="btn ' + (danger ? "btn-danger" : "btn-primary") + '" data-ok>' + esc(label || t("confirm")) + '</button></div>',
        function (root, close) { root.querySelector("[data-ok]").addEventListener("click", function () { close(true); }); }, res);
    });
  }

  // ------------------------------------------------------------------ live data (admin)
  var ws = null, wsTimer = null, snapshot = null, liveListeners = [], pollTimer = null, currentPaint = null;
  var livePollTimer = null, livePollBusy = false, lastSnapshotAt = 0;
  var resizeFrame;
  window.addEventListener("resize", function () {
    cancelAnimationFrame(resizeFrame); resizeFrame = requestAnimationFrame(function () { if (window.innerWidth >= 1000) setMenu(false); if (currentPaint) currentPaint(); });
    if (window.innerWidth >= 1000) setMenu(false);
  });
  function startLive() {
    if (!token || !me || me.role !== "admin") return;
    if (!livePollTimer) livePollTimer = setInterval(pollLive, 6000);
    pollLive();
    if (ws) return;
    var proto = location.protocol === "https:" ? "wss:" : "ws:", liveToken = token;
    try { ws = new WebSocket(proto + "//" + location.host + "/api/admin/ws?token=" + encodeURIComponent(token)); } catch (e) { wsTimer = setTimeout(startLive, 6000); return; }
    ws.onmessage = function (ev) {
      if (liveToken !== token || !me || me.role !== "admin") return;
      var value; try { value = JSON.parse(ev.data); } catch (e) { return; }
      if (!value || !value.overview || !Array.isArray(value.tunnels)) return;
      lastSnapshotAt = Date.now(); publishSnapshot(value, true);
    };
    ws.onclose = function () {
      ws = null;
      var l = document.querySelector("[data-live]"); if (l) l.innerHTML = '<span class="dot off"></span>' + t("offline");
      if (token && me && me.role === "admin") wsTimer = setTimeout(startLive, 3000);
    };
  }
  function publishSnapshot(value, realtime) {
    snapshot = value;
    liveListeners.forEach(function (fn) { fn(snapshot); });
    var label = document.querySelector("[data-live]");
    if (label) label.innerHTML = '<span class="dot"></span>' + (realtime ? t("live") : lang === "vi" ? "Cập nhật mỗi 6 giây" : "Updates every 6 seconds");
  }
  function pollLive() {
    if (livePollBusy || !token || !me || me.role !== "admin" || (route() !== "system" && route() !== "all") || Date.now() - lastSnapshotAt < 6000) return;
    var version = renderVersion;
    livePollBusy = true;
    Promise.all([api("GET", "/api/admin/overview"), api("GET", "/api/admin/tunnels")]).then(function (data) { publishSnapshot({ overview: data[0], tunnels: data[1] || [] }, false); }).catch(function () {}).then(function () { livePollBusy = false; if (version !== renderVersion) pollLive(); });
  }
  function stopLive() { clearTimeout(wsTimer); clearInterval(livePollTimer); livePollTimer = null; lastSnapshotAt = 0; if (ws) { ws.onclose = null; ws.close(); ws = null; } liveListeners = []; clearInterval(pollTimer); }
  function onLive(fn) { liveListeners.push(fn); if (snapshot) fn(snapshot); }

  // ------------------------------------------------------------------ charts
  function drawChart(canvas, series, opts) {
    var dpr = window.devicePixelRatio || 1, w = canvas.clientWidth, h = canvas.clientHeight;
    if (!w || !h) return;
    canvas.width = w * dpr; canvas.height = h * dpr;
    var c = canvas.getContext("2d"); if (!c) return; c.scale(dpr, dpr); c.clearRect(0, 0, w, h);
    var css = getComputedStyle(document.documentElement);
    var grid = css.getPropertyValue("--border").trim(), mut = css.getPropertyValue("--muted").trim();
    var max = 0, n = 0;
    series.forEach(function (s) { s.data.forEach(function (v) { if (v > max) max = v; }); n = Math.max(n, s.data.length); });
    if (max <= 0) max = 1;
    var padL = 64, padB = 18, padT = 8, iw = w - padL - 8, ih = h - padB - padT;
    c.font = "11px " + css.getPropertyValue("--mono"); c.fillStyle = mut; c.strokeStyle = grid; c.lineWidth = 1;
    for (var g = 0; g <= 3; g++) {
      var y = padT + ih - ih * g / 3;
      c.beginPath(); c.moveTo(padL, y + .5); c.lineTo(w - 8, y + .5); c.stroke();
      c.fillText(opts.fmt(max * g / 3), 4, y + 4);
    }
    series.forEach(function (s) {
      if (s.data.length < 2) return;
      c.beginPath(); c.lineWidth = 2; c.strokeStyle = s.color; c.lineJoin = "round";
      c.setLineDash(s.dashed ? [5, 4] : []);
      s.data.forEach(function (v, i) {
        var x = padL + iw * (i + (n - s.data.length)) / Math.max(1, n - 1), y = padT + ih - ih * v / max;
        if (i === 0) c.moveTo(x, y); else c.lineTo(x, y);
      });
      c.stroke();
      c.lineTo(padL + iw, padT + ih); c.lineTo(padL + iw * (n - s.data.length) / Math.max(1, n - 1), padT + ih); c.closePath();
      c.globalAlpha = .05; c.fillStyle = s.color; c.fill(); c.globalAlpha = 1;
    });
    c.setLineDash([]);
  }

  // ------------------------------------------------------------------ routing & shell
  var USER_NAV = [["home", "gauge", "nav_home"], ["tunnels", "link", "nav_tunnels"], ["subdomains", "globe", "nav_subdomains"], ["account", "lock", "nav_account"]];
  var ADMIN_NAV = [["system", "gauge", "nav_system"], ["all", "link", "nav_all"], ["activity", "activity", "nav_activity"], ["users", "users", "nav_users"], ["security", "ban", "nav_security"], ["shield", "shield", "nav_shield"], ["link", "plug", "nav_link"], ["connection", "server", "nav_connection"], ["posts", "book", "nav_posts"], ["site", "megaphone", "nav_site"]];
  function route() { return (location.hash.replace(/^#\/?/, "") || "").split("?")[0]; }
  window.addEventListener("hashchange", render);

  // Keep the actual editor mounted until its administrator chooses to discard.
  var postEditorGuard = null, postDiscardPending = false;
  function leavePostEditor(next) {
    if (!postEditorGuard || !postEditorGuard.dirty()) { postEditorGuard = null; next(); return; }
    if (postDiscardPending) return;
    postDiscardPending = true;
    confirmBox(t("post_unsaved_q"), t("post_unsaved_d"), t("post_discard"), true).then(function (ok) {
      postDiscardPending = false;
      if (ok) { postEditorGuard.clear(); postEditorGuard = null; next(); }
    });
  }
  document.addEventListener("click", function (event) {
    if (!postEditorGuard || !postEditorGuard.dirty() || event.defaultPrevented) return;
    var link = event.target.closest("a[href]"), action = event.target.closest('[data-act="lang"], [data-act="logout"]');
    if (link && (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || link.target === "_blank" || link.hasAttribute("download") || link.classList.contains("skip-content"))) return;
    var href = link && link.getAttribute("href");
    if (!action && (!href || href === location.hash || href === "#" || link.closest("#post-errors"))) return;
    event.preventDefault(); event.stopImmediatePropagation();
    leavePostEditor(function () {
      if (action && action.getAttribute("data-act") === "logout") logout(false);
      else if (action) { lang = lang === "vi" ? "en" : "vi"; store.set("pv-lang", lang); document.documentElement.lang = lang; render(); }
      else location.href = href;
    });
  }, true);

  function shell(view, title, inner) {
    var nav = '<div class="side-brand"><a class="brand" href="/"><img class="brand-mark" src="/assets/img/logo.svg?v=__VERSION__-mono20261201" width="32" height="32" alt=""> ProxVN <span class="role">Console</span></a><button type="button" class="icon-btn side-close" data-act="close-menu" aria-label="' + t("navigation_close") + '">' + ic("x") + '</button></div>';
    nav += '<nav class="side-nav" aria-label="' + t("g_me") + '"><p class="nav-group">' + t("g_me") + "</p>" + USER_NAV.filter(function (n) { return !me.email_verification_blocked || n[0] === "account"; }).map(function (n) { return '<a href="#/' + n[0] + '" class="' + (view === n[0] ? "active" : "") + '">' + ic(n[1]) + '<span>' + t(n[2]) + "</span></a>"; }).join("") + '</nav>';
    if (me.role === "admin") nav += '<nav class="side-nav" aria-label="' + t("g_admin") + '"><p class="nav-group">' + t("g_admin") + "</p>" + ADMIN_NAV.map(function (n) { return '<a href="#/' + n[0] + '" class="' + (view === n[0] ? "active" : "") + '">' + ic(n[1]) + '<span>' + t(n[2]) + "</span></a>"; }).join("") + '</nav>';
    nav += '<div class="grow"></div><div class="side-footer"><a href="/' + (lang === "vi" ? 'vi/' : '') + '">' + ic("arrow") + t("back_site") + '</a><button type="button" class="side-action" data-act="logout">' + ic("logout") + t("logout") + "</button></div>";
    app.innerHTML =
      '<a class="skip-content" href="#view">' + t("skip_content") + '</a><div class="shell"><aside class="side" id="side" aria-label="ProxVN Console">' + nav + '</aside><div class="scrim" id="scrim"></div><div class="main-region">' +
      '<header class="topbar"><button type="button" class="icon-btn menu-btn" data-act="menu" aria-label="' + t("menu") + '" aria-controls="side" aria-expanded="false">' + ic("menu") + '</button><div class="topbar-location"><span class="workspace-caption">' + t(ADMIN_NAV.some(function (n) { return n[0] === view; }) ? "g_admin" : "g_me") + '</span><span class="topbar-title">' + esc(title) + '</span></div><div class="spacer"></div>' +
      '<button type="button" class="icon-btn lang-btn" data-act="lang" aria-label="' + t("lang") + '" title="' + t("lang") + '">' + (lang === "vi" ? "EN" : "VI") + '</button>' +
      '<button type="button" class="icon-btn" data-act="theme" aria-label="' + t("switch_theme") + '" aria-pressed="' + (document.documentElement.getAttribute("data-theme") === "dark") + '">' + ic("moon") + '</button>' +
      '<a class="user-chip" href="#/account" aria-label="' + esc(t("nav_account")) + '" title="' + esc(t("nav_account")) + '"><span class="avatar" data-avatar="placeholder">' + esc((me.display_name || me.username || "??").slice(0, 2)) + '</span><span class="uname" title="' + esc(me.username) + '">' + esc(me.display_name || me.username) + '</span><span class="role ' + esc(me.role) + '">' + esc(me.role) + "</span></a></header>" +
      '<main class="content" id="view" tabindex="-1">' + inner + "</main></div></div>";
    var active = document.querySelector(".side a.active"); if (active) active.setAttribute("aria-current", "page");
    paintIdentity();
  }

  function paintIdentity() {
    var initials = ((me && (me.display_name || me.username)) || "??").slice(0, 2);
    document.querySelectorAll(".user-chip .avatar, #profile-avatar").forEach(function (el) {
      if (avatarObjectURL) {
        el.textContent = "";
        el.style.backgroundImage = "url(\"" + avatarObjectURL.replace(/([\\\\"'])/g, "\\\\$1") + "\")";
        el.classList.add("avatar-image");
        el.dataset.avatar = "loaded";
      } else {
        el.style.backgroundImage = "";
        el.classList.remove("avatar-image");
        el.dataset.avatar = "placeholder";
        el.textContent = initials;
      }
    });
    document.querySelectorAll(".user-chip .uname").forEach(function (el) { el.textContent = (me && (me.display_name || me.username)) || ""; el.title = (me && me.username) || ""; });
    var remove = document.getElementById("avatar-remove");
    if (remove) remove.disabled = !avatarObjectURL;
  }

  function replaceAvatarObjectURL(url) {
    if (avatarObjectURL) { try { URL.revokeObjectURL(avatarObjectURL); } catch (e) {} }
    avatarObjectURL = url || null;
    paintIdentity();
  }

  // The avatar belongs to the session, not to one view: it is fetched once per
  // source (re-fetched after an upload), survives navigation and is painted on
  // every page. A response for a previous login is discarded.
  var avatarSource = null;
  function loadAvatarPreview(url) {
    if (!url) { avatarSource = null; replaceAvatarObjectURL(null); return Promise.resolve(); }
    if (url === avatarSource && avatarObjectURL) { paintIdentity(); return Promise.resolve(); }
    var requestToken = token;
    return fetch(url + (url.indexOf("?") >= 0 ? "&" : "?") + "v=" + Date.now(), { headers: { Authorization: "Bearer " + token, Accept: "image/jpeg, image/png" }, credentials: "same-origin" })
      .then(function (r) { if (!r.ok) throw new Error(String(r.status)); return r.blob(); })
      .then(function (blob) { if (requestToken !== token) return; avatarSource = url; replaceAvatarObjectURL(URL.createObjectURL(blob)); })
      .catch(function () { if (requestToken === token) { avatarSource = null; replaceAvatarObjectURL(null); } });
  }

  function setMenu(open) {
    var side = document.getElementById("side"), scrim = document.getElementById("scrim"), button = document.querySelector('[data-act="menu"]');
    if (!side || !scrim || !button) return;
    side.classList.toggle("open", open); scrim.classList.toggle("open", open); button.setAttribute("aria-expanded", open ? "true" : "false");
    document.body.classList.toggle("menu-open", open);
    var main = document.querySelector(".main-region");
    if (main && "inert" in main) main.inert = open;
    if (open) { var first = side.querySelector(".side-close"); if (first) first.focus(); }
  }

  document.addEventListener("click", function (e) {
    var a = e.target.closest("[data-act]");
    if (!a) return;
    var act = a.getAttribute("data-act");
    if (act === "logout") { e.preventDefault(); logout(false); }
    else if (act === "menu") setMenu(!document.getElementById("side").classList.contains("open"));
    else if (act === "close-menu") { setMenu(false); var menuButton = document.querySelector('[data-act="menu"]'); if (menuButton) menuButton.focus(); }
    else if (act === "lang") { lang = lang === "vi" ? "en" : "vi"; store.set("pv-lang", lang); document.documentElement.lang = lang; render(); }
    else if (act === "theme") {
      var cur = document.documentElement.getAttribute("data-theme") || "light";
      var next = cur === "dark" ? "light" : "dark"; document.documentElement.setAttribute("data-theme", next); store.set("pv-theme", next);
      document.querySelectorAll('[data-act="theme"]').forEach(function (button) { button.setAttribute("aria-pressed", next === "dark" ? "true" : "false"); });
      if (currentPaint) currentPaint();
    } else if (act === "copy") { copy(a.getAttribute("data-text") || ""); }
  });
  document.addEventListener("click", function (e) { if (e.target.id === "scrim" || e.target.closest(".side a")) setMenu(false); });
  document.addEventListener("keydown", function (e) {
    if (!document.body.classList.contains("menu-open")) return;
    if (e.key === "Escape") { setMenu(false); var b = document.querySelector('[data-act="menu"]'); if (b) b.focus(); }
    if (e.key === "Tab") {
      var side = document.getElementById("side"), links = side ? side.querySelectorAll("a[href], button:not([disabled])") : [];
      if (!links.length) return;
      if (e.shiftKey && (document.activeElement === links[0] || !side.contains(document.activeElement))) { e.preventDefault(); links[links.length - 1].focus(); }
      else if (!e.shiftKey && (document.activeElement === links[links.length - 1] || !side.contains(document.activeElement))) { e.preventDefault(); links[0].focus(); }
    }
  });
  window.addEventListener("beforeunload", function (event) { if (document.querySelector('form[data-dirty="true"]')) { event.preventDefault(); event.returnValue = ""; } });
  document.addEventListener("click", function (event) {
    var skip = event.target.closest(".skip-content"); if (!skip) return;
    event.preventDefault(); var main = document.getElementById("view"); if (main) { main.focus(); main.scrollIntoView({ block: "start" }); }
  });

  // ------------------------------------------------------------------ auth views
  function authFrame(title, sub, inner) {
    return '<div class="auth"><div class="auth-card"><a class="brand" href="/"><img class="brand-mark" src="/assets/img/logo.svg?v=__VERSION__-mono20261201" width="36" height="36" alt=""> ProxVN <span class="role">Console</span></a><h1>' + esc(title) + '</h1>' + (sub ? '<p class="sub">' + esc(sub) + '</p>' : '') + inner + '<div class="auth-tools"><a href="/' + (lang === "vi" ? 'vi/' : '') + '">' + t("auth_back_site") + '</a><span><button type="button" class="icon-btn lang-btn" data-act="lang" aria-label="' + t("lang") + '">' + (lang === "vi" ? "EN" : "VI") + '</button> <button type="button" class="icon-btn" data-act="theme" aria-label="' + t("switch_theme") + '">' + ic("moon") + '</button></span></div></div></div>';
  }

  function hashParam(name) {
    var q = location.hash.indexOf("?");
    if (q < 0) return "";
    try { return new URLSearchParams(location.hash.slice(q + 1)).get(name) || ""; } catch (e) { return ""; }
  }

  function focusAfterPaint(el) {
    if (!el || typeof el.focus !== "function") return;
    if (document.readyState === "complete") {
      if (typeof requestAnimationFrame === "function") requestAnimationFrame(function () { if (el.isConnected) el.focus(); });
      else el.focus();
      return;
    }
    window.addEventListener("load", function () { if (el.isConnected) el.focus(); }, { once: true });
  }

  function renderForgotPassword() {
    app.innerHTML = authFrame(t("forgot_title"), t("forgot_sub"), '<form id="forgot-form" novalidate><div class="field"><label for="forgot-email">' + t("email") + '</label><input id="forgot-email" name="email" type="email" autocomplete="email" required maxlength="254"></div><div id="auth-message" class="err" role="status"></div><button class="btn btn-primary btn-block" type="submit">' + t("send_reset") + '</button><p class="auth-switch"><a href="#/login">' + t("auth_back_signin") + '</a></p></form>');
    var form = document.getElementById("forgot-form"), button = form.querySelector('button[type="submit"]');
    focusAfterPaint(form.querySelector("#forgot-email"));
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      if (!form.reportValidity()) return;
      button.disabled = true;
      api("POST", "/api/auth/forgot-password", { email: form.elements.email.value.trim(), lang: lang }).then(function () {
        form.querySelector("#auth-message").textContent = t("forgot_sent");
      }).catch(function (error) {
        form.querySelector("#auth-message").textContent = error.message;
      }).then(function () { button.disabled = false; });
    });
  }

  function renderResetPassword() {
    var resetToken = hashParam("token");
    app.innerHTML = authFrame(t("reset_title"), t("reset_sub"), '<form id="reset-form" novalidate>' +
      '<div class="field"><label for="reset-password">' + t("new_pw") + '</label><input id="reset-password" name="password" type="password" autocomplete="new-password" required minlength="8" maxlength="72"></div>' +
      '<div class="field"><label for="reset-confirm">' + t("confirm_password") + '</label><input id="reset-confirm" name="confirm" type="password" autocomplete="new-password" required minlength="8" maxlength="72"></div>' +
      '<div id="auth-message" class="err" role="alert"></div><button class="btn btn-primary btn-block" type="submit">' + t("reset_password") + '</button><p class="auth-switch"><a href="#/login">' + t("auth_back_signin") + '</a></p></form>');
    var form = document.getElementById("reset-form"), button = form.querySelector('button[type="submit"]');
    var message = form.querySelector("#auth-message");
    if (!resetToken) { message.textContent = t("reset_failed"); button.disabled = true; return; }
    focusAfterPaint(form.querySelector("#reset-password"));
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var password = form.elements.password.value;
      if (password !== form.elements.confirm.value) {
        message.textContent = t("reset_mismatch"); form.elements.confirm.focus(); return;
      }
      if (!form.reportValidity()) return;
      button.disabled = true;
      api("POST", "/api/auth/reset-password", { token: resetToken, password: password }).then(function () {
        message.className = "muted"; message.textContent = t("reset_ok");
        form.querySelectorAll(".field, button[type=submit]").forEach(function (element) { element.hidden = true; });
      }).catch(function () {
        message.textContent = t("reset_failed"); button.disabled = false;
      });
    });
  }

  function renderVerifyEmail() {
    var verificationToken = hashParam("token");
    app.innerHTML = authFrame(t("verify_title"), "", '<p id="verify-status" class="sub" role="status">' + t("verify_wait") + '</p><p class="auth-switch"><a href="#/login">' + t("auth_back_signin") + '</a></p>');
    var status = document.getElementById("verify-status");
    if (!verificationToken) { status.textContent = t("verify_failed"); return; }
    api("POST", "/api/auth/verify-email", { token: verificationToken }).then(function (result) {
      status.textContent = result.kind === "email_changed" ? t("verify_changed") : t("verify_ok");
    }).catch(function () { status.textContent = t("verify_failed"); });
  }

  function renderAuth(mode) {
    if (mode === "forgot") return renderForgotPassword();
    if (mode === "reset") return renderResetPassword();
    if (mode === "verify") return renderVerifyEmail();
    var reg = mode === "register";
    app.innerHTML = '<div class="auth"><form class="auth-card" novalidate>' +
      '<a class="brand" href="/"><img class="brand-mark" src="/assets/img/logo.svg?v=__VERSION__-mono20261201" width="32" height="32" alt=""> ProxVN</a>' +
      "<h1>" + (reg ? t("signup") : t("signin")) + '</h1><p class="sub">' + (reg ? t("signup_sub") : t("signin_sub")) + "</p>" +
      '<div class="field"><label for="u">' + t(reg ? "username" : "login_id") + '</label><input id="u" name="username" autocomplete="username" required minlength="' + (reg ? 3 : 1) + '" maxlength="' + (reg ? 50 : 254) + '"></div>' +
      (reg ? '<div class="field"><label for="e">' + t("email") + '</label><input id="e" name="email" type="email" autocomplete="email" required maxlength="254"></div>' : "") +
      '<div class="field"><label for="p">' + t("password") + '</label><input id="p" name="password" type="password" autocomplete="' + (reg ? "new-password" : "current-password") + '" required minlength="' + (reg ? 8 : 1) + '"' + (reg ? ' maxlength="72"' : '') + '></div>' +
      '<div class="field"><label for="cap">' + t("captcha_label") + '</label><div class="captcha-row"><img id="cap-img" class="captcha-img" width="180" height="52" alt="' + esc(t("captcha_label")) + '"><button type="button" class="btn btn-ghost btn-sm captcha-refresh" id="cap-refresh">' + esc(t("captcha_refresh")) + '</button></div><input type="hidden" name="captcha_token" id="cap-tok"><input id="cap" name="captcha_answer" autocomplete="off" autocapitalize="characters" spellcheck="false" required maxlength="8" placeholder="' + esc(t("captcha_ph")) + '"></div>' +
      '<div class="err" id="err" role="alert"></div><button class="btn btn-primary btn-block" type="submit">' + (reg ? t("signup") : t("signin")) + "</button>" +
      '<p class="auth-switch">' + (reg ? t("have_account") + ' <a href="#/login">' + t("signin") + "</a>" : (pub.allow_registration ? t("no_account") + ' <a href="#/register">' + t("signup") + "</a>" : t("reg_closed"))) + "</p>" +
      (!reg ? '<p class="auth-switch"><a href="#/forgot">' + t("forgot_password") + '</a></p>' : '') +
      '<div class="verification-actions" id="verification-actions"' + (reg ? ' hidden' : '') + '><p class="hint">' + t("verification_help") + '</p><button type="button" class="btn btn-ghost btn-block" id="resend-verification">' + t("resend_verification") + '</button><p id="resend-status" class="hint" role="status" aria-live="polite"></p></div>' +
      '<div class="auth-tools"><a href="/">' + t("back_site") + '</a><span><button type="button" class="icon-btn lang-btn" data-act="lang">' + (lang === "vi" ? "EN" : "VI") + '</button> <button type="button" class="icon-btn" data-act="theme">' + ic("moon") + "</button></span></div>" +
      "</form></div>";
    var form = app.querySelector("form");
    focusAfterPaint(form.querySelector("#u"));
    function loadCaptcha() {
      var img = form.querySelector("#cap-img"), tok = form.querySelector("#cap-tok"), ans = form.querySelector("#cap"), rbtn = form.querySelector("#cap-refresh");
      if (!img || !tok) return;
      if (rbtn) rbtn.disabled = true;
      api("GET", "/api/auth/captcha").then(function (c) {
        if (!form.isConnected) return;
        tok.value = c.token || "";
        img.src = c.image || "";
        if (ans) ans.value = "";
      }).catch(function () {}).then(function () { if (rbtn) rbtn.disabled = false; });
    }
    loadCaptcha();
    var capBtn = form.querySelector("#cap-refresh");
    if (capBtn) capBtn.addEventListener("click", loadCaptcha);
    var resendButton = form.querySelector("#resend-verification");
    var paintResend = bindVerificationResend(resendButton, form.querySelector("#resend-status"), function () {
      var login = resendButton.dataset.login || form.elements.username.value.trim();
      if (!login) { form.querySelector("#err").textContent = t("auth_enter_login"); form.elements.username.focus(); return; }
      return api("POST", "/api/auth/resend-verification", { login: login });
    });
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      if (!form.reportValidity()) return;
      var d = Object.fromEntries(new FormData(form).entries()), err = form.querySelector("#err"), btn = form.querySelector("button[type=submit]");
      err.textContent = ""; btn.disabled = true;
      d.lang = lang;
      var p = reg ? api("POST", "/api/auth/register", d).then(function (created) {
        if (created && created.verification_required) {
          err.className = "notice notice-warn";
          err.textContent = t("verification_required") + " " + d.email;
          resendButton.dataset.login = d.email;
          form.querySelector("#verification-actions").hidden = false;
          form.querySelector("#verification-actions .hint").textContent = t("email_not_verified");
          ["username", "email", "password"].forEach(function (name) { form.elements[name].disabled = true; });
          btn.disabled = true; btn.textContent = t("account_created");
          startVerificationCooldown(); paintResend();
          return null;
        }
        err.className = "notice";
        err.textContent = t("account_created");
        btn.disabled = true;
        setTimeout(function () { location.hash = "#/login"; }, 900);
        return null;
      }) : (form.dataset.totpChallenge ? api("POST", "/api/auth/login/2fa", { challenge_token: form.dataset.totpChallenge, totp_code: (d.totp_code || "").trim() }) : api("POST", "/api/auth/login", d));
      p.then(function (r) {
        if (!r) return;
        if (r.totp_required && r.challenge_token) {
          form.dataset.totpChallenge = r.challenge_token;
          form.querySelector("h1").textContent = t("twofa_title");
          form.querySelector(".sub").textContent = t("twofa_login_sub");
          form.querySelectorAll(".field").forEach(function (el) { el.remove(); });
          var row = document.createElement("div"); row.className = "field";
          row.innerHTML = '<label for="totp-code">' + t("twofa_code") + '</label><input id="totp-code" name="totp_code" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" required placeholder="000000">';
          form.insertBefore(row, err);
          var sw = form.querySelectorAll(".auth-switch"); sw.forEach(function (el) { el.hidden = true; });
          var va = form.querySelector("#verification-actions"); if (va) va.hidden = true;
          btn.disabled = false; btn.textContent = t("twofa_verify_btn");
          if (!form.querySelector("#twofa-back")) {
            var back = document.createElement("p"); back.className = "auth-switch"; back.id = "twofa-back";
            back.innerHTML = '<a href="#/login" id="twofa-reset">' + t("twofa_back") + '</a>';
            form.insertBefore(back, form.querySelector(".auth-tools"));
            back.querySelector("#twofa-reset").addEventListener("click", function (ev) { ev.preventDefault(); renderAuth("login"); });
          }
          form.querySelector("#totp-code").focus();
          return;
        }
        token = r.token; store.set("pv-token", token);
        me = null;
        var destination = r.role === "admin" ? "#/system" : "#/home";
        if (location.hash === destination) render(); else location.hash = destination;
      }).catch(function (x) { err.textContent = x.code === "email_not_verified" ? t("email_not_verified") : x.message; btn.disabled = false; if (!form.dataset.totpChallenge) loadCaptcha(); });
    });
  }

  // ------------------------------------------------------------------ shared pieces
  function protoTag(p) { return '<span class="tag ' + esc(p) + '">' + esc(p) + "</span>"; }
  // SSH gateway sessions: "ssh" tag, plus "anonymous · expires in N min" when no API key.
  function viaTag(tn) {
    if (tn.via !== "ssh") return "";
    var out = ' <span class="tag ssh">ssh</span>';
    if (tn.anonymous) {
      var left = tn.expires_at ? Math.max(0, Math.round((tn.expires_at * 1000 - Date.now()) / 60000)) : null;
      out += '<div class="muted" style="font-size:.76rem">' + t("anon_ssh") + (left === null ? "" : " · " + t("expires_in") + " " + left + " min") + "</div>";
    }
    return out;
  }
  function pubLink(tn) {
    var safe = false;
    try { var url = new URL(tn.public); safe = /^(https?:)$/.test(url.protocol) && !url.username && !url.password; } catch (e) {}
    return tn.protocol === "http" && safe
      ? '<a class="pub" href="' + esc(tn.public) + '" target="_blank" rel="noopener noreferrer">' + esc(tn.public) + "</a>"
      : '<span class="mono">' + esc(tn.public) + "</span>";
  }
  function tunnelRows(list, admin) {
    if (!list.length) return "";
    return list.map(function (tn) {
      return "<tr><td>" + protoTag(tn.protocol) + viaTag(tn) + "</td><td>" + pubLink(tn) + ' <button type="button" class="copy" data-act="copy" aria-label="' + t("copy") + ': ' + esc(tn.public) + '" data-text="' + esc(tn.public) + '">' + ic("copy") + "</button></td>" +
        '<td class="mono">' + esc(tn.target) + "</td>" +
        (admin ? '<td><div>' + esc(tn.id) + '</div><div class="muted mono" style="font-size:.76rem">' + esc(tn.owner || "guest") + " · v" + esc(tn.client_version || "?") + "</div></td><td class=\"mono\">" + esc(tn.remote_ip) + "</td>" : "") +
        '<td class="num">↑ ' + bytes(tn.bytes_up) + "<br>↓ " + bytes(tn.bytes_down) + '</td><td class="num">' + (tn.active_conns || 0) + " / " + (tn.total_conns || 0) + '</td><td class="num">' + since(tn.connected_at) + "</td>" +
        '<td class="actions">' + (admin ? '<button class="btn btn-danger btn-sm" data-kick="' + esc(tn.id) + '">' + t("kick") + "</button>"
          : '<button class="btn btn-ghost btn-sm" data-stop="' + esc(tn.id) + '">' + t("stop") + "</button>") + "</td></tr>";
    }).join("");
  }
  function tunnelTable(list, admin) {
    var head = "<tr><th>" + t("proto") + "</th><th>" + t("public") + "</th><th>" + t("target") + "</th>" + (admin ? "<th>" + t("client") + "</th><th>" + t("ip") + "</th>" : "") +
      '<th class="num">' + t("traffic") + '</th><th class="num">' + t("conns") + '</th><th class="num">' + t("since") + "</th><th></th></tr>";
    return '<div class="scroll-x"><table class="tbl"><thead>' + head + "</thead><tbody>" + tunnelRows(list, admin) + "</tbody></table></div>";
  }
  function kickDialog(id) {
    modal("<h3>" + t("kick_q") + "</h3><p>" + t("kick_d") + '</p><div class="field"><label for="bm">' + t("block_for") + '</label><select id="bm"><option value="0">' + t("no_block") + '</option><option value="60">' + t("m60") + '</option><option value="1440">' + t("m1440") + '</option><option value="10080">' + t("m10080") + '</option><option value="43200">' + t("m43200") + '</option></select></div><div class="field"><label for="br">' + t("reason") + '</label><input id="br" maxlength="120"></div><div class="row"><button class="btn btn-ghost" data-close>' + t("cancel") + '</button><button class="btn btn-danger" data-ok>' + t("kick") + "</button></div>",
      function (root, close) {
        root.querySelector("[data-ok]").addEventListener("click", function () {
          runAction(root.querySelector("[data-ok]"), function () { return api("POST", "/api/admin/tunnels/" + encodeURIComponent(id) + "/kick", { block_minutes: Number(root.querySelector("#bm").value), reason: root.querySelector("#br").value })
            .then(function () { close(); toast(t("saved")); }); });
        });
      });
  }

  // ------------------------------------------------------------------ user views
  function viewTunnels() {
    shell("tunnels", t("nav_tunnels"), '<div class="page-head"><div><h1>' + t("nav_tunnels") + "</h1><p>" + t("my_tunnels_sub") + '</p></div></div><div id="limits" class="kpis"></div><div class="panel"><div class="panel-body flush" id="list"><div class="empty">…</div></div></div><p class="muted" style="font-size:.85rem">' + t("guest_note") + "</p>");
    function load() {
      api("GET", "/api/me/summary").then(function (d) {
        var lim = d.limits || {}, tuns = d.tunnels || [];
        var conns = 0, total = 0, upDown = 0;
        tuns.forEach(function (x) { conns += x.active_conns || 0; total += x.total_conns || 0; upDown += (x.bytes_up || 0) + (x.bytes_down || 0); });
        var el = document.getElementById("limits"); if (!el) return;
        el.innerHTML = kpi(t("k_tunnels"), tuns.length + (lim.tunnels ? " / " + lim.tunnels : ""), "", lim.tunnels ? pct(tuns.length, lim.tunnels) : null) +
          kpi(t("limit_subs"), (d.subdomains || []).length + (lim.subdomains ? " / " + lim.subdomains : ""), esc((d.subdomains || []).map(function (s) { return s.subdomain; }).join(", ")) || t("na")) +
          kpi(t("k_conns_now"), conns, total + " " + t("total_conns")) +
          kpi(t("traffic"), bytes(upDown), "");
        var list = document.getElementById("list");
        list.innerHTML = (d.tunnels || []).length ? tunnelTable(d.tunnels, false)
          : '<div class="empty"><b>' + t("none_tunnels") + "</b>" + t("none_tunnels_hint") + '<div style="max-width:520px;margin:14px auto 0;text-align:left">' + codeRow("proxvn http 3000") + "</div></div>";
      }).catch(function (x) { toast(x.message, true); });
    }
    load(); pollTimer = setInterval(load, 4000);
    document.getElementById("view").addEventListener("click", function (e) {
      var b = e.target.closest("[data-stop]"); if (!b) return;
      runAction(b, function () { return api("POST", "/api/me/tunnels/" + encodeURIComponent(b.getAttribute("data-stop")) + "/stop").then(load); });
    });
  }
  function kpi(l, v, s, meter) {
    var m = meter == null ? "" : '<div class="meter"><i class="' + (meter > 90 ? "err" : meter > 70 ? "warn" : "") + '" style="width:' + meter + '%"></i></div>';
    return '<div class="kpi"><div class="l">' + l + '</div><div class="v">' + v + '</div><div class="s">' + (s || "&nbsp;") + "</div>" + m + "</div>";
  }
  function codeRow(cmd) { return '<div class="code-row"><code>' + esc(cmd) + '</code><button type="button" class="copy" data-act="copy" data-text="' + esc(cmd) + '">' + ic("copy") + t("copy") + "</button></div>"; }

  function viewSubdomains() {
    shell("subdomains", t("nav_subdomains"), '<div class="page-head"><div><h1>' + t("nav_subdomains") + "</h1><p>" + t("subs_sub") + '</p></div></div><div class="panel"><div class="panel-body"><form id="claim" class="toolbar"><input name="subdomain" aria-label="' + t("nav_subdomains") + '" placeholder="' + t("sub_ph") + '" pattern="(?:[a-z0-9]|-){3,32}" required style="min-width:220px"><span class="muted mono" id="sfx"></span><button class="btn btn-primary btn-sm">' + t("reserve") + '</button></form></div></div><div class="panel"><div class="panel-body flush" id="subs"></div></div>');
    var domain = "";
    function load() {
      api("GET", "/api/me/summary").then(function (d) {
        domain = d.server.http_domain; document.getElementById("sfx").textContent = "." + domain;
        var subs = d.subdomains || [];
        document.getElementById("subs").innerHTML = subs.length ? '<div class="scroll-x"><table class="tbl"><thead><tr><th>' + t("nav_subdomains") + "</th><th>" + t("usage") + "</th><th>" + t("created") + "</th><th></th></tr></thead><tbody>" +
          subs.map(function (s) { var u = "https://" + s.subdomain + "." + domain; return '<tr><td><a class="pub" href="' + esc(u) + '" target="_blank" rel="noopener">' + esc(u) + '</a></td><td class="mono">proxvn http 3000 --subdomain ' + esc(s.subdomain) + "</td><td>" + date(s.created_at) + '</td><td class="actions"><button class="btn btn-ghost btn-sm" data-release="' + esc(s.subdomain) + '">' + t("release") + "</button></td></tr>"; }).join("") + "</tbody></table></div>"
          : '<div class="empty"><b>' + t("none_subs") + "</b></div>";
      }).catch(function (x) { toast(x.message, true); });
    }
    load();
    var view = document.getElementById("view");
    view.querySelector("#claim").addEventListener("submit", function (e) {
      e.preventDefault();
      var v = e.target.subdomain.value.trim().toLowerCase();
      runAction(e.target.querySelector("button"), function () { return api("POST", "/api/me/subdomains", { subdomain: v }).then(function () { e.target.reset(); toast(t("saved")); return load(); }); });
    });
    view.addEventListener("click", function (e) {
      var b = e.target.closest("[data-release]"); if (!b) return;
      confirmBox(t("release_q"), t("release_d"), t("release"), true).then(function (ok) { if (ok) runAction(b, function () { return api("DELETE", "/api/me/subdomains/" + encodeURIComponent(b.getAttribute("data-release"))).then(load); }); });
    });
  }

  // ------------------------------------------------------------------ account (split into sub-pages)
  // #/account          profile: avatar, display name, account facts, verification
  // #/account/email    email change and preferences
  // #/account/security API key, password, quick connect commands
  // #/account/data     export and deletion requests
  // Every handler is wired only when its element exists on the current page.
  var ACCOUNT_TABS = [["profile", "account", "acct_profile", "users"], ["email", "account/email", "acct_email", "megaphone"], ["security", "account/security", "acct_security", "lock"], ["data", "account/data", "acct_data", "download"]];
  function viewAccount(sub) {
    sub = sub || "profile";
    var blocked = !!(me && me.email_verification_blocked);
    if (blocked && sub === "security") sub = "profile";
    var supportEmail = (pub && pub.contact_email) || "";
    var supportHref = supportEmail ? ' href="mailto:' + esc(supportEmail) + '"' : ' href="/"';
    var tabs = '<nav class="subnav" aria-label="' + t("nav_account") + '">' + ACCOUNT_TABS.filter(function (x) { return !(blocked && x[0] === "security"); }).map(function (x) {
      return '<a href="#/' + x[1] + '" class="' + (x[0] === sub ? "on" : "") + '"' + (x[0] === sub ? ' aria-current="page"' : "") + ">" + ic(x[3]) + "<span>" + t(x[2]) + "</span></a>";
    }).join("") + "</nav>";
    var initials = esc(((me && (me.display_name || me.username)) || "??").slice(0, 2));
    var panels = {
      avatar: '<section class="panel"><div class="panel-head"><h2>' + t("avatar") + '</h2></div><div class="panel-body"><div class="avatar-drop" id="avatar-drop"><div id="profile-avatar" class="avatar avatar-profile avatar-xl" data-avatar="placeholder" role="img" aria-label="' + esc(t("avatar")) + '">' + initials + '</div><div class="avatar-copy"><div class="field"><label for="avatar-input">' + t("avatar_pick") + '</label><input id="avatar-input" type="file" accept="image/jpeg,image/png" aria-describedby="avatar-hint"><p class="hint" id="avatar-hint">' + t("avatar_hint") + " " + t("avatar_drop") + '</p><p class="hint" id="avatar-file" aria-live="polite"></p></div></div></div><div class="toolbar"><button type="button" class="btn btn-primary" id="avatar-upload" disabled>' + t("upload_avatar") + '</button><button type="button" class="btn btn-ghost" id="avatar-remove" disabled>' + t("remove_avatar") + "</button></div></div></section>",
      identity: '<section class="panel"><div class="panel-head"><h2>' + t("profile_identity") + '</h2></div><div class="panel-body"><dl class="kv" id="prof">' + skel(3) + '</dl><form id="profile-name-form" class="profile-form"><div class="field"><label for="display-name">' + t("display_name") + '</label><input id="display-name" name="display_name" maxlength="64" autocomplete="nickname"><p class="hint">' + t("display_name_hint") + '</p></div><button class="btn btn-primary" type="submit">' + t("save_profile") + '</button></form><div class="verification-panel" id="account-verification" hidden><p class="notice notice-warn" id="verification-note"></p><div class="toolbar"><button type="button" class="btn btn-ghost" id="account-resend">' + t("resend_verification") + '</button><button type="button" class="btn btn-ghost" id="verification-refresh">' + t("verification_refresh") + '</button></div><p class="hint" id="verification-status" role="status" aria-live="polite"></p></div></div></section>',
      email: '<section class="panel"><div class="panel-head"><h2>' + t("email_change") + '</h2></div><div class="panel-body"><p class="hint">' + t("pending_email_hint") + '</p><dl class="kv email-state"><dt>' + t("current_email") + '</dt><dd id="current-email"></dd><dt>' + t("pending_email") + '</dt><dd id="pending-email" hidden></dd></dl><form id="email-change-form"><div class="field"><label for="new-email">' + t("new_email") + '</label><input id="new-email" name="email" type="email" autocomplete="email" required></div><div class="field"><label for="email-password">' + t("current_password") + '</label><input id="email-password" name="password" type="password" autocomplete="current-password" required></div><div class="toolbar"><button class="btn btn-primary" type="submit">' + t("request_email_change") + '</button><button class="btn btn-ghost" type="button" id="cancel-email-change" hidden>' + t("cancel_email_change") + "</button></div></form></div></section>",
      prefs: '<section class="panel"><div class="panel-head"><h2>' + t("preferences") + '</h2></div><div class="panel-body"><form id="profile-preferences"><div class="field"><label for="pref-language">' + t("language_preference") + '</label><select id="pref-language" name="lang"><option value="en">English</option><option value="vi">Tiếng Việt</option></select></div><label class="check"><input id="pref-marketing" name="marketing_opt_in" type="checkbox"> <span>' + t("marketing_opt_in") + '</span></label><button class="btn btn-primary" type="submit">' + t("save_profile_prefs") + "</button></form></div></section>",
      key: '<section class="panel" id="key-panel"><div class="panel-head"><h2>' + t("apikey") + '</h2><button class="btn btn-ghost btn-sm" id="rot" type="button">' + ic("refresh") + t("rotate") + '</button></div><div class="panel-body"><p class="muted">' + t("apikey_sub") + '</p><div id="key">' + skel(1) + "</div></div></section>",
      quick: '<section class="panel" id="quick-panel"><div class="panel-head"><h2>' + t("quick") + '</h2><a class="btn btn-ghost btn-sm" href="#/home">' + t("nav_home") + '</a></div><div class="panel-body stack" id="quick">' + skel(3) + "</div></section>",
      password: '<section class="panel"><div class="panel-head"><h2>' + t("change_pw") + '</h2></div><div class="panel-body"><form id="pw"><div class="field"><label for="current-password">' + t("cur_pw") + '</label><input id="current-password" name="current_password" type="password" autocomplete="current-password" required></div><div class="field"><label for="new-password">' + t("new_pw") + '</label><input id="new-password" name="new_password" type="password" autocomplete="new-password" minlength="8" required></div><button class="btn btn-primary">' + t("save") + "</button></form></div></section>",
      twofa: '<section class="panel"><div class="panel-head"><h2>' + t("twofa_title") + '</h2><span class="state" id="twofa-state">…</span></div><div class="panel-body" id="twofa-body">' + skel(1) + "</div></section>",
      privacy: '<section class="panel privacy-panel"><div class="panel-head"><h2>' + t("private_data") + '</h2></div><div class="panel-body"><p class="hint">' + t("private_data_hint") + '</p><p class="hint">' + t("profile_delete_support") + " <a" + supportHref + ">" + t("contact_support") + '</a>.</p><div class="toolbar"><button type="button" class="btn btn-ghost" id="profile-export">' + ic("download") + t("profile_export") + '</button><span class="hint">' + t("profile_export_hint") + "</span></div></div></section>"
    };
    var body = {
      profile: '<div class="cols two">' + panels.avatar + panels.identity + "</div>",
      email: '<div class="cols two">' + panels.email + panels.prefs + "</div>",
      security: '<div class="cols two"><div class="stack">' + panels.key + panels.quick + '</div><div class="stack">' + panels.password + panels.twofa + "</div></div>",
      data: '<div class="cols two">' + panels.privacy + "</div>"
    }[sub];
    shell("account", t("nav_account"), '<div class="page-head"><div><h1>' + t("nav_account") + "</h1><p>" + t("acct_" + sub + "_sub") + "</p></div></div>" + tabs +
      '<p id="profile-status" class="hint profile-status" role="status" aria-live="polite"></p>' + body);

    var $ = function (id) { return document.getElementById(id); };
    var shown = false, key = "", paintResend = null, previewURL = null, pendingFile = null;
    function setStatus(message, bad) { var s = $("profile-status"); if (s) { s.textContent = message || ""; s.classList.toggle("err", !!bad); s.classList.toggle("ok", !!message && !bad); } }
    function busy(button, task, success) {
      if (!button || button.disabled) return;
      button.disabled = true; setStatus(t("saving"));
      Promise.resolve().then(task).then(function () { if (success) success(); }).catch(function (error) { if (error.message) { setStatus(error.message, true); toast(error.message, true); } }).then(function () { if (button.isConnected) button.disabled = false; syncAvatarButtons(); });
    }
    function paintKey() {
      var el = $("key"); if (!el) return;
      if (!key) { el.textContent = ""; return; }
      var disp = shown ? key : key.slice(0, 6) + "•".repeat(Math.max(0, key.length - 10)) + key.slice(-4);
      el.innerHTML = '<div class="code-row"><code>proxvn login ' + esc(disp) + '</code><button type="button" class="copy" id="sh">' + (shown ? t("hide") : t("show")) + '</button><button type="button" class="copy" data-act="copy" data-text="proxvn login ' + esc(key) + '">' + ic("copy") + t("copy") + "</button></div>";
      $("sh").addEventListener("click", function () { shown = !shown; paintKey(); });
    }
    function syncAvatarButtons() {
      var up = $("avatar-upload"), rm = $("avatar-remove");
      if (up) up.disabled = !pendingFile;
      if (rm) rm.disabled = !(me && me.avatar_url);
    }
    function clearPreview() {
      if (previewURL) { try { URL.revokeObjectURL(previewURL); } catch (e) {} previewURL = null; }
      pendingFile = null;
      var f = $("avatar-file"); if (f) f.textContent = "";
      var box = $("profile-avatar"); if (box) box.classList.remove("avatar-preview");
      paintIdentity(); syncAvatarButtons();
    }
    function choose(file) {
      clearPreview();
      if (!file) return;
      if (!/^image\/(jpeg|png)$/i.test(file.type) || file.size > 2 * 1024 * 1024) { setStatus(t("avatar_invalid"), true); return; }
      pendingFile = file; previewURL = URL.createObjectURL(file);
      var box = $("profile-avatar");
      if (box) { box.textContent = ""; box.style.backgroundImage = 'url("' + previewURL + '")'; box.classList.add("avatar-image", "avatar-preview"); }
      $("avatar-file").textContent = file.name + " · " + bytes(file.size) + " — " + t("avatar_preview_ready");
      setStatus(""); syncAvatarButtons();
    }
    function paintProfile(p) {
      me = Object.assign(me || {}, p || {});
      var chipName = document.querySelector(".user-chip .uname"); if (chipName) chipName.textContent = me.display_name || me.username;
      if ($("display-name") && document.activeElement !== $("display-name")) $("display-name").value = p.display_name || "";
      if ($("prof")) $("prof").innerHTML = "<dt>" + t("username") + "</dt><dd>" + esc(p.username) + "</dd><dt>" + t("email") + "</dt><dd>" + esc(p.email) + "</dd><dt>" + t("role") + '</dt><dd><span class="role ' + esc(p.role) + '">' + esc(p.role) + "</span></dd><dt>" + t("email_status") + '</dt><dd><span class="verification-state' + (p.email_verified ? " verified" : "") + '">' + t(p.email_verified ? "email_verified" : "email_unverified") + "</span></dd>";
      if ($("current-email")) $("current-email").textContent = p.email || t("na");
      if ($("pending-email")) { $("pending-email").textContent = p.pending_email || ""; $("pending-email").hidden = !p.pending_email; $("cancel-email-change").hidden = !p.pending_email; }
      if ($("pref-language")) { $("pref-language").value = p.lang === "vi" ? "vi" : "en"; $("pref-marketing").checked = !!p.marketing_opt_in; }
      if ($("account-verification")) {
        $("account-verification").hidden = !!p.email_verified;
        $("verification-note").textContent = t(p.email_verification_blocked ? "verification_limits" : "verification_optional") + (p.verification_email_available === false ? " " + t("verification_unavailable") : "");
        $("account-resend").dataset.unavailable = p.verification_email_available === false ? "true" : "false";
      }
      key = p.api_key || ""; paintKey();
      paintTwoFA(p);
      if (!pendingFile) loadAvatarPreview(p.avatar_url).then(syncAvatarButtons);
      syncAvatarButtons();
    }
    function paintTwoFA(p) {
      var st = $("twofa-state"), bd = $("twofa-body");
      if (!st || !bd) return;
      var enabled = !!(p && p.totp_enabled);
      st.className = "state " + (enabled ? "good" : "pending");
      st.textContent = t(enabled ? "twofa_on" : "twofa_off");
      if (enabled) {
        bd.innerHTML = '<p class="hint">' + t("twofa_sub") + '</p><form id="twofa-disable"><div class="field"><label for="twofa-cur-pw">' + t("cur_pw") + '</label><input id="twofa-cur-pw" name="current_password" type="password" autocomplete="current-password" required></div><div class="field"><label for="twofa-dis-code">' + t("twofa_code") + '</label><input id="twofa-dis-code" name="code" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" required placeholder="000000"></div><button class="btn btn-danger btn-sm" type="submit">' + t("twofa_disable") + "</button></form>";
        bd.querySelector("#twofa-disable").addEventListener("submit", function (event) {
          event.preventDefault();
          var form = event.currentTarget, d = Object.fromEntries(new FormData(form).entries());
          runAction(form.querySelector("button"), function () {
            return api("POST", "/api/profile/2fa/disable", d).then(function () {
              me.totp_enabled = false; toast(t("twofa_disabled_ok")); setStatus(t("twofa_disabled_ok")); paintTwoFA(me);
            });
          });
        });
        return;
      }
      bd.innerHTML = '<p class="hint">' + t("twofa_sub") + '</p><button type="button" class="btn btn-primary btn-sm" id="twofa-setup">' + t("twofa_enable") + '</button><div id="twofa-enroll" hidden style="margin-top:14px"></div>';
      bd.querySelector("#twofa-setup").addEventListener("click", function (event) {
        var btn = event.currentTarget;
        runAction(btn, function () {
          return api("POST", "/api/profile/2fa/setup", {}).then(function (data) {
            var box = $("twofa-enroll");
            if (!box) return;
            box.hidden = false;
            box.innerHTML = '<p class="hint">' + t("twofa_scan") + '</p><p style="margin:10px 0"><img src="' + esc(data.qr_svg) + '" width="180" height="180" alt="2FA QR code" style="border-radius:8px;border:1px solid var(--line)"></p><p class="hint">' + t("twofa_secret") + ':</p>' + codeRow(data.secret) + '<form id="twofa-enable-form" style="margin-top:12px"><div class="field"><label for="twofa-en-code">' + t("twofa_code") + '</label><input id="twofa-en-code" name="code" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" required placeholder="000000"></div><button class="btn btn-primary btn-sm" type="submit">' + t("twofa_confirm") + "</button></form>";
            box.querySelector("#twofa-enable-form").addEventListener("submit", function (ev) {
              ev.preventDefault();
              var f = ev.currentTarget, d = Object.fromEntries(new FormData(f).entries());
              runAction(f.querySelector("button"), function () {
                return api("POST", "/api/profile/2fa/enable", { code: (d.code || "").trim() }).then(function () {
                  me.totp_enabled = true; toast(t("twofa_enabled_ok")); setStatus(t("twofa_enabled_ok")); paintTwoFA(me);
                });
              });
            });
          });
        });
      });
    }
    if ($("account-resend")) paintResend = bindVerificationResend($("account-resend"), $("verification-status"), function () { return api("POST", "/api/profile/resend-verification", {}); });
    function loadProfile() {
      return api("GET", "/api/profile").then(function (p) {
        var wasBlocked = !!me.email_verification_blocked;
        me.email_verification_blocked = !!p.email_verification_blocked;
        if (wasBlocked !== me.email_verification_blocked) { render(); return p; }
        paintProfile(p); if (paintResend) paintResend();
        if (!$("quick") || p.email_verification_blocked) return p;
        return api("GET", "/api/me/summary").then(function (d) {
          var rows = codeRow("proxvn http 3000") + codeRow("proxvn http 3000 --subdomain myapp") + codeRow("proxvn tcp 22") + codeRow("proxvn share ./folder");
          if (d.ssh && d.ssh.enabled) rows += codeRow("ssh " + (d.ssh.port_flag ? d.ssh.port_flag + " " : "") + "-R0:localhost:3000 login@" + d.ssh.host);
          $("quick").innerHTML = rows;
          return p;
        });
      });
    }
    loadProfile().catch(function (error) { if (error.message) { setStatus(error.message, true); loadError($("prof") || $("key") || $("current-email") || $("profile-status"), error, loadProfile); } });

    // profile
    var nameForm = $("profile-name-form");
    if (nameForm) nameForm.addEventListener("submit", function (event) {
      event.preventDefault(); var form = event.currentTarget, button = form.querySelector("button"), value = form.elements.display_name.value.trim();
      if (value.length > 64 || /[\u0000-\u001f\u007f]/.test(value)) { form.elements.display_name.setCustomValidity(t("name_required")); form.reportValidity(); return; }
      form.elements.display_name.setCustomValidity("");
      busy(button, function () { return api("PUT", "/api/profile/display-name", { display_name: value }); }, function () {
        me.display_name = value; var chip = document.querySelector(".user-chip .uname"); if (chip) chip.textContent = value || me.username; paintIdentity(); setStatus(t("profile_name_saved")); toast(t("profile_name_saved"));
      });
    });
    var input = $("avatar-input"), drop = $("avatar-drop");
    if (input) input.addEventListener("change", function () { choose(input.files && input.files[0]); });
    if (drop) {
      ["dragenter", "dragover"].forEach(function (ev) { drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.add("over"); }); });
      ["dragleave", "drop"].forEach(function (ev) { drop.addEventListener(ev, function (e) { e.preventDefault(); drop.classList.remove("over"); }); });
      drop.addEventListener("drop", function (e) { var f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0]; if (f) choose(f); });
    }
    if ($("avatar-upload")) $("avatar-upload").addEventListener("click", function (event) {
      if (!pendingFile) { setStatus(t("avatar_invalid"), true); return; }
      var form = new FormData(); form.append("avatar", pendingFile, pendingFile.name);
      busy(event.currentTarget, function () {
        return apiBlob("POST", "/api/profile/avatar", form).then(function () {
          me.avatar_url = "/api/profile/avatar"; avatarSource = null;
          if (input) input.value = "";
          var keep = previewURL; previewURL = null; pendingFile = null;
          return loadAvatarPreview(me.avatar_url).then(function () { if (keep) { try { URL.revokeObjectURL(keep); } catch (e) {} } });
        });
      }, function () { $("avatar-file").textContent = ""; var box = $("profile-avatar"); if (box) box.classList.remove("avatar-preview"); setStatus(t("avatar_saved")); toast(t("avatar_saved")); });
    });
    if ($("avatar-remove")) $("avatar-remove").addEventListener("click", function (event) {
      confirmBox(t("remove_avatar"), t("avatar_remove_q"), t("remove_avatar"), true).then(function (ok) {
        if (!ok) return;
        busy(event.currentTarget, function () { return api("DELETE", "/api/profile/avatar"); }, function () { me.avatar_url = ""; avatarSource = null; clearPreview(); replaceAvatarObjectURL(null); setStatus(t("avatar_removed")); toast(t("avatar_removed")); });
      });
    });
    if ($("verification-refresh")) $("verification-refresh").addEventListener("click", function (event) { runAction(event.currentTarget, function () { return loadProfile().then(function () { $("verification-status").textContent = t("verification_synced"); }); }); });

    // email & preferences
    if ($("email-change-form")) $("email-change-form").addEventListener("submit", function (event) {
      event.preventDefault(); var form = event.currentTarget, button = form.querySelector("button[type=submit]"), value = form.elements.email.value.trim();
      busy(button, function () { return api("PUT", "/api/profile/email", { email: value, password: form.elements.password.value }); }, function () { me.pending_email = value; paintProfile(me); form.elements.password.value = ""; setStatus(t("email_change_sent")); });
    });
    if ($("cancel-email-change")) $("cancel-email-change").addEventListener("click", function (event) { busy(event.currentTarget, function () { return api("DELETE", "/api/profile/email"); }, function () { me.pending_email = ""; paintProfile(me); setStatus(t("email_change_canceled")); }); });
    if ($("profile-preferences")) $("profile-preferences").addEventListener("submit", function (event) {
      event.preventDefault(); var form = event.currentTarget, button = form.querySelector("button"), choice = form.elements.lang.value, marketing = form.elements.marketing_opt_in.checked;
      busy(button, function () { return api("PUT", "/api/profile/prefs", { lang: choice, marketing_opt_in: marketing }); }, function () {
        me.lang = choice; me.marketing_opt_in = marketing; var changed = lang !== choice; lang = choice; store.set("pv-lang", lang); document.documentElement.lang = lang;
        if (changed) { render(); toast(t("preference_saved")); } else setStatus(t("preference_saved"));
      });
    });

    // security
    if ($("rot")) $("rot").addEventListener("click", function () { confirmBox(t("rotate_q"), t("rotate_d"), t("rotate"), true).then(function (ok) { if (!ok) return; runAction($("rot"), function () { return api("POST", "/api/me/api-key").then(function (r) { key = r.api_key; shown = true; paintKey(); toast(t("saved")); }); }); }); });
    if ($("pw")) $("pw").addEventListener("submit", function (event) { event.preventDefault(); runAction(event.target.querySelector("button"), function () { return api("PUT", "/api/profile/password", Object.fromEntries(new FormData(event.target).entries())).then(function () { event.target.reset(); toast(t("pw_ok")); setStatus(t("pw_ok")); }); }); });

    // data
    if ($("profile-export")) $("profile-export").addEventListener("click", function (event) {
      busy(event.currentTarget, function () {
        return apiBlob("GET", "/api/profile/export").then(function (result) {
          var url = URL.createObjectURL(result.blob), link = document.createElement("a"), disposition = result.headers.get("content-disposition") || "", match = disposition.match(/filename="?(.*?)"?($|;)/i);
          link.href = url; link.download = match && match[1] ? match[1] : "proxvn-account-export.json"; link.style.display = "none"; document.body.appendChild(link); link.click(); link.remove(); setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
        });
      }, function () { setStatus(t("export_ready")); });
    });
  }

  // ------------------------------------------------------------------ admin views
  function viewSystem() {
    shell("system", t("nav_system"), '<div class="page-head"><div><h1>' + t("nav_system") + "</h1><p>" + t("sys_sub") + '</p></div><span class="live" data-live><span class="dot off"></span>…</span></div><div class="kpis" id="k1"></div><div class="kpis" id="k2"></div><div class="cols wide"><div class="panel"><div class="panel-head"><h3>' + t("bw") + '</h3><div class="legend"><span><i class="chart-key-primary"></i>' + t("bw_up") + '</span><span><i class="chart-key-secondary"></i>' + t("bw_down") + '</span></div></div><div class="panel-body"><div class="chart"><canvas id="c1" role="img" aria-label="' + t("bw") + '"></canvas></div></div></div><div class="panel"><div class="panel-head"><h3>' + t("tunnels_hist") + '</h3></div><div class="panel-body"><div class="chart"><canvas id="c2" role="img" aria-label="' + t("tunnels_hist") + '"></canvas></div></div></div></div><div class="cols two" style="margin-top:18px"><div class="panel"><div class="panel-head"><h3>' + t("server_info") + '</h3></div><div class="panel-body"><dl class="kv" id="srv"></dl></div></div><div class="panel"><div class="panel-head"><h3>' + t("runtime") + '</h3></div><div class="panel-body"><dl class="kv" id="rt"></dl></div></div></div>');
    startLive();
    var hist = [];
    function loadHist() { api("GET", "/api/admin/history").then(function (h) { hist = h || []; paintCharts(); }).catch(function () {}); }
    function paintCharts() {
      var up = [], down = [], tun = [];
      for (var i = 1; i < hist.length; i++) {
        var dt = Math.max(1, hist[i].t - hist[i - 1].t);
        up.push(Math.max(0, (hist[i].up - hist[i - 1].up) / dt)); down.push(Math.max(0, (hist[i].down - hist[i - 1].down) / dt));
      }
      hist.forEach(function (p) { tun.push(p.tunnels); });
      var c1 = document.getElementById("c1"), c2 = document.getElementById("c2");
      var css = getComputedStyle(document.documentElement), primary = css.getPropertyValue("--fg").trim(), secondary = css.getPropertyValue("--muted").trim();
      if (c1) drawChart(c1, [{ data: up.slice(-360), color: primary }, { data: down.slice(-360), color: secondary, dashed: true }], { fmt: rate });
      if (c2) drawChart(c2, [{ data: tun.slice(-360), color: primary }], { fmt: function (v) { return Math.round(v); } });
    }
    loadHist(); pollTimer = setInterval(loadHist, 10000);
    currentPaint = paintCharts;
    systemExtras();
    onLive(function (snap) {
      var o = snap.overview, sys = o.system, tr = o.traffic, pt = o.ports, k1 = document.getElementById("k1");
      if (!k1) return;
      var memUsed = sys.mem_total - sys.mem_available;
      k1.innerHTML = kpi(t("k_tunnels"), o.tunnels.total, "HTTP " + o.tunnels.by_protocol.http + " · TCP " + o.tunnels.by_protocol.tcp + " · UDP " + o.tunnels.by_protocol.udp) +
        kpi(t("k_conns"), tr.active_connections, "UDP " + tr.udp_sessions + " · total " + tr.total_connections) +
        kpi(t("k_cpu"), sys.cpu_percent.toFixed(0) + "%", "ProxVN " + sys.proc_cpu_percent.toFixed(1) + "% · load " + sys.load1.toFixed(2), Math.round(sys.cpu_percent)) +
        kpi(t("k_mem"), bytes(memUsed), "/ " + bytes(sys.mem_total), pct(memUsed, sys.mem_total));
      document.getElementById("k2").innerHTML = kpi(t("k_rss"), bytes(sys.proc_rss), "heap " + bytes(sys.heap_alloc) + " · " + sys.goroutines + " goroutines") +
        kpi(t("k_traffic"), bytes(tr.total_bytes_up + tr.total_bytes_down), "↑ " + bytes(tr.total_bytes_up) + " · ↓ " + bytes(tr.total_bytes_down)) +
        kpi(t("k_ports"), pt.available, pt.in_use + " " + t("in_use").toLowerCase() + " · " + pt.host_busy + " busy", pct(pt.in_use, pt.total - pt.excluded)) +
        kpi(t("k_up"), dur(o.server.uptime_seconds), "host " + dur(sys.host_uptime));
      var s = o.server;
      document.getElementById("srv").innerHTML = "<dt>Version</dt><dd>" + esc(s.version) + "</dd><dt>Tunnel</dt><dd>" + esc(s.tunnel_addr) + "</dd><dt>HTTP</dt><dd>" + (s.http_enabled ? "*." + esc(s.http_domain) : "off") + "</dd><dt>Site</dt><dd>" + esc(s.site_domain) + "</dd><dt>Public host</dt><dd>" + esc(s.public_host) + "</dd><dt>Cert pin</dt><dd class=\"mono\" style=\"font-size:.78rem\">" + esc(s.cert_pin || t("na")) + "</dd><dt>Max / IP</dt><dd>" + esc(s.max_tunnels_per_ip) + "</dd><dt>" + t("blocked") + "</dt><dd>" + o.blocked + "</dd>";
      document.getElementById("rt").innerHTML = "<dt>Go</dt><dd>" + esc(sys.go_version) + "</dd><dt>CPU</dt><dd>" + sys.num_cpu + " cores</dd><dt>Load</dt><dd>" + sys.load1.toFixed(2) + " · " + sys.load5.toFixed(2) + " · " + sys.load15.toFixed(2) + "</dd><dt>File descriptors</dt><dd>" + sys.open_fds + "</dd><dt>GC cycles</dt><dd>" + sys.num_gc + "</dd><dt>Disk</dt><dd>" + bytes(sys.disk_free) + " free / " + bytes(sys.disk_total) + "</dd>";
    });
  }

  function viewAll() {
    shell("all", t("nav_all"), '<div class="page-head"><div><h1>' + t("nav_all") + "</h1><p>" + t("all_sub") + '</p></div><span class="live" data-live><span class="dot off"></span>…</span></div><div class="panel"><div class="panel-head"><div class="toolbar"><input type="search" id="q" placeholder="' + t("search") + '"><div class="seg" id="seg"><button class="on" data-p="">' + t("all_proto") + '</button><button data-p="http">HTTP</button><button data-p="tcp">TCP</button><button data-p="udp">UDP</button></div></div><span class="muted" id="cnt"></span></div><div class="panel-body flush" id="list"></div><div class="pagination" id="all-pages"></div></div>');
    startLive();
    var filterP = "", q = "", last = [], via = "", sortBy = "", page = 1, pageSize = 50;
    function paint() {
      var list = last.filter(function (tn) {
        if (filterP && tn.protocol !== filterP) return false;
        if (via === "client" && tn.via === "ssh") return false;
        if (via === "ssh" && tn.via !== "ssh") return false;
        if (via === "anon" && !(tn.via === "ssh" && tn.anonymous)) return false;
        if (!q) return true;
        return [tn.id, tn.public, tn.target, tn.remote_ip, tn.owner].join(" ").toLowerCase().indexOf(q) >= 0;
      });
      var el = document.getElementById("list"); if (!el) return;
      if (sortBy === "traffic") list.sort(function (a, b) { return (b.bytes_up + b.bytes_down) - (a.bytes_up + a.bytes_down); });
      var pages = Math.max(1, Math.ceil(list.length / pageSize)); page = Math.min(page, pages);
      document.getElementById("cnt").textContent = list.length + " / " + last.length;
      el.innerHTML = list.length ? tunnelTable(list.slice((page - 1) * pageSize, page * pageSize), true) : '<div class="empty"><b>' + t("none_tunnels") + "</b></div>";
      var pg = document.getElementById("all-pages");
      if (pg) pg.innerHTML = pagerControls(page, pages, "data-all-page");
    }
    onLive(function (snap) { last = snap.tunnels || []; paint(); });
    var view = document.getElementById("view");
    view.querySelector("#seg").insertAdjacentHTML("afterend", '<select id="via" class="compact" aria-label="' + t("via_all") + '"><option value="">' + t("via_all") + '</option><option value="client">' + t("via_client") + '</option><option value="ssh">' + t("via_ssh") + '</option><option value="anon">' + t("via_anon") + '</option></select><select id="sort" class="compact" aria-label="' + t("sort_traffic") + '"><option value="">' + t("sort_new") + '</option><option value="traffic">' + t("sort_traffic") + "</option></select>");
    view.querySelector("#via").addEventListener("change", function (e) { via = e.target.value; page = 1; paint(); });
    view.querySelector("#sort").addEventListener("change", function (e) { sortBy = e.target.value; page = 1; paint(); });
    view.querySelector("#q").addEventListener("input", function (e) { q = e.target.value.trim().toLowerCase(); page = 1; paint(); });
    view.querySelector("#seg").addEventListener("click", function (e) {
      var b = e.target.closest("button"); if (!b) return;
      filterP = b.getAttribute("data-p"); page = 1; view.querySelectorAll("#seg button").forEach(function (x) { x.classList.toggle("on", x === b); }); paint();
    });
    view.addEventListener("click", function (e) {
      var pBtn = e.target.closest("[data-all-page]");
      if (pBtn) { page = Math.max(1, Number(pBtn.getAttribute("data-all-page"))); paint(); return; }
      var b = e.target.closest("[data-kick]"); if (b) kickDialog(b.getAttribute("data-kick"));
    });
  }

  function viewUsers() {
    shell("users", t("nav_users"), '<div class="page-head"><div><h1>' + t("nav_users") + "</h1><p>" + t("users_sub") + '</p></div><div class="toolbar"><button class="btn btn-ghost btn-sm" id="refresh-users">' + ic("refresh") + t("refresh") + '</button><button class="btn btn-primary btn-sm" id="add">' + t("new_user") + '</button></div></div><div class="panel"><div class="panel-head"><div class="toolbar"><input type="search" id="q" aria-label="' + t("search") + '" placeholder="' + t("search") + '"><select id="user-role" aria-label="' + t("role") + '"><option value="">' + t("all_roles") + '</option><option value="admin">Admin</option><option value="user">User</option></select></div><span class="muted" id="cnt" role="status"></span></div><div class="panel-body flush" id="list"><div class="empty">' + t("loading") + '</div></div><div class="pagination" id="user-pages"></div></div>');
    var users = [], total = 0, pages = 1, q = "", live = {}, liveReady = false, role = "", page = 1, pageSize = 25, loading = false, timer = null;
    var view = document.getElementById("view");
    function paint() {
      if (!view.isConnected) return;
      view.querySelector("#cnt").textContent = String(total);
      view.querySelector("#list").innerHTML = users.length ? '<div class="scroll-x"><table class="tbl"><thead><tr><th>' + t("username") + "</th><th>" + t("email") + "</th><th>" + t("role") + '</th><th class="num">' + t("k_tunnels") + "</th><th>" + t("created") + "</th><th></th></tr></thead><tbody>" +
        users.map(function (u) {
          var self = u.username === me.username;
          return "<tr><td><b>" + esc(u.username) + "</b>" + (self ? ' <span class="role">' + t("own_account") + '</span>' : '') + (u.totp_enabled ? ' <span class="chip">2FA</span>' : '') + "</td><td>" + esc(u.email) + '</td><td><span class="role ' + esc(u.role) + '">' + esc(u.role) + '</span></td><td class="num">' + (liveReady ? live[u.username] || 0 : t("na")) + "</td><td>" + date(u.created_at) + '</td><td class="actions">' +
            (self ? "" : '<button class="btn btn-ghost btn-sm" data-role="' + esc(u.id) + '" data-to="' + (u.role === "admin" ? "user" : "admin") + '">' + (u.role === "admin" ? t("make_user") : t("make_admin")) + '</button> <button class="btn btn-ghost btn-sm" data-key="' + esc(u.id) + '">' + t("reset_key") + '</button> <button class="btn btn-danger btn-sm" data-del="' + esc(u.id) + '" data-name="' + esc(u.username) + '">' + t("del") + "</button>") + "</td></tr>";
        }).join("") + "</tbody></table></div>" : '<div class="empty"><b>' + t("no_results") + '</b></div>';
      view.querySelector("#user-pages").innerHTML = pagerControls(page, pages, "data-user-page");
    }
    function load() {
      if (!view.isConnected) return;
      loading = true; view.querySelector("#refresh-users").disabled = true;
      var qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
      if (q) qs.set("q", q);
      if (role) qs.set("role", role);
      Promise.all([api("GET", "/api/admin/users?" + qs.toString()), api("GET", "/api/admin/tunnels").catch(function () { return null; })]).then(function (r) {
        var res = r[0] || {};
        users = Array.isArray(res) ? res : (res.items || []);
        total = Array.isArray(res) ? users.length : Number(res.total || 0);
        pages = Array.isArray(res) ? 1 : Math.max(1, Number(res.total_pages || 1));
        page = Array.isArray(res) ? 1 : Math.min(page, pages);
        live = {}; liveReady = r[1] !== null;
        (r[1] || []).forEach(function (tn) { if (tn.owner) live[tn.owner] = (live[tn.owner] || 0) + 1; });
        paint();
      }).catch(function (x) { if (x.message && view.isConnected) view.querySelector("#list").innerHTML = '<div class="empty" role="alert"><b>' + esc(x.message) + '</b><button class="btn btn-ghost btn-sm" data-retry-users>' + t("retry") + '</button></div>'; }).then(function () { loading = false; if (view.isConnected) view.querySelector("#refresh-users").disabled = false; });
    }
    load();
    view.querySelector("#q").addEventListener("input", function (e) { q = e.target.value.trim(); page = 1; clearTimeout(timer); timer = setTimeout(load, 220); });
    view.querySelector("#user-role").addEventListener("change", function (e) { role = e.target.value; page = 1; load(); });
    view.querySelector("#refresh-users").addEventListener("click", load);
    view.querySelector("#add").addEventListener("click", function () {
      modal("<h3>" + t("new_user") + '</h3><form id="nu"><div class="field"><label for="nu-name">' + t("username") + '</label><input id="nu-name" name="username" required minlength="3" maxlength="50" pattern="(?:[a-zA-Z0-9_.]|-){3,50}" autocomplete="off"></div><div class="field"><label for="nu-email">' + t("email") + '</label><input id="nu-email" name="email" type="email" required maxlength="254"></div><div class="field"><label for="nu-password">' + t("password") + '</label><input id="nu-password" name="password" type="password" minlength="8" maxlength="72" required autocomplete="new-password"></div><div class="field"><label for="nu-role">' + t("role") + '</label><select id="nu-role" name="role"><option value="user">user</option><option value="admin">admin</option></select></div><div class="row"><button type="button" class="btn btn-ghost" data-close>' + t("cancel") + '</button><button class="btn btn-primary" type="submit">' + t("create") + "</button></div></form>",
        function (root, close) {
          root.querySelector("form").addEventListener("submit", function (e) {
            e.preventDefault();
            var form = e.target, button = form.querySelector('[type="submit"]'); if (button.disabled || !form.reportValidity()) return; button.disabled = true;
            api("POST", "/api/admin/users", Object.fromEntries(new FormData(form).entries())).then(function () { close(); toast(t("saved")); load(); }).catch(function (x) { toast(x.message, true); }).then(function () { button.disabled = false; });
          });
        });
    });
    view.addEventListener("click", function (e) {
      var b;
      if ((b = e.target.closest("[data-user-page]"))) { page = Math.max(1, Number(b.getAttribute("data-user-page"))); load(); }
      else if (e.target.closest("[data-retry-users]")) load();
      else if ((b = e.target.closest("[data-role]"))) {
        confirmBox(t("role_change_q"), t("role_change_d"), t("confirm"), true).then(function (ok) { if (!ok) return; b.disabled = true;
          api("POST", "/api/admin/users/" + encodeURIComponent(b.getAttribute("data-role")) + "/role", { role: b.getAttribute("data-to") }).then(load).catch(function (x) { toast(x.message, true); b.disabled = false; });
        });
      } else if ((b = e.target.closest("[data-key]"))) {
        confirmBox(t("key_reset_q"), t("key_reset_d"), t("confirm"), true).then(function (ok) { if (!ok) return; b.disabled = true;
          api("POST", "/api/admin/users/" + encodeURIComponent(b.getAttribute("data-key")) + "/api-key").then(function (r) {
          modal("<h3>" + t("new_key") + "</h3>" + codeRow(r.api_key) + '<div class="row"><button class="btn btn-primary" data-close>OK</button></div>');
          }).catch(function (x) { toast(x.message, true); }).then(function () { b.disabled = false; });
        });
      } else if ((b = e.target.closest("[data-del]"))) {
        var id = b.getAttribute("data-del");
        confirmBox(t("del_user_q") + " " + b.getAttribute("data-name"), t("del_user_d"), t("del"), true).then(function (ok) {
          if (ok) { b.disabled = true; api("DELETE", "/api/admin/users/" + encodeURIComponent(id)).then(load).catch(function (x) { toast(x.message, true); b.disabled = false; }); }
        });
      }
    });
  }

  function viewSecurity() {
    shell("security", t("nav_security"), '<div class="page-head"><div><h1>' + t("nav_security") + "</h1><p>" + t("sec_sub") + '</p></div></div><div class="cols two"><div class="panel"><div class="panel-head"><h3>' + t("blocked") + '</h3></div><div class="panel-body"><form id="bf" class="toolbar" style="margin-bottom:12px"><input name="ip" placeholder="203.0.113.10" required style="flex:1;min-width:150px"><select name="minutes"><option value="60">' + t("m60") + '</option><option value="1440" selected>' + t("m1440") + '</option><option value="10080">' + t("m10080") + '</option><option value="43200">' + t("m43200") + '</option></select><input name="reason" placeholder="' + t("reason") + '" style="flex:1;min-width:120px"><button class="btn btn-danger btn-sm">' + t("block") + '</button></form><div id="bl"></div></div></div><div class="panel"><div class="panel-head"><h3>' + t("ports") + '</h3></div><div class="panel-body" id="pp"></div></div></div><div class="panel" style="margin-top:18px"><div class="panel-head"><h3>' + t("claims") + '</h3></div><div class="panel-body flush" id="cl"></div><div class="pagination" id="sub-pages"></div></div>');
    var view = document.getElementById("view"), subPage = 1;
    ["bl", "pp", "cl"].forEach(function (id) { view.querySelector("#" + id).innerHTML = '<div class="empty">' + t("loading") + '</div>'; });
    function loadSubdomains() {
      api("GET", "/api/admin/subdomains?page=" + subPage + "&limit=25").then(function (res) {
        var list = Array.isArray(res) ? res : ((res && res.items) || []);
        var pages = Array.isArray(res) ? 1 : Math.max(1, Number((res && res.total_pages) || 1));
        subPage = Array.isArray(res) ? 1 : Math.min(subPage, pages);
        document.getElementById("cl").innerHTML = list.length ? '<div class="scroll-x"><table class="tbl"><thead><tr><th>' + t("nav_subdomains") + "</th><th>" + t("owner") + "</th><th>" + t("created") + "</th><th></th></tr></thead><tbody>" +
          list.map(function (s) { return '<tr><td class="mono">' + esc(s.subdomain) + "</td><td>" + esc(s.username) + "</td><td>" + date(s.created_at) + '</td><td class="actions"><button class="btn btn-ghost btn-sm" data-rel="' + esc(s.subdomain) + '">' + t("release") + "</button></td></tr>"; }).join("") + "</tbody></table></div>"
          : '<div class="empty">' + t("none_subs") + "</div>";
        var sp = document.getElementById("sub-pages");
        if (sp) sp.innerHTML = pagerControls(subPage, pages, "data-sub-page");
      }).catch(function (x) { loadError(view.querySelector("#cl"), x, loadSubdomains); });
    }
    function load() {
      api("GET", "/api/admin/blocks").then(function (b) {
        var ips = Object.keys(b || {});
        document.getElementById("bl").innerHTML = ips.length ? '<div class="scroll-x"><table class="tbl"><thead><tr><th>IP</th><th>' + t("until") + "</th><th>" + t("reason") + "</th><th></th></tr></thead><tbody>" +
          ips.map(function (ip) { return '<tr><td class="mono">' + esc(ip) + "</td><td>" + date(b[ip].until) + "</td><td>" + esc(b[ip].reason || "") + '</td><td class="actions"><button class="btn btn-ghost btn-sm" data-unblock="' + esc(ip) + '">' + t("unblock") + "</button></td></tr>"; }).join("") + "</tbody></table></div>"
          : '<div class="empty">' + t("none_blocked") + "</div>";
      }).catch(function (x) { loadError(view.querySelector("#bl"), x, load); });
      api("GET", "/api/admin/ports").then(function (p) {
        document.getElementById("pp").innerHTML = '<dl class="kv"><dt>' + t("range") + "</dt><dd>" + p.start + " – " + p.end + " (" + p.total + ")</dd><dt>" + t("available") + "</dt><dd>" + p.available + "</dd><dt>" + t("in_use") + "</dt><dd>" + p.in_use + "</dd><dt>" + t("excluded") + '</dt><dd class="mono">' + esc(p.excluded_list || t("na")) + "</dd><dt>" + t("host_busy") + '</dt><dd><div class="chips">' + ((p.host_busy_ports || []).map(function (x) { return '<span class="chip">' + x + "</span>"; }).join("") || t("na")) + "</div></dd></dl>" +
          '<div class="meter" style="margin-top:14px"><i style="width:' + pct(p.in_use, p.total - p.excluded) + '%"></i></div>';
      }).catch(function (x) { loadError(view.querySelector("#pp"), x, load); });
      loadSubdomains();
    }
    load();
    view.querySelector("#bf").addEventListener("submit", function (e) {
      e.preventDefault();
      var d = Object.fromEntries(new FormData(e.target).entries()); d.minutes = Number(d.minutes);
      runAction(e.target.querySelector("button"), function () { return api("POST", "/api/admin/blocks", d).then(function () { e.target.reset(); toast(t("saved")); load(); }); });
    });
    view.addEventListener("click", function (e) {
      var b;
      if ((b = e.target.closest("[data-sub-page]"))) { subPage = Math.max(1, Number(b.getAttribute("data-sub-page"))); loadSubdomains(); }
      else if ((b = e.target.closest("[data-unblock]"))) runAction(b, function () { return api("DELETE", "/api/admin/blocks/" + encodeURIComponent(b.getAttribute("data-unblock"))).then(load); });
      else if ((b = e.target.closest("[data-rel]"))) confirmBox(t("release_q"), t("release_d"), t("release"), true).then(function (ok) { if (ok) runAction(b, function () { return api("DELETE", "/api/admin/subdomains/" + encodeURIComponent(b.getAttribute("data-rel"))).then(loadSubdomains); }); });
    });
  }

  // ------------------------------------------------------------------ L4 shield and NovaWAF link (admin)
  var SHIELD_LIMITS = [["syn_rate", "sh_syn_rate"], ["syn_burst", "sh_syn_burst"], ["conn_max", "sh_conn_max"], ["client_rate", "sh_client_rate"], ["client_burst", "sh_client_burst"], ["client_conns", "sh_client_conns"], ["udp_rate", "sh_udp_rate"], ["udp_burst", "sh_udp_burst"]];
  var SHIELD_COUNTERS = [["banned", "sh_c_banned"], ["malformed", "sh_c_malformed"], ["syn_flood", "sh_c_syn"], ["conn_limit", "sh_c_conn"], ["udp_flood", "sh_c_udp"]];
  function ranges(list) { return (list || []).map(function (r) { return r.from === r.to ? r.from : r.from + "–" + r.to; }).join(", ") || t("na"); }
  function viewShield() {
    shell("shield", t("nav_shield"), '<div class="page-head"><div><h1>' + t("nav_shield") + "</h1><p>" + t("sh_sub") + '</p></div></div><div id="sh-helper"></div><div class="kpis kpis-wrap" id="sh-k">' + skelKpis(4) + '</div><form id="sh-form" novalidate><div class="empty" role="status">' + t("loading") + "</div></form>");
    var view = document.getElementById("view"), form = document.getElementById("sh-form"), settings = null;
    function paintStatus(d) {
      var helper = view.querySelector("#sh-helper");
      helper.innerHTML = d.helper ? (d.last_error ? '<p class="notice notice-warn">' + esc(t("sh_last_error")) + ": " + esc(d.last_error) + "</p>" : "") : '<p class="notice notice-warn">' + esc(d.helper_error || t("sh_no_helper")) + "</p>";
      var st = d.status || {}, c = st.counters || {}, dropped = 0;
      SHIELD_COUNTERS.forEach(function (k) { dropped += Number((c[k[0]] || {}).packets) || 0; });
      var on = d.settings.enabled && st.applied;
      function tile(l, v, s, meter) {
        var m = meter == null ? "" : '<div class="meter"><i class="' + (meter > 90 ? "err" : meter > 70 ? "warn" : "") + '" style="width:' + meter + '%"></i></div>';
        return '<div class="kpi"><div class="l">' + l + '</div><div class="v">' + v + '</div><div class="s wrap">' + (s || "&nbsp;") + "</div>" + m + "</div>";
      }
      view.querySelector("#sh-k").innerHTML =
        tile(t("sh_state"), '<span class="state ' + (on ? "good" : "pending") + '">' + t(on ? "sh_on" : d.settings.enabled ? "sh_pending" : "sh_off") + "</span>", esc(t(d.settings.mode === "attack" ? "sh_mode_attack" : "sh_mode_normal")) + (on && st.applied_at ? " · " + t("sh_since") + " " + date(st.applied_at * 1000) : "")) +
        tile(t("sh_dropped"), num("sh-drop", dropped), t("sh_dropped_s")) +
        tile(t("sh_banned_n"), num("sh-ban", st.banned || 0), t("sh_tracking") + " " + (st.tracking || 0)) +
        tile(t("sh_conntrack"), (st.conntrack || 0) + '<small> / ' + (st.conntrack_max || 0) + "</small>", "", pct(st.conntrack || 0, st.conntrack_max || 0));
      countUp(view.querySelector("#sh-k"));
      var br = view.querySelector("#sh-breakdown");
      if (br) br.innerHTML = SHIELD_COUNTERS.map(function (k) { return "<dt>" + t(k[1]) + "</dt><dd>" + ((c[k[0]] || {}).packets || 0).toLocaleString(lang === "vi" ? "vi-VN" : "en-US") + "</dd>"; }).join("");
    }
    function limitRows(s) {
      return SHIELD_LIMITS.map(function (l) {
        return "<tr><th scope=\"row\">" + t(l[1]) + '</th><td><input type="number" min="1" max="10000000" step="1" inputmode="numeric" name="normal.' + l[0] + '" value="' + esc(s.normal[l[0]]) + '" aria-label="' + t("sh_mode_normal") + " – " + t(l[1]) + '"></td><td><input type="number" min="1" max="10000000" step="1" inputmode="numeric" name="attack.' + l[0] + '" value="' + esc(s.attack[l[0]]) + '" aria-label="' + t("sh_mode_attack") + " – " + t(l[1]) + '"></td></tr>';
      }).join("");
    }
    function paintForm(d) {
      var s = d.settings, p = d.ports || {}, f = d.feed_status || {};
      form.innerHTML = '<div class="cols two"><section class="panel"><div class="panel-head"><h2>' + t("sh_control") + '</h2></div><div class="panel-body">' +
        '<div class="field"><label class="check"><input type="checkbox" name="enabled"' + (s.enabled ? " checked" : "") + "> " + t("sh_enable") + '</label><span class="hint">' + t("sh_enable_hint") + "</span></div>" +
        '<div class="field"><label for="sh-mode">' + t("sh_mode") + '</label><select id="sh-mode" name="mode"><option value="normal"' + (s.mode !== "attack" ? " selected" : "") + ">" + t("sh_mode_normal") + '</option><option value="attack"' + (s.mode === "attack" ? " selected" : "") + ">" + t("sh_mode_attack") + '</option></select><span class="hint">' + t("sh_mode_hint") + "</span></div>" +
        '<div class="field"><label for="sh-allow">' + t("sh_allow") + '</label><textarea id="sh-allow" name="allow" rows="4" spellcheck="false" autocapitalize="none" placeholder="203.0.113.10&#10;198.51.100.0/24">' + esc((s.allow || []).join("\n")) + '</textarea><span class="hint">' + t("sh_allow_hint") + "</span></div>" +
        '<dl class="kv"><dt>' + t("sh_ports_tcp") + '</dt><dd class="mono">' + esc(ranges(p.public_tcp)) + "</dd><dt>" + t("sh_ports_client") + '</dt><dd class="mono">' + esc(p.client_port || t("na")) + "</dd><dt>" + t("sh_ports_udp") + '</dt><dd class="mono">' + esc(ranges(p.udp)) + "</dd><dt>" + t("sh_ports_skip") + '</dt><dd class="mono">' + esc((p.exclude || []).join(", ") || t("na")) + "</dd></dl>" +
        '<h3 class="sub-h">' + t("sh_by_kind") + '</h3><dl class="kv" id="sh-breakdown"></dl>' +
        '</div></section><section class="panel"><div class="panel-head"><h2>' + t("sh_limits") + '</h2></div><div class="panel-body flush"><table class="tbl limits-tbl"><colgroup><col><col class="c-in"><col class="c-in"></colgroup><thead><tr><th scope="col"><span class="sr-only">' + t("sh_limits") + "</span></th><th scope=\"col\">" + t("sh_mode_normal") + "</th><th scope=\"col\">" + t("sh_mode_attack") + "</th></tr></thead><tbody>" + limitRows(s) + '</tbody></table><p class="hint" style="padding:0 16px 14px">' + t("sh_limits_hint") + "</p></div></section></div>" +
        '<section class="panel" style="margin-top:18px"><div class="panel-head"><h2>' + t("sh_feed") + '</h2></div><div class="panel-body"><p class="hint">' + t("sh_feed_hint") + '</p><div class="form-grid two">' +
        '<div class="field"><label for="sh-feed-url">' + t("sh_feed_url") + '</label><input id="sh-feed-url" name="feed.url" type="url" maxlength="300" spellcheck="false" autocapitalize="none" placeholder="https://…/blocklist.txt" value="' + esc(s.feed.url || "") + '"></div>' +
        '<div class="field"><label for="sh-feed-token">' + t("sh_feed_token") + '</label><input id="sh-feed-token" name="feed.token" type="password" autocomplete="off" maxlength="256" value="' + esc(s.feed.token || "") + '"></div></div>' +
        '<div class="field"><label class="check"><input type="checkbox" name="feed.enabled"' + (s.feed.enabled ? " checked" : "") + "> " + t("sh_feed_enable") + "</label></div>" +
        '<p class="hint">' + t("sh_feed_last") + ": " + (f.last_ok ? date(f.last_ok * 1000) + " · " + (f.entries || 0) + " " + t("sh_feed_entries") : t("na")) + (f.error ? ' · <span class="state pending">' + esc(f.error) + "</span>" : "") + "</p>" +
        '<div class="toolbar"><button type="button" class="btn btn-ghost btn-sm" id="sh-feed-refresh">' + ic("refresh") + t("sh_feed_refresh") + "</button></div></div></section>" +
        '<div class="toolbar" style="margin-top:18px"><button class="btn btn-primary" id="sh-save">' + t("save") + '</button><span class="hint">' + t("sh_save_hint") + "</span></div>";
    }
    function values() {
      var fd = form.elements, out = { enabled: fd.enabled.checked, mode: fd.mode.value, normal: {}, attack: {}, allow: [], feed: { enabled: fd["feed.enabled"].checked, url: fd["feed.url"].value.trim(), token: fd["feed.token"].value.trim() } };
      SHIELD_LIMITS.forEach(function (l) { out.normal[l[0]] = Number(fd["normal." + l[0]].value) || 0; out.attack[l[0]] = Number(fd["attack." + l[0]].value) || 0; });
      out.allow = fd.allow.value.split(/[\s,]+/).map(function (x) { return x.trim(); }).filter(Boolean);
      return out;
    }
    function load(first) {
      return api("GET", "/api/admin/shield").then(function (d) {
        if (first) { settings = d.settings; paintForm(d); }
        paintStatus(d);
      }).catch(function (x) { if (first) loadError(form, x, function () { load(true); }); });
    }
    load(true);
    ownTimer(function () { load(false); }, 10000);
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      var v = values(), btn = form.querySelector("#sh-save");
      var risky = v.enabled && (!settings || !settings.enabled);
      (risky ? confirmBox(t("sh_confirm_on"), t("sh_confirm_on_d"), t("sh_enable_btn"), false) : Promise.resolve(true)).then(function (ok) {
        if (ok) runAction(btn, function () { return api("PUT", "/api/admin/shield", v).then(function () { settings = v; toast(t("saved")); return load(false); }); });
      });
    });
    form.addEventListener("click", function (e) {
      var b = e.target.closest("#sh-feed-refresh");
      if (b) runAction(b, function () { return api("POST", "/api/admin/shield/feed/refresh").then(function (f) { toast(t("sh_feed_ok").replace("{n}", f.entries || 0)); }); });
    });
  }

  function viewLink() {
    shell("link", t("nav_link"), '<div class="page-head"><div><h1>' + t("nav_link") + "</h1><p>" + t("lk_sub") + '</p></div></div><div class="kpis kpis-wrap" id="lk-k">' + skelKpis(4) + '</div><form id="lk-form" novalidate><div class="empty" role="status">' + t("loading") + "</div></form>");
    var view = document.getElementById("view"), form = document.getElementById("lk-form"), cur = null;
    var MODES = ["active", "paused", "revoking", "off"];
    function paint(d) {
      cur = d;
      var good = d.mode === "active";
      view.querySelector("#lk-k").innerHTML =
        kpi(t("lk_state"), '<span class="state ' + (good ? "good" : "pending") + '">' + t("lk_mode_" + d.mode) + "</span>", d.mode === "revoking" && d.revoke_at ? t("lk_revoke_at") + " " + date(d.revoke_at * 1000) : d.last_call ? t("lk_last_call") + " " + date(d.last_call * 1000) : t("lk_never")) +
        kpi(t("lk_origins"), num("lk-o", d.origins || 0), t("lk_origins_s")) +
        kpi(t("lk_apps"), num("lk-a", d.apps || 0), t("lk_apps_s")) +
        kpi(t("lk_suspended"), num("lk-s", d.suspended || 0), "");
      countUp(view.querySelector("#lk-k"));
      form.innerHTML = '<div class="cols two"><section class="panel"><div class="panel-head"><h2>' + t("lk_control") + '</h2></div><div class="panel-body">' +
        '<fieldset class="field opt-list"><legend>' + t("lk_mode") + "</legend>" + MODES.map(function (m) { return '<label class="check"><input type="radio" name="mode" value="' + m + '"' + (d.mode === m ? " checked" : "") + "><span>" + t("lk_mode_" + m) + "<small>" + t("lk_mode_" + m + "_d") + "</small></span></label>"; }).join("") + "</fieldset>" +
        '<div class="field"><label for="lk-peer">' + t("lk_peer") + '</label><input id="lk-peer" name="peer" type="url" maxlength="200" spellcheck="false" autocapitalize="none" placeholder="https://novawaf.tech" value="' + esc(d.peer || "") + '"><span class="hint">' + t("lk_peer_hint") + "</span></div>" +
        '<div class="field"><label for="lk-grace">' + t("lk_grace") + '</label><input id="lk-grace" name="grace_days" type="number" min="0" max="90" step="1" inputmode="numeric" value="' + esc(d.grace_days == null || (!d.grace_days && d.mode === "off") ? 7 : d.grace_days) + '"><span class="hint">' + t("lk_grace_hint") + "</span></div>" +
        '<div class="toolbar"><button class="btn btn-primary" id="lk-save">' + t("save") + "</button></div></div></section>" +
        '<section class="panel"><div class="panel-head"><h2>' + t("lk_key") + '</h2></div><div class="panel-body"><dl class="kv"><dt>' + t("lk_key_cur") + '</dt><dd class="mono">' + esc(d.key_set ? d.key_hint : t("lk_key_none")) + "</dd>" +
        (d.prev_until && d.prev_until * 1000 > Date.now() ? "<dt>" + t("lk_key_prev") + "</dt><dd>" + date(d.prev_until * 1000) + "</dd>" : "") +
        "<dt>" + t("lk_tls") + '</dt><dd class="mono">' + esc(d.tls_backend || t("lk_tls_off")) + "</dd><dt>" + t("lk_api") + '</dt><dd class="mono">' + esc(siteBase() + "/api/link/v1") + "</dd></dl>" +
        '<div id="lk-newkey"></div><p class="hint">' + t("lk_key_hint") + '</p><div class="toolbar"><button type="button" class="btn btn-ghost btn-sm" id="lk-rotate">' + ic("refresh") + t(d.key_set ? "lk_key_rotate" : "lk_key_make") + "</button></div></div></section></div>";
    }
    function showKey(k) {
      var box = form.querySelector("#lk-newkey");
      if (box && k) box.innerHTML = '<p class="notice notice-warn">' + t("lk_key_once") + "</p>" + codeRow(k);
    }
    function load() { return api("GET", "/api/admin/link").then(paint).catch(function (x) { loadError(form, x, load); }); }
    load();
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      var fd = form.elements, body = { mode: (form.querySelector('input[name="mode"]:checked') || {}).value || cur.mode, peer: fd.peer.value.trim(), grace_days: Number(fd.grace_days.value) || 0 };
      var btn = form.querySelector("#lk-save"), ask = null;
      if (body.mode === "off" && cur.mode !== "off") ask = [t("lk_confirm_off"), t("lk_confirm_off_d")];
      else if (body.mode === "revoking" && cur.mode !== "revoking") ask = [t("lk_confirm_revoke"), t("lk_confirm_revoke_d").replace("{d}", body.grace_days)];
      (ask ? confirmBox(ask[0], ask[1], t("confirm"), true) : Promise.resolve(true)).then(function (ok) {
        if (ok) runAction(btn, function () { return api("PUT", "/api/admin/link", body).then(function (r) { toast(t("saved")); return load().then(function () { if (r && r.key) showKey(r.key); }); }); });
      });
    });
    form.addEventListener("click", function (e) {
      var b = e.target.closest("#lk-rotate");
      if (!b) return;
      (cur && cur.key_set ? confirmBox(t("lk_key_rotate"), t("lk_key_rotate_d"), t("lk_key_rotate"), true) : Promise.resolve(true)).then(function (ok) {
        if (ok) runAction(b, function () { return api("POST", "/api/admin/link/key").then(function (r) { return load().then(function () { showKey(r.key); }); }); });
      });
    });
  }

  // ------------------------------------------------------------------ overview, activity, motion (9.1)
  // Shared helpers for the user overview, the admin activity feed and the
  // system-page extras. Polling is skipped while the tab is hidden and every
  // timer stops itself once the user navigates away (renderVersion changes).
  function siteBase() { return location.protocol + "//" + location.host; }
  function docsLink(p) { return (lang === "vi" ? "/vi" : "") + p; }
  function reduceMotion() { return window.matchMedia && matchMedia("(prefers-reduced-motion: reduce)").matches; }
  var lastCounts = {};
  // num renders a number that counts up from its previous value on repaint.
  function num(key, v) {
    var from = lastCounts[key]; lastCounts[key] = v;
    if (from == null || reduceMotion()) from = from == null && !reduceMotion() ? 0 : v;
    return '<span data-count="' + v + '" data-from="' + from + '">' + from + "</span>";
  }
  function countUp(root) {
    if (!root) return;
    root.querySelectorAll("[data-count]").forEach(function (el) {
      var to = Number(el.getAttribute("data-count")), from = Number(el.getAttribute("data-from"));
      el.removeAttribute("data-from");
      if (!isFinite(to) || !isFinite(from) || from === to) { el.textContent = to; return; }
      var t0 = performance.now(), d = 650;
      (function step(now) {
        var p = Math.min(1, (now - t0) / d), e = 1 - Math.pow(1 - p, 3);
        el.textContent = Math.round(from + (to - from) * e);
        if (p < 1 && el.isConnected) requestAnimationFrame(step);
      })(t0);
    });
  }
  function skel(lines) { var out = ""; for (var i = 0; i < lines; i++) out += '<span class="skel" style="width:' + (92 - i * 17) + '%"></span>'; return '<div class="skel-wrap" aria-hidden="true">' + out + "</div>"; }
  function skelKpis(n) { var out = ""; for (var i = 0; i < n; i++) out += '<div class="kpi"><span class="skel" style="width:40%"></span><span class="skel skel-lg" style="width:60%"></span><span class="skel" style="width:30%"></span></div>'; return out; }
  // ownTimer runs fn now and every ms while the current view is shown.
  function ownTimer(fn, ms) {
    var version = renderVersion, id = setInterval(function () {
      if (version !== renderVersion) { clearInterval(id); return; }
      if (!document.hidden) fn();
    }, ms);
    fn();
  }
  document.addEventListener("visibilitychange", function () {
    if (!document.hidden && typeof currentRefresh === "function") currentRefresh();
  });
  var currentRefresh = null;

  // Offline banner: API calls fail while offline; say so instead of stale errors.
  (function () {
    var bar = document.createElement("div");
    bar.className = "offline-bar"; bar.setAttribute("role", "status"); bar.setAttribute("aria-live", "polite");
    document.body.appendChild(bar);
    function set(offline) {
      bar.textContent = offline ? t("offline") : t("back_online");
      bar.classList.toggle("show", offline);
      bar.classList.toggle("ok", !offline);
      if (!offline) { bar.classList.add("show"); setTimeout(function () { bar.classList.remove("show"); }, 1800); if (typeof currentRefresh === "function") currentRefresh(); }
    }
    window.addEventListener("offline", function () { set(true); });
    window.addEventListener("online", function () { set(false); });
    if (navigator.onLine === false) set(true);
  })();

  function miniTunnelRows(list) {
    return '<ul class="mini-list">' + list.map(function (tn) {
      return '<li><div class="mini-main">' + protoTag(tn.protocol) + " " + pubLink(tn) + viaTag(tn) + '</div><div class="mini-meta"><span>↑ ' + bytes(tn.bytes_up) + " · ↓ " + bytes(tn.bytes_down) + "</span><span>" + (tn.active_conns || 0) + " " + t("conns").toLowerCase() + "</span><span>" + since(tn.connected_at) + "</span></div></li>";
    }).join("") + "</ul>";
  }

  // ------------------------------------------------------------------ user overview
  function viewHome() {
    var who = esc((me && (me.display_name || me.username)) || "");
    var guides = [["/docs/client", "g_client"], ["/docs/ssh", "g_ssh"], ["/docs/addresses", "g_addresses"], ["/docs/troubleshooting", "g_trouble"]].map(function (g) {
      return '<li><a href="' + docsLink(g[0]) + '" target="_blank" rel="noopener">' + ic("book") + "<span>" + t(g[1]) + "</span>" + ic("arrow") + "</a></li>";
    }).join("");
    shell("home", t("nav_home"), '<div class="page-head"><div><h1>' + t("home_hi") + ", " + who + "</h1><p>" + t("home_sub") + '</p></div><span class="live" id="home-live"><span class="dot"></span>' + t("live") + "</span></div>" +
      '<div class="kpis" id="hk">' + skelKpis(4) + "</div>" +
      '<div class="cols home-cols"><div class="stack">' +
      '<section class="panel"><div class="panel-head"><h2>' + t("start_title") + '</h2><div class="seg" id="hs" role="tablist" aria-label="' + t("start_title") + '"><button type="button" role="tab" data-tab="client">' + t("tab_client") + '</button><button type="button" role="tab" data-tab="ssh">' + t("tab_ssh") + '</button></div></div><div class="panel-body" id="hstart">' + skel(4) + "</div></section>" +
      '<section class="panel"><div class="panel-head"><h2>' + t("live_list") + '</h2><a class="btn btn-ghost btn-sm" href="#/tunnels">' + t("see_all") + '</a></div><div class="panel-body flush" id="hl">' + skel(2) + "</div></section>" +
      '</div><div class="stack">' +
      '<section class="panel"><div class="panel-head"><h2>' + t("names_title") + '</h2><a class="btn btn-ghost btn-sm" href="#/subdomains">' + t("manage") + '</a></div><div class="panel-body" id="hn">' + skel(2) + "</div></section>" +
      '<section class="panel"><div class="panel-head"><h2>' + t("help_title") + '</h2></div><div class="panel-body"><ul class="link-list">' + guides + "</ul></div></section>" +
      "</div></div>");
    var tab = store.get("pv-home-tab") === "ssh" ? "ssh" : "client", data = null, failures = 0;
    var view = document.getElementById("view");
    function paintTabs() {
      view.querySelectorAll("#hs button").forEach(function (b) { var on = b.getAttribute("data-tab") === tab; b.classList.toggle("on", on); b.setAttribute("aria-selected", on ? "true" : "false"); });
    }
    function paintStart() {
      var el = document.getElementById("hstart"); if (!el || !data) return;
      var subs = data.subdomains || [], sub = (subs[0] && subs[0].subdomain) || "myapp";
      if (tab === "client") {
        el.innerHTML = '<p class="qstep"><b>1</b>' + t("step_install") + "</p>" + codeRow("curl -fsSL " + siteBase() + "/install.sh | sh") + codeRow("irm " + siteBase() + "/install.ps1 | iex") +
          '<p class="qstep"><b>2</b>' + t("step_login") + ' <a href="#/account">' + t("nav_account") + "</a></p>" + codeRow("proxvn login <API-KEY>") +
          '<p class="qstep"><b>3</b>' + t("step_run") + "</p>" + codeRow("proxvn http 3000 --subdomain " + sub) + codeRow("proxvn tcp 22") + codeRow("proxvn udp 19132");
      } else {
        var s = data.ssh || {};
        if (!s.enabled) { el.innerHTML = '<div class="empty"><b>' + t("ssh_off_user") + "</b></div>"; return; }
        var base = "ssh " + (s.port_flag ? s.port_flag + " " : "");
        el.innerHTML = '<p class="hint">' + t("ssh_intro") + "</p>" +
          '<p class="qstep"><b>HTTP</b>' + t("ssh_http") + "</p>" + codeRow(base + "-R0:localhost:3000 " + s.host) + codeRow(base + "-R " + sub + ":80:localhost:3000 login@" + s.host) +
          '<p class="qstep"><b>TCP</b>' + t("ssh_tcp") + "</p>" + codeRow(base + "-R0:localhost:22 tcp@" + s.host) + codeRow(base + "-R0:localhost:22 tcp+login@" + s.host) +
          '<p class="qstep"><b>' + ic("activity") + "</b>" + t("ssh_insp") + "</p>" + codeRow(base + "-L4300:localhost:4300 -R0:localhost:3000 login@" + s.host) +
          '<p class="hint">' + t("ssh_fp") + ': <code class="fp">' + esc(s.fingerprint) + '</code> · <a href="' + docsLink("/docs/ssh") + '" target="_blank" rel="noopener">' + t("g_ssh") + "</a></p>";
      }
    }
    function paint(d) {
      data = d;
      var lim = d.limits || {}, tun = d.tunnels || [], subs = d.subdomains || [];
      var up = 0, down = 0, conns = 0, total = 0;
      tun.forEach(function (x) { up += x.bytes_up || 0; down += x.bytes_down || 0; conns += x.active_conns || 0; total += x.total_conns || 0; });
      var hk = document.getElementById("hk"); if (!hk) return;
      hk.innerHTML = kpi(t("k_active"), num("h-act", tun.length) + (lim.tunnels ? "<small> / " + lim.tunnels + "</small>" : ""), lim.tunnels ? t("limit_of") + " " + lim.tunnels : "", lim.tunnels ? pct(tun.length, lim.tunnels) : null) +
        kpi(t("k_traffic_now"), bytes(up + down), "↑ " + bytes(up) + " · ↓ " + bytes(down)) +
        kpi(t("k_conns_now"), num("h-con", conns), total + " " + t("total_conns")) +
        kpi(t("k_names"), num("h-names", subs.length) + (lim.subdomains ? "<small> / " + lim.subdomains + "</small>" : ""), "", lim.subdomains ? pct(subs.length, lim.subdomains) : null);
      countUp(hk);
      document.getElementById("hl").innerHTML = tun.length ? miniTunnelRows(tun.slice(0, 6)) : '<div class="empty"><b>' + t("none_tunnels") + "</b>" + t("no_live") + "</div>";
      var domain = (d.server && d.server.http_domain) || "";
      document.getElementById("hn").innerHTML = subs.length ? '<div class="chips">' + subs.map(function (s) {
        var u = "https://" + s.subdomain + "." + domain;
        return '<a class="chip" href="' + esc(u) + '" target="_blank" rel="noopener">' + ic("globe") + esc(s.subdomain) + "</a>";
      }).join("") + "</div>" : '<div class="empty"><b>' + t("no_names") + '</b><a href="#/subdomains">' + t("manage") + "</a></div>";
      if (!document.querySelector("#hstart .code-row, #hstart .empty")) paintStart();
    }
    function load() {
      return api("GET", "/api/me/summary").then(function (d) {
        failures = 0; var live = document.getElementById("home-live"); if (live) live.classList.remove("off");
        paint(d);
      }).catch(function (x) {
        failures++; var live = document.getElementById("home-live"); if (live) live.classList.add("off");
        if (failures === 1 && !data) loadError(document.getElementById("hk"), x, load);
      });
    }
    paintTabs();
    view.querySelector("#hs").addEventListener("click", function (e) {
      var b = e.target.closest("button[data-tab]"); if (!b) return;
      tab = b.getAttribute("data-tab"); store.set("pv-home-tab", tab); paintTabs(); paintStart();
    });
    currentRefresh = load;
    ownTimer(load, 5000);
  }

  // ------------------------------------------------------------------ admin activity
  var EV_KINDS = ["tunnel_open", "tunnel_close", "tunnel_refused", "tunnel_kick", "ip_block", "ip_unblock"];
  function evBadge(k) { return '<span class="ev ev-' + esc(k) + '">' + esc(t("ev_" + k)) + "</span>"; }
  function clock(unix) { var d = new Date(unix * 1000); return d.toLocaleTimeString(lang === "vi" ? "vi-VN" : "en-GB", { hour: "2-digit", minute: "2-digit", second: "2-digit" }); }
  function eventRows(list, fresh, withActions) {
    return list.map(function (e) {
      var ip = e.ip ? '<span class="mono">' + esc(e.ip) + "</span>" : "";
      var act = withActions && e.ip && e.kind !== "ip_block" && e.kind !== "ip_unblock" ? ' <button type="button" class="btn btn-ghost btn-xs" data-block-ip="' + esc(e.ip) + '" title="' + t("block") + '">' + ic("ban") + "</button>" : "";
      return '<tr class="' + (fresh[e.seq] ? "new" : "") + '"><td class="nowrap" title="' + esc(date(e.time * 1000)) + '">' + clock(e.time) + "</td><td>" + evBadge(e.kind) + (e.count > 1 ? ' <span class="count">×' + e.count + "</span>" : "") + '</td><td class="ev-msg">' + esc(e.message) + (e.user ? ' <span class="muted">· ' + esc(e.user) + "</span>" : "") + "</td><td>" + ip + act + "</td></tr>";
    }).join("");
  }
  function blockIPDialog(ip, done) {
    modal("<h3>" + t("block") + " " + esc(ip) + "</h3><p>" + t("block_d") + '</p><div class="field"><label for="bip-m">' + t("block_for") + '</label><select id="bip-m"><option value="60">' + t("m60") + '</option><option value="1440" selected>' + t("m1440") + '</option><option value="10080">' + t("m10080") + '</option></select></div><div class="field"><label for="bip-r">' + t("reason") + '</label><input id="bip-r" maxlength="200" value="' + esc(t("from_activity")) + '"></div><div class="row"><button class="btn btn-ghost" data-close>' + t("cancel") + '</button><button class="btn btn-danger" data-ok>' + t("block") + "</button></div>",
      function (root, close) {
        root.querySelector("[data-ok]").addEventListener("click", function () {
          runAction(root.querySelector("[data-ok]"), function () {
            return api("POST", "/api/admin/blocks", { ip: ip, minutes: Number(root.querySelector("#bip-m").value), reason: root.querySelector("#bip-r").value }).then(function () { close(); toast(t("saved")); if (done) done(); });
          });
        });
      });
  }
  function viewActivity() {
    shell("activity", t("nav_activity"), '<div class="page-head"><div><h1>' + t("nav_activity") + "</h1><p>" + t("activity_sub") + '</p></div><span class="live" id="act-live"><span class="dot"></span>' + t("live") + "</span></div>" +
      '<div class="kpis" id="ak">' + skelKpis(4) + "</div>" +
      '<div class="panel"><div class="panel-head"><div class="toolbar"><input type="search" id="aq" placeholder="' + t("search_events") + '" aria-label="' + t("search_events") + '"><select id="akind" class="compact" aria-label="' + t("ev_event") + '"><option value="">' + t("ev_all") + "</option>" +
      EV_KINDS.map(function (k) { return '<option value="' + k + '">' + t("ev_" + k) + "</option>"; }).join("") + '</select></div><span class="muted" id="acnt"></span></div><div class="panel-body flush" id="alist">' + skel(5) + "</div></div>");
    var items = [], maxSeq = 0, q = "", kind = "", first = true, view = document.getElementById("view");
    function paint(fresh) {
      var list = items.filter(function (e) { return (!kind || e.kind === kind) && (!q || [e.message, e.ip, e.user, e.tunnel].join(" ").toLowerCase().indexOf(q) >= 0); });
      var el = document.getElementById("alist"); if (!el) return;
      document.getElementById("acnt").textContent = list.length + " / " + items.length;
      el.innerHTML = list.length ? '<div class="scroll-x"><table class="tbl ev-tbl"><thead><tr><th>' + t("ev_time") + "</th><th>" + t("ev_event") + "</th><th>" + t("ev_detail") + "</th><th>IP</th></tr></thead><tbody>" + eventRows(list, fresh || {}, true) + "</tbody></table></div>" : '<div class="empty"><b>' + t("no_events") + "</b></div>";
      var c = { tunnel_open: 0, tunnel_close: 0, tunnel_refused: 0, ip_block: 0 }, hour = Date.now() / 1000 - 3600;
      items.forEach(function (e) { if (e.time >= hour && c[e.kind] != null) c[e.kind] += e.count || 1; });
      var ak = document.getElementById("ak");
      ak.innerHTML = kpi(t("ev_tunnel_open") + " · 1h", num("a-open", c.tunnel_open), "") + kpi(t("ev_tunnel_close") + " · 1h", num("a-close", c.tunnel_close), "") +
        kpi(t("ev_tunnel_refused") + " · 1h", num("a-ref", c.tunnel_refused), "") + kpi(t("ev_ip_block") + " · 1h", num("a-blk", c.ip_block), "");
      countUp(ak);
    }
    function load() {
      return api("GET", "/api/admin/events").then(function (list) {
        var fresh = {};
        (list || []).forEach(function (e) { if (!first && e.seq > maxSeq) fresh[e.seq] = 1; });
        items = list || []; items.forEach(function (e) { maxSeq = Math.max(maxSeq, e.seq); }); first = false;
        var live = document.getElementById("act-live"); if (live) live.classList.remove("off");
        paint(fresh);
      }).catch(function (x) { var live = document.getElementById("act-live"); if (live) live.classList.add("off"); if (!items.length) loadError(document.getElementById("alist"), x, load); });
    }
    view.querySelector("#aq").addEventListener("input", function (e) { q = e.target.value.trim().toLowerCase(); paint(); });
    view.querySelector("#akind").addEventListener("change", function (e) { kind = e.target.value; paint(); });
    view.addEventListener("click", function (e) { var b = e.target.closest("[data-block-ip]"); if (b) blockIPDialog(b.getAttribute("data-block-ip"), load); });
    currentRefresh = load;
    ownTimer(load, 5000);
  }

  // ------------------------------------------------------------------ system extras
  function systemExtras() {
    var view = document.getElementById("view"); if (!view) return;
    view.insertAdjacentHTML("beforeend", '<div class="cols two sys-extra"><section class="panel"><div class="panel-head"><h3>' + t("top_tunnels") + '</h3><a class="btn btn-ghost btn-sm" href="#/all">' + t("see_all") + '</a></div><div class="panel-body flush" id="sx-top">' + skel(3) + "</div></section>" +
      '<section class="panel"><div class="panel-head"><h3>' + t("top_ips") + '</h3></div><div class="panel-body flush" id="sx-ips">' + skel(3) + "</div></section></div>" +
      '<div class="cols two sys-extra"><section class="panel"><div class="panel-head"><h3>' + t("ssh_gw") + '</h3><a class="btn btn-ghost btn-sm" href="' + docsLink("/docs/ssh") + '" target="_blank" rel="noopener">' + t("g_ssh") + '</a></div><div class="panel-body" id="sx-ssh">' + skel(3) + "</div></section>" +
      '<section class="panel"><div class="panel-head"><h3>' + t("recent_events") + '</h3><a class="btn btn-ghost btn-sm" href="#/activity">' + t("see_all") + '</a></div><div class="panel-body flush" id="sx-ev">' + skel(4) + "</div></section></div>");
    onLive(function (snap) {
      var tun = snap.tunnels || [], top = document.getElementById("sx-top"); if (!top) return;
      var byTraffic = tun.slice().sort(function (a, b) { return (b.bytes_up + b.bytes_down) - (a.bytes_up + a.bytes_down); }).slice(0, 6);
      top.innerHTML = byTraffic.length ? miniTunnelRows(byTraffic) : '<div class="empty">' + t("none_tunnels") + "</div>";
      var ips = {};
      tun.forEach(function (x) { var k = x.remote_ip || "?"; ips[k] = ips[k] || { n: 0, b: 0, owners: {} }; ips[k].n++; ips[k].b += x.bytes_up + x.bytes_down; ips[k].owners[x.owner || t("anon")] = 1; });
      var rows = Object.keys(ips).map(function (k) { return [k, ips[k]]; }).sort(function (a, b) { return b[1].n - a[1].n || b[1].b - a[1].b; }).slice(0, 6);
      document.getElementById("sx-ips").innerHTML = rows.length ? '<ul class="mini-list">' + rows.map(function (r) {
        return '<li><div class="mini-main"><span class="mono">' + esc(r[0]) + '</span> <button type="button" class="btn btn-ghost btn-xs" data-block-ip="' + esc(r[0]) + '" title="' + t("block") + '">' + ic("ban") + '</button></div><div class="mini-meta"><span>' + r[1].n + " " + t("tunnels_n") + "</span><span>" + bytes(r[1].b) + "</span><span>" + esc(Object.keys(r[1].owners).join(", ")) + "</span></div></li>";
      }).join("") + "</ul>" : '<div class="empty">' + t("none_tunnels") + "</div>";
      var g = (snap.overview && snap.overview.ssh) || {}, ssh = tun.filter(function (x) { return x.via === "ssh"; }), anon = ssh.filter(function (x) { return x.anonymous; }).length;
      var el = document.getElementById("sx-ssh");
      if (!g.enabled) { el.innerHTML = '<div class="empty"><b>' + t("ssh_off") + "</b>" + t("ssh_enable_hint") + "</div>"; return; }
      var p = g.anon_policy || {};
      el.innerHTML = '<div class="kpis mini">' + kpi(t("ssh_sessions"), num("s-ssh", ssh.length), anon + " " + t("anon_ssh")) + kpi(t("ssh_anon"), g.anonymous ? t("on") : t("off"), g.anonymous ? p.ttl_minutes + " min · " + p.max_per_ip + "/IP" : "") + "</div>" +
        '<dl class="kv"><dt>' + t("ssh_listen") + "</dt><dd>" + esc([g.on_https ? "443 (HTTPS)" : "", g.port ? String(g.port) : ""].filter(Boolean).join(" + ")) + "</dd>" +
        (g.anonymous ? "<dt>" + t("limits") + "</dt><dd>" + esc((p.bandwidth_kbps ? p.bandwidth_kbps + " KB/s · " : "") + (p.quota_mb ? p.quota_mb + " MB · " : "") + p.max_total + " max") + "</dd><dt>" + t("ssh_warn_label") + "</dt><dd>" + (p.warning ? t("on") : t("off")) + "</dd><dt>TCP</dt><dd>" + (p.tcp ? t("on") : t("off")) + "</dd>" : "") +
        '<dt>SSH key</dt><dd class="mono fp">' + esc(g.fingerprint) + "</dd></dl>" + codeRow(g.command || "");
      countUp(el);
    });
    var seen = 0;
    function loadEv() {
      return api("GET", "/api/admin/events?limit=8").then(function (list) {
        var el = document.getElementById("sx-ev"); if (!el) return;
        var fresh = {}; (list || []).forEach(function (e) { if (seen && e.seq > seen) fresh[e.seq] = 1; seen = Math.max(seen, e.seq); });
        el.innerHTML = (list || []).length ? '<div class="scroll-x"><table class="tbl ev-tbl"><tbody>' + eventRows(list, fresh, false) + "</tbody></table></div>" : '<div class="empty">' + t("no_events") + "</div>";
      }).catch(function () {});
    }
    view.addEventListener("click", function (e) { var b = e.target.closest("[data-block-ip]"); if (b) blockIPDialog(b.getAttribute("data-block-ip")); });
    ownTimer(loadEv, 8000);
  }

  // ------------------------------------------------------------------ blog administration
  function postValues(fields, status) {
    return {
      language: fields.language.value, slug: fields.slug.value.trim(), title: fields.title.value.trim(),
      description: fields.description.value.trim(), author: fields.author.value.trim(),
      content: fields.content.value, format: fields.format.value, status: status
    };
  }
  function postErrors(values) {
    var errors = [];
    ["title", "description", "content"].forEach(function (name) { if (!values[name] || !values[name].trim()) errors.push({ name: name, message: t("post_required") }); });
    [["title", 180], ["description", 320], ["author", 120]].forEach(function (rule) { if (Array.from(values[rule[0]] || "").length > rule[1]) errors.push({ name: rule[0], message: t("post_" + rule[0] + "_invalid") }); });
    if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(values.slug || "") || values.slug.length > 120) errors.push({ name: "slug", message: t("post_slug_invalid") });
    if (new Blob([values.content || ""]).size > 256 * 1024) errors.push({ name: "content", message: t("post_content_invalid") });
    if (values.format !== "markdown" && values.format !== "html") errors.push({ name: "format", message: t("post_format_invalid") });
    if (values.language !== "en" && values.language !== "vi") errors.push({ name: "language", message: t("post_language_invalid") });
    if (values.status !== "draft" && values.status !== "published") errors.push({ name: "status", message: t("post_status_invalid") });
    return errors;
  }
  function postSlug(title) {
    return String(title || "").toLowerCase().replace(/đ/g, "d").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 120).replace(/-+$/g, "");
  }
  function postPublicPath(post) { return (post.language === "vi" ? "/vi" : "") + "/blog/" + encodeURIComponent(post.slug); }
  function postPublicChecks() {
    return '<section class="panel posts-public"><div class="panel-body"><h2>' + t("public_checks") + '</h2><p class="hint">' + t("post_public_hint") + '</p><div class="public-checks"><a href="/blog/" target="_blank" rel="noopener noreferrer">Blog EN</a><a href="/vi/blog/" target="_blank" rel="noopener noreferrer">Blog VI</a><a href="/rss.xml" target="_blank" rel="noopener noreferrer">RSS EN</a><a href="/vi/rss.xml" target="_blank" rel="noopener noreferrer">RSS VI</a><a href="/robots.txt" target="_blank" rel="noopener noreferrer">robots.txt</a><a href="/sitemap.xml" target="_blank" rel="noopener noreferrer">sitemap.xml</a><a href="/llms.txt" target="_blank" rel="noopener noreferrer">llms.txt</a></div></div></section>';
  }
  function viewPosts() {
    if (!me || me.role !== "admin") return;
    var editID = hashParam("edit"), creating = hashParam("new") === "1";
    if (editID || creating) return viewPostEditor(editID);
    shell("posts", t("nav_posts"), '<div class="page-head"><div><h1>' + t("nav_posts") + '</h1><p>' + t("posts_sub") + '</p></div><a class="btn btn-primary" href="#/posts?new=1">' + ic("book") + t("post_new") + '</a></div><section class="panel"><div class="panel-head posts-list-head"><h2>' + t("nav_posts") + ' <span class="hint" id="posts-count" role="status" aria-live="polite"></span></h2><div class="toolbar posts-filters" role="search" aria-label="' + t("post_filter") + '"><div><label class="sr-only" for="posts-search">' + t("post_search") + '</label><input id="posts-search" type="search" placeholder="' + t("post_search") + '"></div><div><label class="sr-only" for="posts-status">' + t("post_all_status") + '</label><select id="posts-status"><option value="">' + t("post_all_status") + '</option><option value="published">' + t("post_published") + '</option><option value="draft">' + t("post_draft") + '</option></select></div><div><label class="sr-only" for="posts-language">' + t("post_language") + '</label><select id="posts-language"><option value="">' + t("post_all_languages") + '</option><option value="vi">Tiếng Việt</option><option value="en">English</option></select></div><button type="button" class="btn btn-ghost btn-sm" id="posts-refresh">' + ic("refresh") + t("refresh") + '</button></div></div><div id="posts-list" aria-busy="true"><div class="empty" role="status">' + t("loading") + '</div></div><div class="pagination" id="posts-pages"></div></section>' + postPublicChecks());
    var view = document.getElementById("view"), list = view.querySelector("#posts-list"), posts = [], total = 0, pages = 1, page = 1, pageSize = 25, timer = null;
    var search = view.querySelector("#posts-search"), status = view.querySelector("#posts-status"), language = view.querySelector("#posts-language");
    function paint() {
      view.querySelector("#posts-count").textContent = String(total);
      list.setAttribute("aria-busy", "false");
      var pg = view.querySelector("#posts-pages");
      if (pg) pg.innerHTML = pagerControls(page, pages, "data-post-page");
      if (!posts.length) { list.innerHTML = '<div class="empty"><b>' + t((search.value.trim() || status.value || language.value) ? "no_results" : "post_none") + '</b><p>' + t((search.value.trim() || status.value || language.value) ? "post_no_matches" : "post_none_hint") + '</p></div>'; return; }
      list.innerHTML = '<ul class="posts-list">' + posts.map(function (post) {
        return '<li class="post-list-item"><div class="post-list-main"><div class="post-list-meta"><span class="state ' + (post.status === "published" ? "good" : "pending") + '">' + t(post.status === "published" ? "post_published" : "post_draft") + '</span><span class="chip">' + esc(post.language === "vi" ? "VI" : "EN") + '</span></div><h3><a href="#/posts?edit=' + encodeURIComponent(post.id) + '">' + esc(post.title) + '</a></h3><p class="hint post-list-summary">' + esc(post.description) + '</p><p class="hint post-list-url">' + esc(postPublicPath(post)) + '</p><p class="hint">' + t("post_updated") + ': ' + date(post.updated_at) + '</p></div><div class="post-list-actions"><a class="btn btn-ghost btn-sm" href="#/posts?edit=' + encodeURIComponent(post.id) + '">' + t("post_edit") + '</a>' + (post.status === "published" ? '<a class="btn btn-ghost btn-sm" href="' + esc(postPublicPath(post)) + '" target="_blank" rel="noopener noreferrer">' + t("post_view") + '</a>' : '') + '<button type="button" class="btn btn-ghost btn-sm post-delete" data-post-delete="' + esc(post.id) + '">' + t("del") + '<span class="sr-only">: ' + esc(post.title) + '</span></button></div></li>';
      }).join("") + '</ul>';
    }
    function load() {
      list.setAttribute("aria-busy", "true");
      list.innerHTML = '<div class="empty" role="status">' + t("loading") + '</div>';
      var qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
      if (search.value.trim()) qs.set("q", search.value.trim());
      if (status.value) qs.set("status", status.value);
      if (language.value) qs.set("language", language.value);
      return api("GET", "/api/admin/posts?" + qs.toString()).then(function (result) {
        posts = Array.isArray(result.posts) ? result.posts : [];
        total = Number(result.total != null ? result.total : posts.length);
        pages = Math.max(1, Number(result.total_pages || 1));
        page = Math.min(page, pages);
        paint();
      }).catch(function (error) { list.setAttribute("aria-busy", "false"); loadError(list, error, load); });
    }
    search.addEventListener("input", function () { page = 1; clearTimeout(timer); timer = setTimeout(load, 220); });
    status.addEventListener("change", function () { page = 1; load(); });
    language.addEventListener("change", function () { page = 1; load(); });
    view.querySelector("#posts-pages").addEventListener("click", function (event) {
      var b = event.target.closest("[data-post-page]"); if (!b) return;
      page = Math.max(1, Number(b.getAttribute("data-post-page"))); load();
    });
    view.querySelector("#posts-refresh").addEventListener("click", function (event) { runAction(event.currentTarget, load); });
    list.addEventListener("click", function (event) {
      var button = event.target.closest("[data-post-delete]"); if (!button) return;
      confirmBox(t("post_delete_q"), t("post_delete_d"), t("del"), true).then(function (ok) {
        if (ok) runAction(button, function () { return api("DELETE", "/api/admin/posts/" + encodeURIComponent(button.getAttribute("data-post-delete"))).then(function () { toast(t("post_deleted")); return load(); }); });
      });
    });
    load();
  }
  function viewPostEditor(id) {
    shell("posts", t(id ? "post_edit" : "post_new"), '<div class="page-head"><div><a class="post-back" href="#/posts">' + ic("arrow") + t("post_back") + '</a><h1>' + t(id ? "post_edit" : "post_new") + '</h1><p>' + t("post_preview_hint") + '</p></div></div><div id="post-editor" aria-busy="true"><div class="empty" role="status">' + t("loading") + '</div></div>');
    var host = document.getElementById("post-editor");
    function load() {
      return (id ? api("GET", "/api/admin/posts/" + encodeURIComponent(id)) : Promise.resolve({ language: lang, title: "", slug: "", description: "", author: "", content: "", format: "markdown", status: "draft" })).then(mount).catch(function (error) { host.setAttribute("aria-busy", "false"); loadError(host, error, load); });
    }
    function mount(post) {
      if (!host.isConnected) return;
      function field(name, label, hint, control) {
        var fieldID = "post-" + name;
        return '<div class="field"><label for="' + fieldID + '">' + label + '</label>' + control + '<span class="hint" id="' + fieldID + '-hint"' + (hint ? '' : ' hidden') + '>' + hint + '</span><span class="field-error" id="' + fieldID + '-error"></span></div>';
      }
      function attrs(name) { return ' id="post-' + name + '" name="' + name + '" aria-describedby="post-' + name + '-hint post-' + name + '-error"'; }
      function text(name, max, extra) { return '<input' + attrs(name) + ' value="' + esc(post[name] || "") + '" maxlength="' + max + '"' + (extra || '') + '>'; }
      host.innerHTML = '<form id="post-form" novalidate><div id="post-errors" class="form-errors" role="alert" tabindex="-1" hidden></div><div class="cols post-editor-layout"><div class="stack"><section class="panel"><div class="panel-head"><h2>' + t("post_content") + '</h2><span class="state ' + (post.status === "published" ? 'good' : 'pending') + '">' + t(post.status === "published" ? "post_published" : "post_draft") + '</span></div><div class="panel-body">' + field("title", t("post_title"), "", text("title", 180, ' required')) + field("description", t("post_description"), t("post_description_hint"), '<textarea' + attrs("description") + ' rows="3" maxlength="320" required>' + esc(post.description || "") + '</textarea>') + field("format", t("post_format"), t(post.format === "html" ? "post_html_hint" : "post_markdown_hint"), '<select' + attrs("format") + '><option value="markdown"' + (post.format !== "html" ? ' selected' : '') + '>Markdown</option><option value="html"' + (post.format === "html" ? ' selected' : '') + '>HTML</option></select>') + field("content", t("post_content"), "", '<textarea' + attrs("content") + ' class="post-content-input" rows="20" required spellcheck="false">' + esc(post.content || "") + '</textarea>') + '</div></section></div><div class="stack"><section class="panel"><div class="panel-head"><h2>' + t("post_language") + ' &amp; URL</h2></div><div class="panel-body">' + field("language", t("post_language"), "", '<select' + attrs("language") + '><option value="vi"' + (post.language === "vi" ? ' selected' : '') + '>Tiếng Việt</option><option value="en"' + (post.language !== "vi" ? ' selected' : '') + '>English</option></select>') + field("slug", t("post_slug"), t("post_slug_hint"), text("slug", 120, ' required spellcheck="false" autocapitalize="none"')) + field("author", t("post_author"), t("post_author_hint"), text("author", 120)) + '<p class="hint post-editor-url" id="post-public-url"></p><p class="hint">' + t(post.status === "published" ? "post_status_published" : "post_status_draft") + '</p>' + (post.updated_at ? '<p class="hint">' + t("post_updated") + ': ' + date(post.updated_at) + '</p>' : '') + '</div></section>' + postPublicChecks() + '</div></div><div class="savebar post-savebar"><div><span class="save-status" id="post-save-status" role="status" aria-live="polite"></span></div><div class="toolbar"><button type="button" class="btn btn-ghost" id="post-preview-button">' + t("post_preview") + '</button>' + (post.status === "published" ? '<button type="button" class="btn btn-ghost" id="post-unpublish">' + t("post_unpublish") + '</button>' : '<button type="button" class="btn btn-ghost" id="post-save-draft">' + t("post_save_draft") + '</button>') + '<button type="submit" class="btn btn-primary" id="post-save">' + t(post.status === "published" ? "post_update" : "post_publish") + '</button>' + (id ? '<button type="button" class="btn btn-ghost post-delete" id="post-delete">' + t("del") + '</button>' : '') + '</div></div></form><section class="panel post-preview-panel" id="post-preview-panel" hidden><div class="panel-head"><h2 id="post-preview-heading" tabindex="-1">' + t("post_preview") + '</h2><span class="hint" id="post-preview-state" role="status" aria-live="polite"></span></div><div class="panel-body" id="post-preview-output"></div></section>';
      host.setAttribute("aria-busy", "false");
      var form = host.querySelector("#post-form"), fields = form.elements, baseline = JSON.stringify(postValues(fields, post.status)), saving = false, previewed = false, slugManual = !!post.slug;
      var saveStatus = form.querySelector("#post-save-status"), previewPanel = host.querySelector("#post-preview-panel"), previewState = host.querySelector("#post-preview-state");
      function dirty() { return JSON.stringify(postValues(fields, post.status)) !== baseline; }
      function paintState() {
        var changed = dirty(); form.dataset.dirty = changed ? "true" : "false";
        saveStatus.textContent = t(saving ? "saving" : changed || !id ? "unsaved" : "saved_state");
        var values = postValues(fields, post.status), url = form.querySelector("#post-public-url");
        url.textContent = postPublicPath(values);
        if (post.status === "published" && id) { var link = document.createElement("a"); link.href = postPublicPath(post); link.target = "_blank"; link.rel = "noopener noreferrer"; link.textContent = t("post_view"); url.appendChild(document.createElement("br")); url.appendChild(link); }
      }
      postEditorGuard = { hash: location.hash, dirty: function () { return form.isConnected && dirty(); }, clear: function () { baseline = JSON.stringify(postValues(fields, post.status)); form.dataset.dirty = "false"; } };
      function clearCorrectedErrors() {
        var errors = postErrors(postValues(fields, post.status));
        form.querySelectorAll("[aria-invalid]").forEach(function (control) {
          if (errors.some(function (error) { return error.name === control.name; })) return;
          control.removeAttribute("aria-invalid"); form.querySelector("#post-" + control.name + "-error").textContent = "";
          var item = form.querySelector('#post-errors a[href="#post-' + control.name + '"]'); if (item) item.parentNode.remove();
        });
        var summary = form.querySelector("#post-errors"); if (!summary.querySelector("li, p")) summary.hidden = true;
      }
      form.addEventListener("input", function (event) {
        if (event.target === fields.slug) slugManual = !!fields.slug.value;
        if (event.target === fields.title && !slugManual) fields.slug.value = postSlug(fields.title.value);
        clearCorrectedErrors();
        if (previewed) previewState.textContent = t("post_preview_stale");
        paintState();
      });
      form.addEventListener("change", function (event) {
        if (event.target === fields.format) form.querySelector("#post-format-hint").textContent = t(fields.format.value === "html" ? "post_html_hint" : "post_markdown_hint");
        clearCorrectedErrors();
        if (previewed) previewState.textContent = t("post_preview_stale");
        paintState();
      });
      function showErrors(errors, message) {
        form.querySelectorAll("[aria-invalid]").forEach(function (control) { control.removeAttribute("aria-invalid"); });
        form.querySelectorAll(".field-error").forEach(function (node) { node.textContent = ""; });
        var summary = form.querySelector("#post-errors");
        summary.hidden = !errors.length && !message;
        summary.innerHTML = '<h2>' + t("post_error_title") + '</h2>' + (message ? '<p>' + esc(message) + '</p>' : '') + (errors.length ? '<ul>' + errors.map(function (error) { var target = fields[error.name]; if (target) { target.setAttribute("aria-invalid", "true"); form.querySelector("#post-" + error.name + "-error").textContent = error.message; } return '<li><a href="#post-' + error.name + '">' + esc(error.message) + '</a></li>'; }).join("") + '</ul>' : '');
        if (!summary.hidden) summary.focus();
      }
      form.querySelector("#post-errors").addEventListener("click", function (event) { var link = event.target.closest('a[href^="#post-"]'); if (link) { event.preventDefault(); var control = form.querySelector(link.getAttribute("href")); if (control) control.focus(); } });
      function busy(value) {
        saving = value; form.setAttribute("aria-busy", value ? "true" : "false");
        form.querySelectorAll("button, input, select, textarea").forEach(function (control) { control.disabled = value; });
        paintState();
      }
      function save(status) {
        if (saving) return Promise.resolve();
        var values = postValues(fields, status), errors = postErrors(values); showErrors(errors);
        if (errors.length) return Promise.resolve();
        busy(true);
        return api(id ? "PUT" : "POST", "/api/admin/posts" + (id ? "/" + encodeURIComponent(id) : ""), values).then(function (saved) {
          postEditorGuard.clear(); postEditorGuard = null; toast(t("post_saved"));
          if (id) viewPostEditor(id); else { location.hash = "#/posts?edit=" + encodeURIComponent(saved.id); }
        }).catch(function (error) { if (error.message && form.isConnected) { showErrors(error.status === 409 ? [{ name: "slug", message: error.message }] : [], error.status === 409 ? "" : error.message); } }).then(function () { if (form.isConnected) busy(false); });
      }
      form.addEventListener("submit", function (event) { event.preventDefault(); save("published"); });
      var draft = form.querySelector("#post-save-draft"); if (draft) draft.addEventListener("click", function () { save("draft"); });
      var unpublish = form.querySelector("#post-unpublish"); if (unpublish) unpublish.addEventListener("click", function () { confirmBox(t("post_unpublish_q"), t("post_unpublish_d"), t("post_unpublish"), true).then(function (ok) { if (ok) save("draft"); }); });
      var remove = form.querySelector("#post-delete"); if (remove) remove.addEventListener("click", function () {
        confirmBox(t("post_delete_q"), t("post_delete_d"), t("del"), true).then(function (ok) { if (ok) runAction(remove, function () { return api("DELETE", "/api/admin/posts/" + encodeURIComponent(id)).then(function () { postEditorGuard.clear(); postEditorGuard = null; toast(t("post_deleted")); location.hash = "#/posts"; }); }); });
      });
      form.querySelector("#post-preview-button").addEventListener("click", function (event) {
        var button = event.currentTarget, values = postValues(fields, post.status), errors = postErrors(values); showErrors(errors); if (errors.length) return;
        var previewVersion = JSON.stringify(values); previewPanel.hidden = false; previewState.textContent = t("post_preview_loading");
        runAction(button, function () { return api("POST", "/api/admin/posts/preview", values).then(function (result) {
          if (!host.isConnected) return;
          var frame = document.createElement("iframe"); frame.className = "post-preview-frame"; frame.title = t("post_preview"); frame.setAttribute("sandbox", ""); frame.setAttribute("referrerpolicy", "no-referrer");
          frame.srcdoc = '<!doctype html><html lang="' + esc(values.language) + '"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src &#39;none&#39;; img-src https: http: data:; style-src &#39;unsafe-inline&#39;; base-uri &#39;none&#39;; form-action &#39;none&#39;"><style>:root{color-scheme:light}body{font:16px/1.75 system-ui,sans-serif;margin:24px auto;padding:0 20px;max-width:760px;overflow-wrap:anywhere;background:#ffffff;color:#171717}h1,h2,h3{line-height:1.25}h1{font-size:2rem}img,video,iframe{max-width:100%;height:auto}pre{overflow:auto;padding:16px;background:#f3f3f3;border:1px solid #dedede;border-radius:8px}code{font-family:monospace}table{border-collapse:collapse;width:100%;display:block;overflow:auto}td,th{padding:8px;border:1px solid #dedede}a{color:#171717;text-decoration:underline;text-underline-offset:3px}blockquote{margin-inline:0;padding-left:16px;border-left:3px solid #b5b5b5}</style></head><body><article><h1>' + esc(values.title) + '</h1><p>' + esc(values.description) + '</p><p><small>' + esc(values.author || "ProxVN") + '</small></p>' + String(result.html || "") + '</article></body></html>';
          var output = host.querySelector("#post-preview-output"); output.replaceChildren(frame); previewed = true;
          previewState.textContent = JSON.stringify(postValues(fields, post.status)) === previewVersion ? "" : t("post_preview_stale");
          host.querySelector("#post-preview-heading").focus();
        }).catch(function (error) { if (error.message) { previewState.textContent = error.message; toast(error.message, true); } }); });
      });
      paintState();
    }
    load();
  }

  function connectionValues(fields) {
    return {
      tunnel_host: fields.tunnel_host.value.trim(),
      tunnel_port: Number(fields.tunnel_port.value),
      public_host: fields.public_host.value.trim(),
      current_cert_pin: fields.current_cert_pin.value.trim().toLowerCase(),
      next_cert_pin: fields.next_cert_pin.value.trim().toLowerCase()
    };
  }
  function connectionErrors(values) {
    var errors = [];
    ["tunnel_host", "public_host"].forEach(function (name) {
      var host = values[name], valid = false;
      host = host.replace(/\.$/, "");
      if (host && host.length <= 253 && !/[\s/@?#\\]/.test(host)) {
        if (host.indexOf(":") >= 0) {
          // URL validates IPv6 literals; a port is never accepted as part of a host.
          try { var ip = host.replace(/^\[|\]$/g, ""); valid = new URL("http://[" + ip + "]/").hostname.indexOf(":") >= 0; } catch (error) {}
        } else {
          valid = host.split(".").every(function (label) { return /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(label); });
          if (/^[0-9.]+$/.test(host)) valid = host.split(".").length === 4 && host.split(".").every(function (part) { return /^\d{1,3}$/.test(part) && Number(part) <= 255; });
        }
      }
      if (!valid) errors.push({ name: name, message: t("connection_validate_host") });
    });
    if (!Number.isInteger(values.tunnel_port) || values.tunnel_port < 1 || values.tunnel_port > 65535) errors.push({ name: "tunnel_port", message: t("connection_validate_port") });
    ["current_cert_pin", "next_cert_pin"].forEach(function (name) { if (values[name] && !/^[a-f0-9]{64}$/i.test(values[name])) errors.push({ name: name, message: t("connection_validate_pin") }); });
    if (values.current_cert_pin && values.current_cert_pin === values.next_cert_pin && /^[a-f0-9]{64}$/i.test(values.current_cert_pin)) errors.push({ name: "next_cert_pin", message: t("connection_validate_duplicate_pin") });
    return errors;
  }
  function viewConnection() {
    if (!me || me.role !== "admin") return;
    shell("connection", t("nav_connection"), '<div class="page-head"><div><h1>' + t("nav_connection") + '</h1><p>' + t("connection_sub") + '</p></div></div><form id="connection-form" novalidate aria-busy="true"><div class="empty" role="status">' + t("loading") + '</div></form>');
    var form = document.getElementById("connection-form");
    api("GET", "/api/admin/connection-settings").then(function (settings) {
      function field(name, title, hint, type) {
        var id = "connection-" + name, attrs = ' id="' + id + '" name="' + name + '" aria-describedby="' + id + '-hint ' + id + '-error" spellcheck="false" autocapitalize="none"';
        var control = type === "pin" ? '<textarea' + attrs + ' rows="2" class="pin-input" maxlength="64">' + esc(settings[name] || "") + '</textarea>' : '<input' + attrs + ' type="' + (type || 'text') + '" value="' + esc(settings[name] == null ? '' : settings[name]) + '"' + (type === 'number' ? ' min="1" max="65535" step="1" inputmode="numeric"' : ' maxlength="253"') + ' required>';
        return '<div class="field"><label for="' + id + '">' + title + '</label>' + control + '<span class="hint" id="' + id + '-hint">' + hint + '</span><span class="field-error" id="' + id + '-error"></span></div>';
      }
      form.innerHTML = '<div id="connection-errors" class="form-errors" role="alert" tabindex="-1" hidden></div><div class="cols connection-layout"><div class="stack"><section class="panel"><div class="panel-head"><h2>' + t("connection_endpoint") + '</h2></div><div class="panel-body"><div class="form-grid endpoint-grid">' + field('tunnel_host', t('connection_host'), t('connection_host_hint')) + field('tunnel_port', t('connection_port'), '1–65535', 'number') + '</div>' + field('public_host', t('connection_public_host'), t('connection_public_hint')) + '</div></section><section class="panel"><div class="panel-head"><h2>' + t("connection_certificates") + '</h2>' + ic('shield') + '</div><div class="panel-body">' + field('current_cert_pin', t('connection_current_pin'), t('connection_current_hint'), 'pin') + field('next_cert_pin', t('connection_next_pin'), t('connection_next_hint'), 'pin') + '<div class="installed-pin"><span class="hint">' + t('connection_installed_pin') + '</span><code id="installed-pin"></code></div></div></section></div><div class="stack"><section class="panel"><div class="panel-head"><h2>' + t("connection_discovery") + '</h2></div><div class="panel-body"><span class="state" id="connection-discovery-state"></span><p class="hint connection-description">' + t("connection_discovery_hint") + '</p><div id="connection-discovery-url"></div></div></section><section class="panel migration-panel"><div class="panel-head"><h2>' + t("connection_migration") + '</h2></div><div class="panel-body"><ol class="migration-steps"><li>' + t('connection_step_1') + '</li><li>' + t('connection_step_2') + '</li><li>' + t('connection_step_3') + '</li></ol><p class="hint migration-note">' + t('connection_legacy') + '</p></div></section></div></div><div class="savebar connection-savebar"><div><span class="save-status" id="connection-save-status" role="status" aria-live="polite"></span><p class="hint">' + t("connection_save_hint") + '</p></div><button type="submit" class="btn btn-primary" id="save-connection" disabled>' + ic('check') + t("save") + '</button></div>';
      form.setAttribute("aria-busy", "false");
      var fields = form.elements, baseline = JSON.stringify(connectionValues(fields)), saving = false;
      function paintMetadata(data) {
        form.querySelector('#installed-pin').textContent = data.installed_cert_pin || t('connection_no_pin');
        var state = form.querySelector('#connection-discovery-state');
        state.textContent = t(data.discovery_ready ? 'connection_discovery_ready' : 'connection_discovery_unavailable');
        state.className = 'state ' + (data.discovery_ready ? 'good' : 'pending');
        form.querySelector('#connection-discovery-url').innerHTML = data.discovery_url ? codeRow(data.discovery_url) : '';
      }
      function paintSave() {
        var dirty = JSON.stringify(connectionValues(fields)) !== baseline;
        form.dataset.dirty = dirty ? 'true' : 'false';
        form.querySelector('#connection-save-status').textContent = t(saving ? 'saving' : dirty ? 'unsaved' : 'saved_state');
        var button = form.querySelector('#save-connection');
        button.disabled = saving || !dirty;
        button.setAttribute('aria-busy', saving ? 'true' : 'false');
      }
      function clearErrors() {
        form.querySelector('#connection-errors').hidden = true;
        ['tunnel_host', 'tunnel_port', 'public_host', 'current_cert_pin', 'next_cert_pin'].forEach(function (name) {
          fields[name].removeAttribute('aria-invalid');
          form.querySelector('#connection-' + name + '-error').textContent = '';
        });
      }
      function showErrors(errors, message) {
        var summary = form.querySelector('#connection-errors');
        summary.innerHTML = '<h2>' + t('connection_error_title') + '</h2>' + (message ? '<p>' + esc(message) + '</p>' : '') + (errors.length ? '<ul>' + errors.map(function (error) {
          fields[error.name].setAttribute('aria-invalid', 'true');
          form.querySelector('#connection-' + error.name + '-error').textContent = error.message;
          return '<li><a href="#connection-' + error.name + '" data-error-field="' + error.name + '">' + esc(fields[error.name].labels[0].textContent) + ': ' + esc(error.message) + '</a></li>';
        }).join('') + '</ul>' : '');
        summary.hidden = false; summary.focus();
      }
      form.addEventListener('click', function (event) { var link = event.target.closest('[data-error-field]'); if (link) { event.preventDefault(); fields[link.getAttribute('data-error-field')].focus(); } });
      form.addEventListener('input', function () { clearErrors(); paintSave(); });
      form.addEventListener('submit', function (event) {
        event.preventDefault();
        if (saving) return;
        clearErrors();
        var out = connectionValues(fields), errors = connectionErrors(out);
        if (errors.length) { showErrors(errors); return; }
        saving = true; paintSave();
        api('PUT', '/api/admin/connection-settings', out).then(function (result) {
          // Keep new edits made during this save available for a subsequent save.
          baseline = JSON.stringify(out);
          if (result) paintMetadata(result);
          toast(t('connection_saved'));
        }).catch(function (error) { if (error.message && form.isConnected) showErrors([], error.message); }).then(function () { saving = false; if (form.isConnected) paintSave(); });
      });
      paintMetadata(settings); paintSave();
    }).catch(function (error) { form.setAttribute('aria-busy', 'false'); loadError(form, error, viewConnection); });
  }

  function viewSite() {
    shell("site", t("nav_site"), '<div class="page-head"><div><h1>' + t("nav_site") + "</h1><p>" + t("site_sub") + '</p></div></div><form id="sf"><div class="empty" role="status">' + t("loading") + '</div></form>');
    var form = document.getElementById("sf");
    api("GET", "/api/admin/site-settings").then(function (s) {
      s.ad_slots = s.ad_slots || {}; s.sponsor = s.sponsor || {}; s.announcement = s.announcement || {};
      s.security_alerts = s.security_alerts || {};
      function inp(name, label, val, hint, type) { return '<div class="field"><label for="s-' + name + '">' + label + '</label><input id="s-' + name + '" name="' + name + '" type="' + (type || "text") + '" value="' + esc(val == null ? "" : val) + '"' + (hint ? ' aria-describedby="h-' + name + '"' : '') + '>' + (hint ? '<span class="hint" id="h-' + name + '">' + hint + "</span>" : "") + "</div>"; }
      function chk(name, label, val) { return '<div class="field"><label class="check"><input type="checkbox" name="' + name + '"' + (val ? " checked" : "") + "> " + label + "</label></div>"; }
      function panel(title, body) { return '<div class="panel"><div class="panel-head"><h3>' + title + '</h3></div><div class="panel-body">' + body + "</div></div>"; }
      var html = panel(t("readiness"), '<div id="readiness" class="readiness-grid" aria-live="polite"></div><p class="hint">' + t("ads_ready") + '</p><p class="hint">' + (lang === "vi" ? 'Quảng cáo được cá nhân hóa tại EEA, Anh và Thụy Sĩ cần CMP được Google chứng nhận; hãy cấu hình và kiểm tra trong Privacy &amp; messaging của AdSense trước khi bật.' : 'Personalized ads in the EEA, UK and Switzerland require a Google-certified CMP; configure and verify it in AdSense Privacy &amp; messaging before enabling ads.') + '</p><div class="public-checks"><span>' + t("public_checks") + ':</span> ' + [["/ads.txt", "ads.txt"], ["/sitemap.xml", "sitemap.xml"], ["/robots.txt", "robots.txt"], ["/privacy", "Privacy"], ["/terms", "Terms"]].map(function (link) { return '<a href="' + link[0] + '" target="_blank" rel="noopener noreferrer">' + link[1] + ' ↗</a>'; }).join('') + '</div><div id="server-readiness" class="server-readiness"></div>') + '<div class="cols two"><div class="stack">' +
        panel(t("ads"), chk("ads_enabled", t("ads_on"), s.ads_enabled) + inp("adsense_client", t("ads_client"), s.adsense_client, t("ads_client_h")) + '<div class="form-grid two">' + inp("slot_home_mid", t("slot_home"), s.ad_slots.home_mid) + inp("slot_docs_bottom", t("slot_docs"), s.ad_slots.docs_bottom) + "</div>" + inp("slot_docs_side", t("slot_side"), s.ad_slots.docs_side, t("slot_side_h")) + '<div class="field"><label for="s-ads-txt">' + t("ads_txt") + '</label><textarea id="s-ads-txt" name="ads_txt" maxlength="32768">' + esc(s.ads_txt || "") + "</textarea></div>") +
        panel(t("seo"), inp("analytics_id", t("ga"), s.analytics_id, "G-XXXXXXXXXX") + inp("google_verification", t("gsv"), s.google_verification) + inp("bing_verification", t("bing"), s.bing_verification) + '<p class="hint">' + t("seo_hint") + '</p><button type="button" class="btn btn-ghost btn-sm" id="inow">' + t("indexnow") + '</button><div class="hint" style="margin-top:6px">' + t("indexnow_h") + "</div>") +
        panel(t("policy"), chk("allow_registration", t("reg_on"), s.allow_registration) + '<div class="form-grid two">' + inp("max_tunnels_per_user", t("max_t"), s.max_tunnels_per_user, "1–10000", "number") + inp("max_subdomains_per_user", t("max_s"), s.max_subdomains_per_user, t("limits_hint"), "number") + "</div>" + inp("subdomain_idle_days", t("idle_days"), s.subdomain_idle_days, t("idle_hint"), "number")) +
        panel(t("email_settings"), chk("require_email_verification", t("require_email_verification"), s.require_email_verification) + '<div class="field"><label>' + t("security_alerts") + '</label></div>' + chk("alert_new_login", t("alert_new_login"), s.security_alerts.new_login) + chk("alert_password_changed", t("alert_password_changed"), s.security_alerts.password_changed) + chk("alert_api_key", t("alert_api_key"), s.security_alerts.api_key) + '<div class="hint" style="margin-top:6px">' + t("email_settings_hint") + '</div><hr style="border:0;border-top:1px solid var(--border);margin:16px 0"><div class="field"><label for="mail-test-to">' + t("mail_test_to") + '</label><input id="mail-test-to" name="mail_test_to" type="text" inputmode="email" autocomplete="email" placeholder="you@example.com"><span class="hint">' + t("mail_test_to_hint") + '</span></div><div id="mail-status" class="hint" role="status">' + t("mail_status_loading") + '</div><button type="button" class="btn btn-ghost btn-sm" id="mail-test" disabled>' + t("mail_test") + '</button>') +
        '</div><div class="stack">' +
        panel(t("sponsor"), chk("sp_active", t("sp_on"), s.sponsor.active) + inp("sp_label", t("sp_label"), s.sponsor.label) + inp("sp_text", t("sp_text"), s.sponsor.text) + inp("sp_url", t("sp_url"), s.sponsor.url, "", "url")) +
        panel(t("ann"), chk("an_active", t("ann_on"), s.announcement.active) + inp("an_text", t("ann_text"), s.announcement.text) + inp("an_url", t("ann_url"), s.announcement.url, "", "url") + '<div class="field"><label>' + t("ann_level") + '</label><select name="an_level">' + ["info", "warn", "success"].map(function (l) { return '<option value="' + l + '"' + (s.announcement.level === l ? " selected" : "") + ">" + l + "</option>"; }).join("") + "</select></div>") +
        panel(t("contact"), inp("contact_email", t("c_email"), s.contact_email, "", "email") + inp("abuse_email", t("a_email"), s.abuse_email, "", "email") + inp("donate_url", t("donate"), s.donate_url, "", "url")) +
        '</div></div><div class="savebar"><span id="save-status" class="save-status" role="status">' + t("saved_state") + '</span><button type="submit" class="btn btn-primary" id="save-settings" disabled>' + t("save") + '</button></div><div id="settings-error" class="err" role="alert"></div>';
      form.innerHTML = html;
      var fields = form.elements, saving = false, baseline;
      var mailTest = form.querySelector("#mail-test"), mailStatus = form.querySelector("#mail-status");
      api("GET", "/api/admin/mail").then(function (status) {
        var enabled = !!status.enabled;
        mailStatus.textContent = enabled ? t("mail_enabled") + (status.from ? " · " + status.from : "") : t("mail_disabled");
        mailTest.disabled = !enabled;
      }).catch(function () {
        mailStatus.textContent = t("mail_disabled");
        mailTest.disabled = true;
      });
      mailTest.addEventListener("click", function () {
        var recipient = fields.mail_test_to;
        if (recipient.value && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(recipient.value.trim())) { toast(t("mail_test_invalid"), true); recipient.focus(); return; }
        mailTest.disabled = true;
        api("POST", "/api/admin/mail/test", { to: recipient.value.trim() }, 45000).then(function (result) {
          toast(t("mail_test_sent") + (result.to ? ": " + result.to : ""));
        }).catch(function (error) {
          toast(error.message || t("mail_test_failed"), true);
        }).then(function () { mailTest.disabled = false; });
      });
      ["max_tunnels_per_user", "max_subdomains_per_user", "subdomain_idle_days"].forEach(function (name) { fields[name].min = name === "max_tunnels_per_user" ? "1" : "0"; fields[name].max = name === "subdomain_idle_days" ? "3650" : "10000"; fields[name].step = "1"; fields[name].required = true; });
      ["adsense_client", "analytics_id", "google_verification", "bing_verification", "slot_home_mid", "slot_docs_bottom", "slot_docs_side"].forEach(function (name) { fields[name].spellcheck = false; fields[name].autocomplete = "off"; });
      ["google_verification", "bing_verification"].forEach(function (name) { fields[name].maxLength = 512; });
      ["contact_email", "abuse_email"].forEach(function (name) { fields[name].maxLength = 254; });
      function values() {
        var v = function (n) { return fields[n].value.trim(); }, c = function (n) { return !!fields[n].checked; };
        return {
          ads_enabled: c("ads_enabled"), adsense_client: v("adsense_client").replace(/^pub-/, "ca-pub-"), ads_txt: fields.ads_txt.value,
          ad_slots: Object.assign({}, s.ad_slots, { home_mid: v("slot_home_mid"), docs_bottom: v("slot_docs_bottom"), docs_side: v("slot_docs_side") }),
          analytics_id: v("analytics_id"), google_verification: v("google_verification"), bing_verification: v("bing_verification"),
          allow_registration: c("allow_registration"), max_tunnels_per_user: Number(v("max_tunnels_per_user")), max_subdomains_per_user: Number(v("max_subdomains_per_user")), subdomain_idle_days: Number(v("subdomain_idle_days")),
          require_email_verification: c("require_email_verification"),
          security_alerts: { new_login: c("alert_new_login"), password_changed: c("alert_password_changed"), api_key: c("alert_api_key") },
          sponsor: { active: c("sp_active"), label: v("sp_label"), text: v("sp_text"), url: v("sp_url") },
          announcement: { active: c("an_active"), text: v("an_text"), url: v("an_url"), level: v("an_level") },
          contact_email: v("contact_email"), abuse_email: v("abuse_email"), donate_url: v("donate_url")
        };
      }
      function readiness() {
        var d = values(), slots = ["home_mid", "docs_bottom"].filter(function (key) { return /^\d{1,20}$/.test(d.ad_slots[key]); }).length;
        var entries = [[t("ads"), !d.ads_enabled ? t("disabled") : /^ca-pub-\d{16}$/.test(d.adsense_client) && slots ? t("configured") : t("needs_setup"), d.ads_enabled && /^ca-pub-\d{16}$/.test(d.adsense_client) && slots], [t("ga"), /^G-[A-Z0-9]{4,32}$/.test(d.analytics_id) ? t("configured") : t("needs_setup"), /^G-[A-Z0-9]{4,32}$/.test(d.analytics_id)], [t("gsv"), d.google_verification ? t("configured") : t("needs_setup"), !!d.google_verification], [t("contact_ready"), d.contact_email && d.abuse_email ? t("configured") : t("needs_setup"), !!(d.contact_email && d.abuse_email)]];
        form.querySelector("#readiness").innerHTML = entries.map(function (entry) { return '<div class="readiness-item"><span>' + esc(entry[0]) + '</span><strong class="state ' + (entry[2] ? "good" : "pending") + '">' + esc(entry[1]) + '</strong></div>'; }).join('');
        var dirty = JSON.stringify(d) !== baseline;
        form.dataset.dirty = dirty ? "true" : "false";
        form.querySelector("#save-status").textContent = saving ? t("saving") : dirty ? t("unsaved") : t("saved_state");
        form.querySelector("#save-settings").disabled = saving || !dirty;
      }
      function serverReadiness() {
        api("GET", "/api/admin/site-readiness").then(function (report) {
          form.querySelector("#server-readiness").innerHTML = '<div class="hint">' + esc(report.canonical_base) + ' · ' + Number(report.public_pages || 0) + ' URLs</div><ul class="readiness-list">' + (report.checks || []).map(function (check) { return '<li class="' + (check.status === 'pass' ? 'good' : check.status === 'fail' ? 'bad' : 'pending') + '"><span aria-hidden="true">' + (check.status === 'pass' ? '✓' : '!') + '</span> ' + esc(check.message) + '</li>'; }).join('') + '</ul>';
        }).catch(function () {});
      }
      baseline = JSON.stringify(values()); readiness(); serverReadiness();
      form.addEventListener("input", function () { Array.prototype.forEach.call(fields, function (field) { if (field.setCustomValidity) field.setCustomValidity(""); }); form.querySelector("#settings-error").textContent = ""; readiness(); });
      form.addEventListener("change", readiness);
      form.querySelector("#inow").addEventListener("click", function (e) {
        e.target.disabled = true;
        api("POST", "/api/admin/seo/indexnow").then(function (r) { toast(t("indexnow_ok") + " " + r.urls); }).catch(function (x) { toast(x.message, true); }).then(function () { e.target.disabled = false; });
      });
      form.addEventListener("submit", function (e) {
        e.preventDefault();
        if (saving) return;
        var out = values();
        Array.prototype.forEach.call(fields, function (field) { if (field.setCustomValidity) field.setCustomValidity(""); });
        if (out.adsense_client && !/^ca-pub-\d{16}$/.test(out.adsense_client)) fields.adsense_client.setCustomValidity(t("valid_publisher"));
        if (out.ads_enabled && !out.adsense_client) fields.adsense_client.setCustomValidity(t("valid_publisher"));
        ["slot_home_mid", "slot_docs_bottom", "slot_docs_side"].forEach(function (name) { var slot = fields[name].value.trim(); if (slot && !/^\d{1,20}$/.test(slot)) fields[name].setCustomValidity(t("valid_slot")); });
        if (out.analytics_id && !/^G-[A-Z0-9]{4,32}$/.test(out.analytics_id)) fields.analytics_id.setCustomValidity(t("valid_analytics"));
        ["sp_url", "an_url", "donate_url"].forEach(function (name) { var val = fields[name].value.trim(); if (!val) return; try { var url = new URL(val); if (!/^https?:$/.test(url.protocol) || url.username || url.password) throw new Error(); } catch (error) { fields[name].setCustomValidity(t("valid_url")); } });
        if (out.sponsor.active && (!out.sponsor.text || !out.sponsor.url)) fields[!out.sponsor.text ? "sp_text" : "sp_url"].setCustomValidity(t("sponsor_required"));
        if (out.announcement.active && !out.announcement.text) fields.an_text.setCustomValidity(t("announcement_required"));
        if (!form.reportValidity()) return;
        saving = true; readiness();
        api("PUT", "/api/admin/site-settings", out).then(function () {
          // Keep edits made while the request was in flight dirty until their own save.
          baseline = JSON.stringify(out); toast(t("saved")); serverReadiness();
        }).catch(function (x) { form.querySelector("#settings-error").textContent = x.message; toast(x.message, true); }).then(function () { saving = false; readiness(); });
      });
    }).catch(function (x) { if (!x.message || !form.isConnected) return; form.innerHTML = '<div class="empty"><b>' + t("settings_error") + '</b><p>' + esc(x.message) + '</p><button type="button" class="btn btn-ghost" id="retry-settings">' + t("retry") + '</button></div>'; form.querySelector("#retry-settings").addEventListener("click", viewSite); });
  }

  // ------------------------------------------------------------------ render
  function render() {
    if (postEditorGuard && token && postEditorGuard.dirty() && location.hash !== postEditorGuard.hash) {
      var nextHash = location.hash;
      history.replaceState(null, "", postEditorGuard.hash);
      leavePostEditor(function () { location.hash = nextHash; });
      return;
    }
    postEditorGuard = null;
    renderVersion++;
    openModals.slice().reverse().forEach(function (close) { close(); });
    document.body.classList.remove("menu-open");
    clearInterval(pollTimer); liveListeners = []; currentPaint = null; currentRefresh = null;
    var r = route();
    if (r === "forgot" || r === "reset" || r === "verify") return renderAuth(r);
    if (!token) {
      stopLive();
      return renderAuth(r === "register" && pub.allow_registration ? "register" : "login");
    }
    if (!me) {
      api("GET", "/api/profile").then(function (p) { me = { username: p.username, role: p.role, email_verification_blocked: !!p.email_verification_blocked, display_name: p.display_name || "", avatar_url: p.avatar_url || "" }; render(); loadAvatarPreview(me.avatar_url); }).catch(function (err) {
        if (!err.message || !token) return;
        app.innerHTML = '<div class="auth"><div class="auth-card"><h1>ProxVN Console</h1><p class="err" role="alert">' + esc(err.message) + '</p><div class="toolbar"><button class="btn btn-primary" id="retry-session">' + t("retry") + '</button><button class="btn btn-ghost" data-act="logout">' + t("logout") + '</button></div></div></div>';
        document.getElementById("retry-session").addEventListener("click", render);
      });
      return;
    }
    if (me.email_verification_blocked && r.indexOf("account") !== 0) { location.hash = "#/account"; return; }
    var admin = me.role === "admin";
    var adminViews = { system: viewSystem, all: viewAll, activity: viewActivity, users: viewUsers, security: viewSecurity, shield: viewShield, link: viewLink, connection: viewConnection, posts: viewPosts, site: viewSite };
    var userViews = { home: viewHome, tunnels: viewTunnels, subdomains: viewSubdomains, account: function () { viewAccount("profile"); },
      "account/email": function () { viewAccount("email"); }, "account/security": function () { viewAccount("security"); }, "account/data": function () { viewAccount("data"); } };
    if (admin && adminViews[r]) return adminViews[r]();
    if (userViews[r]) { if (!admin) stopLive(); return userViews[r](); }
    location.replace("#/" + (admin ? "system" : "home"));
  }

  api("GET", "/api/public/site").then(function (d) { pub = d || pub; }).catch(function () {}).then(render);
})();
