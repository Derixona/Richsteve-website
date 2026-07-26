package email

import (
	"fmt"
	"os"
	"school-backend/models"
	"strconv"

	"github.com/joho/godotenv"
	"gopkg.in/mail.v2"
)

func SendEmail(to, subject, body string) error {
	if err := godotenv.Load(); err != nil {
		return fmt.Errorf("operation can't be processed %w", err)
	}
	host := os.Getenv("SMTP_HOST")
	portStr := os.Getenv("SMTP_PORT")
	user := os.Getenv("SMTP_USER")
	password := os.Getenv("SMTP_PASSWORD")

	m := mail.NewMessage()
	m.SetHeader("From", user)
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)

	port, err := strconv.Atoi(portStr)
	if err != nil {
		return fmt.Errorf("invalid port number %w", err)
	}
	d := mail.NewDialer(host, port, user, password)
	if err := d.DialAndSend(m); err != nil {
		return fmt.Errorf("can't connect to smtp server %w", err)
	}
	return nil
}

func SendWelcomeEmail(student models.Student) error {

	subject := "Welcome To Richsteve School"
	body := fmt.Sprintf("Dear %s, Welcome To Richsteve School! \nYour Registration Number is: %s. \n Role: %s \nPlease login and change your password. \nRegards, \nRichsteve School ", student.FullName, student.RegNumber, student.Role)

	return SendEmail(student.Email, subject, body)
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
