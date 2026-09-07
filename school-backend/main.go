package main

import (
	"log"
	"net/http"
	"school-backend/database"
	"school-backend/handlers"
	"school-backend/middleware"

	"github.com/gorilla/mux"
)

func main() {

	db, err := database.ConnectDB()
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	authHandler := &handlers.AuthHandler{DB: db}
	studentHandler := &handlers.StudentHandler{DB: db}
	teacherHandler := &handlers.TeacherHandler{DB: db}
	parentHandler := &handlers.ParentHandler{DB: db}
	paymentHandler := &handlers.PaymentHandler{DB: db}
	pageHandler := &handlers.PageHandler{DB: db}
	emailHandler := &handlers.EmailHandler{DB: db}
	resultHandler := handlers.NewResultHandler(db)
	adminSettingsHandler := handlers.NewAdminSettingsHandler(db)

	r := mux.NewRouter()

	// Static files
	r.PathPrefix("/static/assets/img/").Handler(http.StripPrefix("/static/assets/img/", http.FileServer(http.Dir("../img/"))))
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", http.FileServer(http.Dir("./frontend/static/"))))

	// Page routes
	r.HandleFunc("/", pageHandler.Home).Methods("GET")
	r.HandleFunc("/gallery", pageHandler.Gallery).Methods("GET")
	r.HandleFunc("/login", pageHandler.LoginPage).Methods("GET")
	adminPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(handler))).Methods("GET")
	}
	staffPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("staff")(handler))).Methods("GET")
	}
	adminPage("/admin/dashboard", pageHandler.AdminDashboard)
	r.Handle("/admin/settings", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.AdminSettings)))).Methods("GET")
	adminPage("/admin/parents", pageHandler.AdminParents)
	adminPage("/admin/registration", pageHandler.Registration)
	adminPage("/admin/students", pageHandler.Students)
	adminPage("/admin/teachers", pageHandler.Teachers)
	adminPage("/admin/emails", pageHandler.Emails)
	adminPage("/admin/payments", pageHandler.Payments)
	adminPage("/admin/attendance", pageHandler.Attendance)
	adminPage("/admin/results", pageHandler.Results)
	staffPage("/admin-staff/dashboard", pageHandler.AdminStaffDashboard)
	staffPage("/admin-staff/add-student", pageHandler.AdminStaffAddStudent)
	staffPage("/admin-staff/add-parent", pageHandler.AdminStaffAddParent)
	staffPage("/admin-staff/results", pageHandler.AdminStaffResults)
	staffPage("/admin-staff/result-entry", pageHandler.AdminStaffResultEntry)
	staffPage("/admin-staff/result-compilation", pageHandler.AdminStaffResultCompilation)
	r.HandleFunc("/student/dashboard", pageHandler.StudentDashboard).Methods("GET")
	r.HandleFunc("/student/result", pageHandler.Result).Methods("GET")
	r.HandleFunc("/student/payment", pageHandler.Payment).Methods("GET")
	r.HandleFunc("/student/payment-history", pageHandler.PaymentHistory).Methods("GET")
	r.HandleFunc("/student/timetable", pageHandler.Timetable).Methods("GET")
	r.HandleFunc("/student/settings", pageHandler.Settings).Methods("GET")
	r.HandleFunc("/parent/dashboard", pageHandler.ParentDashboard).Methods("GET")
	r.HandleFunc("/parent/children", pageHandler.ParentChildren).Methods("GET")
	r.HandleFunc("/parent/result", pageHandler.ParentResult).Methods("GET")
	r.HandleFunc("/parent/news", pageHandler.News).Methods("GET")

	// Public API routes
	r.HandleFunc("/login", authHandler.Login).Methods("POST")

	// Protected API routes
	protected := r.PathPrefix("/").Subrouter()
	protected.Use(middleware.AuthMiddleWare(db))
	protected.HandleFunc("/change-password", authHandler.ChangePassword).Methods("PUT")
	protected.HandleFunc("/logout", authHandler.Logout).Methods("POST")
	protected.HandleFunc("/email/send", emailHandler.SendEmail).Methods("POST")

	protected.Handle("/student/register", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(studentHandler.RegisterStudent))).Methods("POST")
	protected.Handle("/student/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(studentHandler.GetAllStudents))).Methods("GET")
	protected.HandleFunc("/student/{id}", studentHandler.GetStudentByID).Methods("GET")
	protected.HandleFunc("/student/{id}", studentHandler.UpdateStudent).Methods("PUT")
	protected.Handle("/student/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(studentHandler.DeleteStudent))).Methods("DELETE")

	protected.Handle("/teacher/register", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(teacherHandler.RegisterTeachers))).Methods("POST")
	protected.HandleFunc("/teacher/dashboard", pageHandler.TeacherDashboard).Methods("GET")
	protected.HandleFunc("/teacher/settings", pageHandler.TeacherSettings).Methods("GET")
	protected.HandleFunc("/teacher/avatar", teacherHandler.UpdateAvatar).Methods("POST")
	protected.Handle("/teacher/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(teacherHandler.GetAllTeachers))).Methods("GET")
	protected.HandleFunc("/teacher/{id}", teacherHandler.GetTeacherByID).Methods("GET")
	protected.Handle("/teacher/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(teacherHandler.DeleteTeacherByID))).Methods("DELETE")
	protected.Handle("/teacher/{id}/attendance", middleware.RequireAnyRole("admin", "staff", "teacher")(http.HandlerFunc(teacherHandler.MarkAttendance))).Methods("PUT")

	protected.Handle("/parent/register", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.RegisterParent))).Methods("POST")
	protected.Handle("/parent/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(parentHandler.GetAllParents))).Methods("GET")
	protected.HandleFunc("/parent/{id}", parentHandler.GetParentByID).Methods("GET")
	protected.Handle("/parent/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(parentHandler.DeleteParent))).Methods("DELETE")
	protected.HandleFunc("/parent/{id}/children", parentHandler.GetParentChildren).Methods("GET")
	protected.Handle("/parent/link-child", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.LinkParentToChild))).Methods("POST")
	protected.Handle("/parent/unlink-child", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.UnlinkParentFromChild))).Methods("POST")

	// Result API routes
	protected.HandleFunc("/result/sessions", resultHandler.GetAcademicSessions).Methods("GET")
	protected.HandleFunc("/result/terms", resultHandler.GetTerms).Methods("GET")
	protected.Handle("/result/classes", middleware.RequireRole("admin", "staff")(http.HandlerFunc(resultHandler.GetClasses))).Methods("GET")
	protected.Handle("/result/subjects-for-class", middleware.RequireRole("admin", "staff")(http.HandlerFunc(resultHandler.GetSubjectsForClass))).Methods("GET")
	protected.Handle("/result/students-for-class", middleware.RequireRole("admin", "staff")(http.HandlerFunc(resultHandler.GetStudentsForClassAndSubject))).Methods("GET")
	protected.Handle("/result/save", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.SaveSubjectResults))).Methods("POST")
	protected.Handle("/result/compile", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.CompileResults))).Methods("GET")
	protected.Handle("/result/publish", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.PublishResults))).Methods("POST")
	protected.HandleFunc("/result/my-results", resultHandler.GetStudentResults).Methods("GET")
	protected.HandleFunc("/result/my", resultHandler.GetStudentResults).Methods("GET")
	protected.HandleFunc("/result/child-results", resultHandler.GetParentChildResults).Methods("GET")

	// Admin settings routes
	protected.Handle("/admin/avatar", middleware.RequireAnyRole("admin")(http.HandlerFunc(adminSettingsHandler.UpdateAdminAvatar))).Methods("POST")
	protected.Handle("/admin/password", middleware.RequireAnyRole("admin")(http.HandlerFunc(adminSettingsHandler.ChangeAdminPassword))).Methods("PUT")
	protected.Handle("/change-password", middleware.RequireAnyRole("admin")(http.HandlerFunc(adminSettingsHandler.ChangeAdminPassword))).Methods("PUT")
	protected.Handle("/admin/profile", middleware.RequireAnyRole("admin")(http.HandlerFunc(adminSettingsHandler.GetAdminProfile))).Methods("GET")

	// Student avatar route
	protected.Handle("/student/avatar", middleware.RequireAnyRole("student")(http.HandlerFunc(adminSettingsHandler.UpdateStudentAvatar))).Methods("POST")

	protected.Handle("/payment/record", middleware.RequireAnyRole("student", "admin")(http.HandlerFunc(paymentHandler.RecordPayment))).Methods("POST")
	protected.Handle("/payment/all", middleware.RequireAnyRole("student", "admin", "staff", "parent")(http.HandlerFunc(paymentHandler.GetAllPayment))).Methods("GET")
	protected.Handle("/payment/{id}", middleware.RequireAnyRole("student", "admin", "parent")(http.HandlerFunc(paymentHandler.GetPayment))).Methods("GET")
	protected.Handle("/payment/{id}/update", middleware.RequireAnyRole("admin")(http.HandlerFunc(paymentHandler.UpdatePaymentStatus))).Methods("PUT")

	r.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Server is working!"))
	}).Methods("GET")

	log.Print("Server Running on http://localhost:9000")
	log.Fatal(http.ListenAndServe(":9000", r))
}
