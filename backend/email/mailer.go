package email

import (
	"fmt"
	"html"
	"log"
	"os"
	"school-backend/internal/dotenv"
	"school-backend/models"
	"strconv"
	"strings"
	"time"

	"gopkg.in/mail.v2"
)

// The two transports SendEmail can deliver through. See mailProvider.
const (
	providerBrevo = "brevo"
	providerSMTP  = "smtp"
)

// defaultFromName is the display name on outgoing mail when MAIL_FROM_NAME is
// unset.
const defaultFromName = "Richsteve Academy"

// SendEmail delivers one plain-text message.
//
// It is the single seam every email in this application passes through --
// registration confirmations, approval one-time passwords, welcome mail,
// payment receipts, and the admin compose endpoint -- so which transport runs
// underneath is a deployment decision and not a per-caller one.
//
// Two transports exist. SMTP (the original, and still the default) dials the
// server in SMTP_HOST; the Brevo API (see brevo.go) posts over HTTPS. The
// second is not a preference: some hosting platforms drop outbound SMTP
// packets outright, which no SMTP configuration can work around, and the HTTP
// transport is what gets mail out there. mailProvider decides which is used.
func SendEmail(to, subject, body string) error {
	return SendEmailWithHTML(to, subject, body, "")
}

// SendEmailWithHTML delivers a message with a plain-text body and, when
// htmlBody is non-empty, a designed HTML alternative rendered by capable mail
// clients. The text body is always the complete message on its own -- the
// HTML part is presentation, never the only carrier of the content -- so a
// client that shows text loses nothing but the styling.
func SendEmailWithHTML(to, subject, body, htmlBody string) error {
	if err := dotenv.Load(); err != nil {
		return fmt.Errorf("failed to load .env for email config: %w", err)
	}

	to = strings.TrimSpace(to)
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)
	htmlBody = strings.TrimSpace(htmlBody)

	if to == "" || subject == "" || body == "" {
		return fmt.Errorf("email recipient, subject, and body are required")
	}

	provider, err := mailProvider()
	if err != nil {
		return err
	}
	if provider == providerBrevo {
		return sendViaBrevoHTML(to, subject, body, htmlBody)
	}
	return sendViaSMTPHTML(to, subject, body, htmlBody)
}

// mailProvider names the transport SendEmail should use.
//
// MAIL_PROVIDER chooses explicitly when it is set. When it is not, the
// presence of BREVO_API_KEY decides -- which makes adding that one variable to
// an environment the whole of the migration onto the API, while an environment
// that has never heard of Brevo (a developer's laptop, most obviously) keeps
// using SMTP exactly as it did before, with no config change and no surprise.
//
// An unrecognised value is an error rather than a silent fallback to SMTP.
// Quietly mailing through the transport the operator did not ask for would
// turn a typo -- "Bravo", "brevo " with a stray character -- into mail going
// out the path they were trying to move off, which is precisely the failure
// this setting exists to end.
func mailProvider() (string, error) {
	switch p := strings.ToLower(strings.TrimSpace(os.Getenv("MAIL_PROVIDER"))); p {
	case "":
		if strings.TrimSpace(os.Getenv("BREVO_API_KEY")) != "" {
			return providerBrevo, nil
		}
		return providerSMTP, nil
	case providerBrevo, providerSMTP:
		return p, nil
	default:
		return "", fmt.Errorf("unknown MAIL_PROVIDER %q: expected %q or %q", p, providerBrevo, providerSMTP)
	}
}

// sendViaBrevo resolves the Brevo settings and hands off to the API transport.
//
// The sender address is MAIL_FROM, falling back to SMTP_USER -- on an
// environment that has both, the address already proven to be the school's
// mailbox is the right default, and it is the one that has to be registered as
// a verified sender in Brevo anyway.
func sendViaBrevo(to, subject, body string) error {
	return sendViaBrevoHTML(to, subject, body, "")
}

func sendViaBrevoHTML(to, subject, body, htmlBody string) error {
	apiKey := strings.TrimSpace(os.Getenv("BREVO_API_KEY"))
	if apiKey == "" {
		return fmt.Errorf("MAIL_PROVIDER is set to %q but BREVO_API_KEY is empty", providerBrevo)
	}

	fromEmail := strings.TrimSpace(os.Getenv("MAIL_FROM"))
	if fromEmail == "" {
		fromEmail = strings.TrimSpace(os.Getenv("SMTP_USER"))
	}
	if fromEmail == "" {
		return fmt.Errorf("no sender address: set MAIL_FROM (or SMTP_USER) to an address verified as a sender in Brevo")
	}

	fromName := strings.TrimSpace(os.Getenv("MAIL_FROM_NAME"))
	if fromName == "" {
		fromName = defaultFromName
	}

	return sendViaBrevoAPI(apiKey, fromEmail, fromName, to, subject, body, htmlBody)
}

