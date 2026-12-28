package mailing

import (
	"bytes"
	"html/template"
	"strings"
	"time"
)

// Message is one email: a subject, its plain text and the same in HTML. The HTML has no
// external pictures, fonts or styles: mail clients block them, and they would tell who opened it.
type Message struct {
	Subject string
	Text    string
	HTML    string
}

// Block is a paragraph of an email; Code is shown large, for typing in.
type block struct {
	Text string
	Code string
}

// The colors of the site (frontend/src/app/styles/tokens.css): ground, surface, line, ink, muted, ember.
var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark light"><title>{{.Title}}</title></head>
<body style="margin:0;padding:0;background:#161616;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#161616;">
<tr><td align="center" style="padding:32px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:480px;background:#202020;border:1px solid #343434;border-radius:12px;">
<tr><td style="padding:28px 28px 8px;font-family:-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:13px;font-weight:700;letter-spacing:0.08em;text-transform:uppercase;color:#f5a524;">PixelCloud</div>
<h1 style="margin:12px 0 0;font-size:22px;line-height:1.3;font-weight:700;color:#f3f1ec;">{{.Title}}</h1>
</td></tr>
{{range .Blocks}}<tr><td style="padding:12px 28px;font-family:-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
{{if .Code}}<div style="font-family:ui-monospace,'SFMono-Regular',Menlo,Consolas,monospace;font-size:32px;font-weight:700;letter-spacing:0.18em;color:#f5a524;background:#161616;border:1px solid #343434;border-radius:8px;padding:14px 0;text-align:center;">{{.Code}}</div>
{{else}}<p style="margin:0;font-size:15px;line-height:1.55;color:#f3f1ec;">{{.Text}}</p>{{end}}
</td></tr>{{end}}
<tr><td style="padding:16px 28px 28px;font-family:-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<p style="margin:0;font-size:13px;line-height:1.5;color:#a9a59d;">{{.Footer}}</p>
</td></tr>
</table>
</td></tr>
</table>
</body></html>
`))

// compose renders the email in HTML and plain text from the same blocks.
func compose(subject, title, footer string, blocks ...block) Message {
	var html bytes.Buffer

	_ = page.Execute(&html, struct {
		Title, Footer string
		Blocks        []block
	}{title, footer, blocks})

	var text strings.Builder

	text.WriteString(title + "\n\n")

	for _, b := range blocks {
		if b.Code != "" {
			text.WriteString("    " + b.Code + "\n\n")
		} else {
			text.WriteString(b.Text + "\n\n")
		}
	}

	text.WriteString(footer + "\n")

	return Message{Subject: subject, Text: text.String(), HTML: html.String()}
}

const notYou = "If this was not you, reset your password now and make a new recovery file on your account page."

// stamp is the moment of an event as the email tells it, in UTC.
func stamp(at time.Time) string {
	return at.UTC().Format("2 January 2006, 15:04 UTC")
}

// verifyCodeMessage is the code that confirms the email of a new account.
func verifyCodeMessage(code string) Message {
	return compose("Your PixelCloud code: "+code, "Confirm your email",
		"If you did not create a PixelCloud account, ignore this email.",
		block{Text: "Type this code on PixelCloud to confirm your email:"},
		block{Code: code},
		block{Text: "It works for 15 minutes."})
}

// resetCodeMessage is the code that resets a forgotten password.
func resetCodeMessage(code string) Message {
	return compose("Your PixelCloud reset code: "+code, "Reset your password",
		"If you did not ask for it, ignore this email: your password stays as it is.",
		block{Text: "Type this code on PixelCloud to choose a new password:"},
		block{Code: code},
		block{Text: "It works for 15 minutes, once."},
		block{Text: "A new password lets you log in again. Your saves on PixelCloud open only in a browser where they are already open, or with your recovery file."})
}

// passwordChangedMessage tells the player their password was changed on their account page.
func passwordChangedMessage(at time.Time) Message {
	return compose("Your PixelCloud password was changed", "Your password was changed", notYou,
		block{Text: "The password of your PixelCloud account was changed on " + stamp(at) + "."},
		block{Text: "Every other device was logged out."})
}

// passwordResetMessage tells the player their password was reset; how is "with a code from email" or
// "with your recovery file".
func passwordResetMessage(at time.Time, how string) Message {
	return compose("Your PixelCloud password was reset", "Your password was reset", notYou,
		block{Text: "The password of your PixelCloud account was reset " + how + " on " + stamp(at) + "."},
		block{Text: "Every device was logged out."})
}

// recoveryMadeMessage tells the player a new recovery file was made: the old one opens nothing now.
func recoveryMadeMessage(at time.Time) Message {
	return compose("A new PixelCloud recovery file was made", "A new recovery file was made", notYou,
		block{Text: "A new recovery file for your PixelCloud account was made on " + stamp(at) + "."},
		block{Text: "Your earlier recovery file no longer opens your saves."})
}

// deviceAddedMessage tells the player a new device holds the keys to their saves.
func deviceAddedMessage(at time.Time, name string) Message {
	return compose("A new device opens your PixelCloud saves", "A new device opens your saves", notYou,
		block{Text: "On " + stamp(at) + " this device got the keys to your saves: " + name + "."},
		block{Text: "You can remove it on your account page."})
}
