package mailer

import (
	"html"
	"strings"
)

// Templates render bilingual (vi / en) transactional mail. Every template
// returns a Message without a recipient; the caller sets To.

type kv struct{ K, V string }

func vi(lang string) bool { return !strings.HasPrefix(strings.ToLower(lang), "en") }

func pick(lang, viText, enText string) string {
	if vi(lang) {
		return viText
	}
	return enText
}

// layout wraps content in a small, client-safe HTML card (inline styles only).
func layout(site, title, introHTML, button, link string, rows []kv, footHTML string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><body style="margin:0;padding:0;background:#f4f5fb;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;color:#1f2333">`)
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f4f5fb;padding:28px 12px"><tr><td align="center">`)
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border-radius:14px;border:1px solid #e4e6f0">`)
	b.WriteString(`<tr><td style="padding:22px 28px 0;font-weight:800;font-size:18px;color:#4f46e5">ProxVN</td></tr>`)
	b.WriteString(`<tr><td style="padding:14px 28px 6px"><h1 style="margin:0 0 12px;font-size:20px;line-height:1.3">` + html.EscapeString(title) + `</h1>`)
	b.WriteString(`<div style="font-size:15px;line-height:1.6">` + introHTML + `</div>`)
	if len(rows) > 0 {
		b.WriteString(`<table role="presentation" cellpadding="0" cellspacing="0" style="margin:14px 0;font-size:14px;width:100%;background:#f7f7fc;border-radius:10px">`)
		for _, r := range rows {
			b.WriteString(`<tr><td style="padding:8px 12px;color:#6b7086;white-space:nowrap;vertical-align:top">` + html.EscapeString(r.K) + `</td><td style="padding:8px 12px;font-family:Menlo,Consolas,monospace;word-break:break-all">` + html.EscapeString(r.V) + `</td></tr>`)
		}
		b.WriteString(`</table>`)
	}
	if button != "" && link != "" {
		l := html.EscapeString(link)
		b.WriteString(`<p style="margin:22px 0"><a href="` + l + `" style="display:inline-block;background:#4f46e5;color:#ffffff;text-decoration:none;font-weight:700;padding:12px 22px;border-radius:10px">` + html.EscapeString(button) + `</a></p>`)
		b.WriteString(`<p style="font-size:12px;color:#6b7086;word-break:break-all">` + l + `</p>`)
	}
	b.WriteString(`</td></tr><tr><td style="padding:14px 28px 24px;font-size:12px;line-height:1.5;color:#8a8fa5;border-top:1px solid #eef0f6">` + footHTML)
	b.WriteString(`<br><a href="https://` + html.EscapeString(site) + `" style="color:#8a8fa5">` + html.EscapeString(site) + `</a></td></tr></table></td></tr></table></body></html>`)
	return b.String()
}

func textBody(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

func rowsText(rows []kv) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("  " + r.K + ": " + r.V + "\n")
	}
	return b.String()
}

func autoFoot(lang string) string {
	return pick(lang, "Email tự động từ ProxVN, vui lòng không trả lời.", "Automated message from ProxVN, please do not reply.")
}

// VerifyEmail asks the user to confirm their address.
func VerifyEmail(lang, site, username, link string) Message {
	subj := pick(lang, "Xác thực email tài khoản ProxVN", "Verify your ProxVN email")
	intro := pick(lang,
		"Chào <b>"+html.EscapeString(username)+"</b>, bấm nút dưới đây để xác thực email cho tài khoản ProxVN. Link có hiệu lực trong 24 giờ.",
		"Hi <b>"+html.EscapeString(username)+"</b>, click the button below to verify the email for your ProxVN account. The link is valid for 24 hours.")
	foot := pick(lang, "Nếu bạn không tạo tài khoản này, hãy bỏ qua email.", "If you did not create this account, ignore this email.") + " " + autoFoot(lang)
	return Message{Subject: subj,
		HTML: layout(site, subj, intro, pick(lang, "Xác thực email", "Verify email"), link, nil, foot),
		Text: textBody(subj, "", pick(lang, "Mở link sau để xác thực (hiệu lực 24 giờ):", "Open this link to verify (valid 24 hours):"), link, "", pick(lang, "Nếu bạn không tạo tài khoản này, hãy bỏ qua email.", "If you did not create this account, ignore this email."))}
}