// sendViaSMTP delivers by dialling the SMTP server named in the environment.
func sendViaSMTP(to, subject, body string) error {
	return sendViaSMTPHTML(to, subject, body, "")
}

func sendViaSMTPHTML(to, subject, body, htmlBody string) error {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	portStr := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	user := strings.TrimSpace(os.Getenv("SMTP_USER"))
	password := strings.TrimSpace(os.Getenv("SMTP_PASSWORD"))

	if host == "" || portStr == "" || user == "" || password == "" {
		return fmt.Errorf("SMTP configuration is missing; check SMTP_HOST, SMTP_PORT, SMTP_USER, and SMTP_PASSWORD")
	}

	m := mail.NewMessage()
	m.SetHeader("From", user)
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)
	if htmlBody != "" {
		m.AddAlternative("text/html", htmlBody)
	}

	port, err := strconv.Atoi(portStr)
	if err != nil {
		return fmt.Errorf("invalid SMTP port %q: %w", portStr, err)
	}

	log.Printf("Attempting SMTP delivery to %s via %s:%d", to, host, port)
	d := mail.NewDialer(host, port, user, password)
	// Bounded delivery time. Without this the dialer waits on the operating
	// system's own TCP timeout, which is measured in minutes. That matters here
	// because every caller sends from inside the HTTP request that triggered the
	// message -- the public registration endpoint included, where an applicant
	// otherwise sits on a spinning submit button until the kernel gives up, and
	// is likely to resubmit and be told their email already exists.
	//
	// 15s is far longer than a healthy SMTP handshake and short enough that a
	// failure is reported to the caller while the person is still watching.
	d.Timeout = 15 * time.Second
	// The default policy is opportunistic, which lets a network attacker strip
	// TLS and read the activation and reset links this path carries.
	d.StartTLSPolicy = mail.MandatoryStartTLS
	if err := d.DialAndSend(m); err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	log.Printf("Email sent successfully to %s", to)
	return nil
}

// formatNairaAmount renders a naira figure the way the portal does, with
// thousands separators, for the receipt summary. The email package cannot use
// helpers.FormatNaira (helpers imports this package), so the grouping lives
// here in miniature.
func formatNairaAmount(amount float64) string {
	s := fmt.Sprintf("%.2f", amount)
	intPart, frac := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var b strings.Builder
	for i, ch := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-\u20a6" + b.String() + frac
	}
	return "\u20a6" + b.String() + frac
}

