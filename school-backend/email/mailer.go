package email

import (
	"errors"
	"fmt"
	"log"
	"os"
	"school-backend/models"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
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
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to load .env for email config: %w", err)
	}

	to = strings.TrimSpace(to)
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)

	if to == "" || subject == "" || body == "" {
		return fmt.Errorf("email recipient, subject, and body are required")
	}

	provider, err := mailProvider()
	if err != nil {
		return err
	}
	if provider == providerBrevo {
		return sendViaBrevo(to, subject, body)
	}
	return sendViaSMTP(to, subject, body)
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

	return sendViaBrevoAPI(apiKey, fromEmail, fromName, to, subject, body)
}

// sendViaSMTP delivers by dialling the SMTP server named in the environment.
func sendViaSMTP(to, subject, body string) error {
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
	if err := d.DialAndSend(m); err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	log.Printf("Email sent successfully to %s", to)
	return nil
}

func SendWelcomeEmail(student models.Student) error {
	subject := "Welcome To Richsteve School"
	passwordLine := ""
	if strings.TrimSpace(student.TempPassword) != "" {
		passwordLine = fmt.Sprintf("\nYour temporary password is: %s.\n", student.TempPassword)
	}
	body := fmt.Sprintf("Dear %s, Welcome To Richsteve School!\nYour Registration Number is: %s.\nRole: %s%sPlease login and change your password.\nRegards,\nRichsteve School",
		student.FullName,
		student.RegNumber,
		student.Role,
		passwordLine,
	)
	return SendEmail(student.Email, subject, body)
}

func SendWelcomeEmailToParent(parent models.Parent) error {
	subject := "Welcome To Richsteve School - Parent Portal"
	passwordLine := ""
	if strings.TrimSpace(parent.TempPassword) != "" {
		passwordLine = fmt.Sprintf("\nTemporary password: %s\n", parent.TempPassword)
	}
	body := fmt.Sprintf(
		"Dear %s,\n\nWelcome to Richsteve School!\n\n"+
			"Your parent portal account has been created.\n"+
			"Your child's registration number: %s\n"+
			"Username: %s%s\n"+
			"Please login and change your password.\n\n"+
			"Regards,\nRichsteve School",
		parent.FullName,
		parent.ChildRegNumber,
		parent.UserName,
		passwordLine,
	)
	return SendEmail(parent.Email, subject, body)
}

func SendOneTimePassword(teacher models.Teacher, tempPassword string) error {
	subject := "Your One Time Password"
	body := fmt.Sprintf("Dear %s, your temporary password is: %s.\n Employee Number: %s.\n Subject %s\n Please login and change your password immediately.\nRegards, \nRichsteve", teacher.FullName, tempPassword, teacher.EmployeeNumber, teacher.Subject)

	return SendEmail(teacher.Email, subject, body)

}

func SendPaymentReceipt(student models.Student, payment models.Payment) error {

	paymentStatus := "failed"
	if payment.PaymentSucceed {
		paymentStatus = "Successful"
	}
	subject := "Payment Update"
	body := fmt.Sprintf(
		"Dear %s, A payment of %.2f was made by %s on %s. Payment Method: %s. Status: %s. Thank you!",
		student.FullName,
		payment.AmountPaid,
		payment.PaidBy,
		payment.DatePaid.Format("January 2, 2006"),
		payment.PaymentMethod,
		paymentStatus,
	)
	return SendEmail(student.Email, subject, body)
}

func SendPaymentReceiptToParent(parent models.Parent, student models.Student, payment models.Payment) error {
	status := "Failed"
	if payment.PaymentSucceed {
		status = "Successful"
	}
	subject := "Payment Receipt - Your Child's School Fees"
	body := fmt.Sprintf(
		"Dear %s,\n\nThis is to inform you that a payment has been made for your child.\n\n"+
			"Child Name: %s\nReg Number: %s\nAmount Paid: %.2f\nPaid By: %s\n"+
			"Payment Method: %s\nDate: %s\nStatus: %s\n\nRegards,\nRichsteve Academy",
		parent.FullName, student.FullName, student.RegNumber, payment.AmountPaid,
		payment.PaidBy, payment.PaymentMethod, payment.DatePaid.Format("January 2, 2006"), status,
	)
	return SendEmail(parent.Email, subject, body)
}