// ChangeEmail confirms a new address for an existing account.
func ChangeEmail(lang, site, username, link string) Message {
	subj := pick(lang, "Xác nhận email mới cho ProxVN", "Confirm your new ProxVN email")
	intro := pick(lang,
		"Tài khoản <b>"+html.EscapeString(username)+"</b> vừa yêu cầu dùng địa chỉ này. Bấm nút để xác nhận (hiệu lực 24 giờ).",
		"The account <b>"+html.EscapeString(username)+"</b> asked to use this address. Click to confirm (valid 24 hours).")
	return Message{Subject: subj,
		HTML: layout(site, subj, intro, pick(lang, "Xác nhận email", "Confirm email"), link, nil, autoFoot(lang)),
		Text: textBody(subj, "", link)}
}

// ResetPassword sends a one-time password reset link.
func ResetPassword(lang, site, username, link, ip string) Message {
	subj := pick(lang, "Đặt lại mật khẩu ProxVN", "Reset your ProxVN password")
	intro := pick(lang,
		"Có yêu cầu đặt lại mật khẩu cho tài khoản <b>"+html.EscapeString(username)+"</b>. Link chỉ dùng được một lần và hết hạn sau 30 phút.",
		"Someone asked to reset the password for <b>"+html.EscapeString(username)+"</b>. The link works once and expires in 30 minutes.")
	rows := []kv{{pick(lang, "Yêu cầu từ IP", "Requested from IP"), ip}}
	foot := pick(lang, "Không phải bạn? Bỏ qua email này, mật khẩu sẽ không đổi.", "Not you? Ignore this email and your password stays the same.") + " " + autoFoot(lang)
	return Message{Subject: subj,
		HTML: layout(site, subj, intro, pick(lang, "Đặt mật khẩu mới", "Choose a new password"), link, rows, foot),
		Text: textBody(subj, "", rowsText(rows), link, "", pick(lang, "Không phải bạn? Bỏ qua email này.", "Not you? Ignore this email."))}
}

// Alert kinds for SecurityAlert.
const (
	AlertNewLogin      = "new_login"
	AlertPasswordChg   = "password_changed"
	AlertAPIKey        = "api_key"
	AlertEmailChange   = "email_change"
	AlertPasswordReset = "password_reset"
)