// paymentSummary is the branded payment notification: a short SUMMARY in the
// school's colours (navy #002045, gold #fed65b), not the receipt itself. The
// official receipt -- printable, with the school's details -- lives in the
// student's portal dashboard, and the message says so and links there when
// APP_BASE_URL is configured. The plain-text part carries the identical
// summary for clients that do not render HTML.
func paymentSummary(recipientName, heading string, student models.Student, payment models.Payment, dashboardPath string) (subject, text, htmlBody string) {
	status := "Failed"
	if payment.PaymentSucceed {
		status = "Successful"
	}
	method := payment.PaymentMethod
	if method == "" {
		method = "Online payment"
	}
	rows := [][2]string{
		{"Student", student.FullName},
	}
	if student.RegNumber != "" {
		rows = append(rows, [2]string{"Reg number", student.RegNumber})
	}
	if payment.FeeType != "" {
		rows = append(rows, [2]string{"Fee", payment.FeeType})
	}
	rows = append(rows,
		[2]string{"Amount paid", formatNairaAmount(payment.AmountPaid)},
	)
	if payment.ChargeAmount > 0 {
		rows = append(rows, [2]string{"(of which school charge)", formatNairaAmount(payment.ChargeAmount)})
	}
	rows = append(rows,
		[2]string{"Paid by", payment.PaidBy},
		[2]string{"Payment method", method},
		[2]string{"Date", payment.DatePaid.Format("January 2, 2006")},
		[2]string{"Status", status},
	)
	if payment.PaymentReference != "" {
		rows = append(rows, [2]string{"Reference", payment.PaymentReference})
	}

	dashboardURL := ""
	if base := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/"); base != "" && dashboardPath != "" {
		dashboardURL = base + dashboardPath
	}

	var tb strings.Builder
	fmt.Fprintf(&tb, "Dear %s,\n\n%s\n\n", recipientName, heading)
	for _, r := range rows {
		fmt.Fprintf(&tb, "%s: %s\n", r[0], r[1])
	}
	if dashboardURL != "" {
		fmt.Fprintf(&tb, "\nThis email is a summary only. Log in to your dashboard to view and download your official payment receipt:\n%s\n", dashboardURL)
	} else {
		fmt.Fprintf(&tb, "\nThis email is a summary only. Log in to your dashboard to view and download your official payment receipt.\n")
	}
	tb.WriteString("\nThank you for choosing Richsteve Academy.\n")

	var hb strings.Builder
	hb.WriteString("<!DOCTYPE html><html><body style=\"margin:0;padding:0;background:#eef1f6;font-family:Arial,Helvetica,sans-serif;\">")
	hb.WriteString("<div style=\"max-width:560px;margin:24px auto;background:#ffffff;border-radius:10px;overflow:hidden;border:1px solid #d7dee9;\">")
	hb.WriteString("<div style=\"background:#002045;padding:22px 28px;\"><div style=\"color:#ffffff;font-size:20px;font-weight:bold;letter-spacing:.3px;\">Richsteve Academy</div><div style=\"color:#fed65b;font-size:12px;letter-spacing:2px;text-transform:uppercase;margin-top:4px;\">Payment summary</div></div>")
	hb.WriteString("<div style=\"height:4px;background:#fed65b;\"></div>")
	fmt.Fprintf(&hb, "<div style=\"padding:24px 28px;color:#1c2b3a;\"><p style=\"margin:0 0 14px;\">Dear %s,</p><p style=\"margin:0 0 18px;\">%s</p>", html.EscapeString(recipientName), html.EscapeString(heading))
	hb.WriteString("<table role=\"presentation\" style=\"width:100%;border-collapse:collapse;font-size:14px;\">")
	for i, r := range rows {
		bg := "#ffffff"
		if i%2 == 1 {
			bg = "#f4f6fb"
		}
		fmt.Fprintf(&hb, "<tr style=\"background:%s;\"><td style=\"padding:9px 12px;color:#51637a;border-bottom:1px solid #e3e9f2;\">%s</td><td style=\"padding:9px 12px;text-align:right;font-weight:bold;border-bottom:1px solid #e3e9f2;\">%s</td></tr>", bg, html.EscapeString(r[0]), html.EscapeString(r[1]))
	}
	hb.WriteString("</table>")
	if dashboardURL != "" {
		fmt.Fprintf(&hb, "<p style=\"margin:20px 0 6px;\">This email is a summary only. Your official payment receipt is in your dashboard:</p><p style=\"margin:0 0 6px;\"><a href=\"%s\" style=\"display:inline-block;background:#002045;color:#fed65b;text-decoration:none;font-weight:bold;padding:12px 22px;border-radius:6px;\">View my payment receipt</a></p>", html.EscapeString(dashboardURL))
	} else {
		hb.WriteString("<p style=\"margin:20px 0 0;\">This email is a summary only. Log in to your dashboard to view and download your official payment receipt.</p>")
	}
	hb.WriteString("<p style=\"margin:18px 0 0;color:#51637a;font-size:13px;\">Thank you for choosing Richsteve Academy.</p></div></div></body></html>")

	return "Payment received \u2014 Richsteve Academy", tb.String(), hb.String()
}

func SendPaymentReceipt(student models.Student, payment models.Payment) error {
	heading := "A payment has been received for your school fees. The details are summarised below."
	subject, text, htmlBody := paymentSummary(student.FullName, heading, student, payment, "/student/payment")
	return SendEmailWithHTML(student.Email, subject, text, htmlBody)
}

func SendPaymentReceiptToParent(parent models.Parent, student models.Student, payment models.Payment) error {
	heading := "A payment has been received for your child's school fees. The details are summarised below."
	subject, text, htmlBody := paymentSummary(parent.FullName, heading, student, payment, "")
	return SendEmailWithHTML(parent.Email, subject, text, htmlBody)
}
