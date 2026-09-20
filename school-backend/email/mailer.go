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