// SecurityAlert tells the user about a sensitive account event.
func SecurityAlert(lang, site, username, kind, ip, userAgent, when, resetLink string) Message {
	var title, what string
	switch kind {
	case AlertNewLogin:
		title = pick(lang, "Đăng nhập mới vào tài khoản ProxVN", "New sign-in to your ProxVN account")
		what = pick(lang, "Tài khoản <b>%s</b> vừa được đăng nhập từ một địa chỉ IP chưa từng dùng.", "Your account <b>%s</b> was just signed in from an IP address it has not used before.")
	case AlertPasswordChg, AlertPasswordReset:
		title = pick(lang, "Mật khẩu ProxVN đã được thay đổi", "Your ProxVN password was changed")
		what = pick(lang, "Mật khẩu của tài khoản <b>%s</b> vừa được thay đổi.", "The password for <b>%s</b> was just changed.")
	case AlertAPIKey:
		title = pick(lang, "API key ProxVN đã được tạo lại", "Your ProxVN API key was regenerated")
		what = pick(lang, "API key của tài khoản <b>%s</b> vừa được tạo lại. Key cũ không còn dùng được, các máy đang chạy cần <code>proxvn login</code> lại.", "The API key for <b>%s</b> was regenerated. The old key no longer works; machines using it must run <code>proxvn login</code> again.")
	case AlertEmailChange:
		title = pick(lang, "Có yêu cầu đổi email tài khoản ProxVN", "Email change requested for your ProxVN account")
		what = pick(lang, "Tài khoản <b>%s</b> vừa yêu cầu đổi sang một email khác. Email chỉ đổi sau khi địa chỉ mới được xác nhận.", "The account <b>%s</b> asked to switch to a different email. It only changes after the new address is confirmed.")
	default:
		title = pick(lang, "Thông báo bảo mật ProxVN", "ProxVN security notice")
		what = "%s"
	}
	intro := strings.Replace(what, "%s", html.EscapeString(username), 1)
	rows := []kv{{pick(lang, "Thời gian", "Time"), when}, {"IP", ip}}
	if userAgent != "" {
		if len(userAgent) > 120 {
			userAgent = userAgent[:120] + "…"
		}
		rows = append(rows, kv{pick(lang, "Thiết bị", "Device"), userAgent})
	}
	advice := pick(lang, "Nếu đúng là bạn, không cần làm gì. Nếu không phải bạn, hãy đặt lại mật khẩu ngay và tạo lại API key.", "If this was you, there is nothing to do. If not, reset your password now and regenerate your API key.")
	button := ""
	if resetLink != "" {
		button = pick(lang, "Đặt lại mật khẩu", "Reset password")
	}
	return Message{Subject: title,
		HTML: layout(site, title, intro+"<br><br>"+advice, button, resetLink, rows, autoFoot(lang)),
		Text: textBody(title, "", stripTags(intro), rowsText(rows), advice, resetLink)}
}

// Announcement is an opt-in news / promotion mail with an unsubscribe link.
func Announcement(lang, site, subject, body, unsubURL string) Message {
	paras := strings.Split(strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n"), "\n\n")
	var h strings.Builder
	for _, p := range paras {
		h.WriteString(`<p style="margin:0 0 12px">` + linkify(strings.ReplaceAll(html.EscapeString(p), "\n", "<br>")) + `</p>`)
	}
	foot := pick(lang, "Bạn nhận email này vì đã đồng ý nhận tin từ ProxVN.", "You receive this because you opted in to ProxVN news.") +
		` <a href="` + html.EscapeString(unsubURL) + `" style="color:#8a8fa5">` + pick(lang, "Hủy đăng ký", "Unsubscribe") + `</a>.`
	return Message{Subject: subject, Bulk: true, UnsubscribeURL: unsubURL,
		HTML: layout(site, subject, h.String(), "", "", nil, foot),
		Text: textBody(subject, "", strings.TrimSpace(body), "", pick(lang, "Hủy đăng ký: ", "Unsubscribe: ")+unsubURL)}
}

// Test is the admin "send a test email" message.
func Test(site string) Message {
	subj := "ProxVN: email test OK"
	intro := "Cấu hình gửi mail của server <b>" + html.EscapeString(site) + "</b> hoạt động.<br>Email sending for <b>" + html.EscapeString(site) + "</b> works."
	return Message{Subject: subj, HTML: layout(site, subj, intro, "", "", nil, "ProxVN"), Text: textBody(subj, "", "Email sending works / Gửi mail hoạt động.")}
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return html.UnescapeString(b.String())
}

// linkify turns bare https:// URLs in already-escaped text into links.
func linkify(escaped string) string {
	var b strings.Builder
	for {
		i := strings.Index(escaped, "https://")
		if i < 0 {
			b.WriteString(escaped)
			return b.String()
		}
		b.WriteString(escaped[:i])
		j := i
		for j < len(escaped) && !strings.ContainsRune(" \t\n<", rune(escaped[j])) {
			j++
		}
		u := escaped[i:j]
		b.WriteString(`<a href="` + u + `" style="color:#4f46e5">` + u + `</a>`)
		escaped = escaped[j:]
	}
}
