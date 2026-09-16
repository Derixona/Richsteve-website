package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"school-backend/database"
	"school-backend/handlers"
	"school-backend/middleware"
	"school-backend/services"

	"github.com/gorilla/mux"
)

func main() {
	// -migrate applies pending database migrations and exits, for deployments
	// that run schema changes as a separate release step. Normal startup
	// applies them too (see database.ConnectDB), unless AUTO_MIGRATE=false.
	migrateOnly := flag.Bool("migrate", false, "apply pending database migrations and exit")
	flag.Parse()

	db, err := database.ConnectDB()
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	if *migrateOnly {
		// ConnectDB already ran them unless AUTO_MIGRATE=false, in which case
		// this explicit call is the whole point of the flag.
		if err := database.RunMigrations(db); err != nil {
			log.Fatal(err)
		}
		log.Println("migrations: done")
		return
	}

	authHandler := &handlers.AuthHandler{DB: db}
	studentHandler := &handlers.StudentHandler{DB: db}
	teacherHandler := &handlers.TeacherHandler{DB: db}
	parentHandler := &handlers.ParentHandler{DB: db}
	paymentHandler := &handlers.PaymentHandler{DB: db}
	pageHandler := &handlers.PageHandler{DB: db}
	emailHandler := &handlers.EmailHandler{DB: db}
	resultHandler := handlers.NewResultHandler(db)
	adminSettingsHandler := handlers.NewAdminSettingsHandler(db)
	academicSessionHandler := handlers.NewAcademicSessionHandler(db)
	classManagementHandler := handlers.NewClassManagementHandler(db)
	promotionHandler := handlers.NewPromotionHandler(db)
	feeStructureHandler := handlers.NewFeeStructureHandler(db)
	paymentHandler.PaystackService = services.NewPaystackService()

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
	studentPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("student")(handler))).Methods("GET")
	}
	parentPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("parent")(handler))).Methods("GET")
	}
	teacherPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(handler))).Methods("GET")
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
	adminPage("/admin/classes", pageHandler.ClassManagement)
	adminPage("/admin/academic-sessions", pageHandler.AcademicSessions)
	adminPage("/admin/promotion", pageHandler.Promotion)
	adminPage("/admin/graduated-students", pageHandler.GraduatedStudents)
	adminPage("/admin/fees", pageHandler.FeeStructures)
	staffPage("/admin-staff/dashboard", pageHandler.AdminStaffDashboard)
	staffPage("/admin-staff/add-student", pageHandler.AdminStaffAddStudent)
	staffPage("/admin-staff/add-parent", pageHandler.AdminStaffAddParent)
	staffPage("/admin-staff/results", pageHandler.AdminStaffResults)
	staffPage("/admin-staff/result-entry", pageHandler.AdminStaffResultEntry)
	staffPage("/admin-staff/result-compilation", pageHandler.AdminStaffResultCompilation)
	staffPage("/admin-staff/classes", pageHandler.ClassManagement)
	staffPage("/admin-staff/promotion", pageHandler.Promotion)
	staffPage("/admin-staff/graduated-students", pageHandler.GraduatedStudents)
	// Admin staff shares the admin settings page: same environment-configured
	// account model, same avatar and password endpoints.
	staffPage("/admin-staff/settings", pageHandler.AdminSettings)
	studentPage("/student/dashboard", pageHandler.StudentDashboard)
	studentPage("/student/result", pageHandler.Result)
	studentPage("/student/payment", pageHandler.Payment)
	studentPage("/student/payment-history", pageHandler.PaymentHistory)
	studentPage("/student/timetable", pageHandler.Timetable)
	studentPage("/student/settings", pageHandler.Settings)
	parentPage("/parent/dashboard", pageHandler.ParentDashboard)
	parentPage("/parent/children", pageHandler.ParentChildren)
	parentPage("/parent/result", pageHandler.ParentResult)
	parentPage("/parent/news", pageHandler.News)
	teacherPage("/teacher/dashboard", pageHandler.TeacherDashboard)
	teacherPage("/teacher/settings", pageHandler.TeacherSettings)

	// Public API routes
	r.HandleFunc("/login", authHandler.Login).Methods("POST")

	// Protected API routes
	protected := r.PathPrefix("/").Subrouter()
	protected.Use(middleware.AuthMiddleWare(db))
	protected.HandleFunc("/change-password", authHandler.ChangePassword).Methods("PUT")
	protected.HandleFunc("/logout", authHandler.Logout).Methods("POST")
	// Sending mail goes through the school's SMTP account, so it is limited to
	// admin and admin staff. Previously any signed-in user (including students
	// and parents) could send arbitrary email to any address through it.
	protected.Handle("/email/send", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(emailHandler.SendEmail))).Methods("POST")

	protected.Handle("/student/register", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(studentHandler.RegisterStudent))).Methods("POST")
	protected.Handle("/student/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(studentHandler.GetAllStudents))).Methods("GET")
	protected.HandleFunc("/student/{id}", studentHandler.GetStudentByID).Methods("GET")
	// Only the student themselves may update their own profile. The handler
	// (StudentHandler.UpdateStudent) writes to the students row matching the
	// AUTHENTICATED user ID -- not the URL id -- so no other role (teacher,
	// parent, staff) may reach this route and risk updating the wrong row.
	protected.Handle("/student/{id}", middleware.RequireAnyRole("student")(http.HandlerFunc(studentHandler.UpdateStudent))).Methods("PUT")
	protected.Handle("/student/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(studentHandler.DeleteStudent))).Methods("DELETE")
	// Students may upload their own avatar; the handler also verifies the
	// caller actually has a students row before saving anything.
	protected.Handle("/student/avatar", middleware.RequireAnyRole("student")(http.HandlerFunc(adminSettingsHandler.UpdateStudentAvatar))).Methods("POST")

	protected.Handle("/teacher/register", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(teacherHandler.RegisterTeachers))).Methods("POST")
	// Teachers may upload their own avatar. Without the role guard any signed-in
	// account could POST here, and the handler resolves the teachers row from
	// the context user ID alone -- a student whose ID matched a teacher ID would
	// have overwritten that teacher's photo.
	protected.Handle("/teacher/avatar", middleware.RequireAnyRole("teacher")(http.HandlerFunc(teacherHandler.UpdateAvatar))).Methods("POST")
	protected.Handle("/teacher/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(teacherHandler.GetAllTeachers))).Methods("GET")
	protected.HandleFunc("/teacher/{id}", teacherHandler.GetTeacherByID).Methods("GET")
	protected.Handle("/teacher/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(teacherHandler.DeleteTeacherByID))).Methods("DELETE")
	protected.Handle("/teacher/{id}/attendance", middleware.RequireAnyRole("admin", "staff", "teacher")(http.HandlerFunc(teacherHandler.MarkAttendance))).Methods("PUT")

	protected.Handle("/parent/register", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.RegisterParent))).Methods("POST")
	protected.Handle("/parent/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(parentHandler.GetAllParents))).Methods("GET")
	// Parents may upload their own avatar, like every other role. Registered
	// above /parent/{id} so the literal path always wins the match.
	protected.Handle("/parent/avatar", middleware.RequireAnyRole("parent")(http.HandlerFunc(parentHandler.UpdateAvatar))).Methods("POST")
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
	// Deleting a result is restricted to the MAIN ADMIN only. Admin staff can
	// create/edit/compile/publish (routes above) but never delete -- enforced
	// here on the backend, and re-checked inside the handler.
	protected.Handle("/result/{id}", middleware.RequireRole("admin")(http.HandlerFunc(resultHandler.DeleteResult))).Methods("DELETE")

	// Admin settings routes. Admin staff shares them: both accounts are
	// environment-configured with a database override, so the same handlers
	// serve both. Each handler re-checks which of the two is calling and only
	// ever touches that account's own row.
	protected.Handle("/admin/avatar", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(adminSettingsHandler.UpdateAdminAvatar))).Methods("POST")
	protected.Handle("/admin/password", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(adminSettingsHandler.ChangeAdminPassword))).Methods("PUT")
	protected.Handle("/admin/profile", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(adminSettingsHandler.GetAdminProfile))).Methods("GET")

	// Academic session & term management (admin/staff)
	protected.Handle("/academic/current", middleware.RequireAnyRole("admin", "staff", "teacher", "student", "parent")(http.HandlerFunc(academicSessionHandler.CurrentAcademic))).Methods("GET")
	protected.Handle("/academic/sessions", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(academicSessionHandler.ListSessions))).Methods("GET")
	protected.Handle("/academic/sessions", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.CreateSession))).Methods("POST")
	protected.Handle("/academic/sessions/{id}/activate", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.ActivateSession))).Methods("PUT")
	protected.Handle("/academic/sessions/{id}/close", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.CloseSession))).Methods("PUT")
	protected.Handle("/academic/sessions/{id}/terms", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.CreateTerm))).Methods("POST")
	protected.Handle("/academic/terms/{id}/activate", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.ActivateTerm))).Methods("PUT")

	// Class management (admin/staff) -- the single source of truth for the
	// official class list, reused by registration, results, and promotion.
	protected.Handle("/classes", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(classManagementHandler.ListClasses))).Methods("GET")
	protected.Handle("/classes/{id}/students", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(classManagementHandler.GetClassStudents))).Methods("GET")

	// Promotion & graduation workflow (admin/staff)
	protected.Handle("/promotion/preview", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(promotionHandler.PromotionPreview))).Methods("GET")
	protected.Handle("/promotion/promote", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(promotionHandler.PromoteStudents))).Methods("POST")
	protected.Handle("/promotion/graduate", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(promotionHandler.GraduateStudents))).Methods("POST")
	protected.Handle("/promotion/graduated", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(promotionHandler.ListGraduatedStudents))).Methods("GET")
	protected.Handle("/promotion/history", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(promotionHandler.StudentAcademicHistory))).Methods("GET")

	// Departure records for students who leave without graduating (transfer,
	// withdrawal, relocation). Kept separate from /promotion/graduate so a
	// departing student is never recorded as an academic graduate.
	protected.Handle("/promotion/departure-reasons", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(promotionHandler.DepartureReasonOptions))).Methods("GET")
	protected.Handle("/promotion/departure", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(promotionHandler.RecordStudentDeparture))).Methods("POST")

	// Student avatar route is registered with the other student routes above.

	protected.Handle("/payment/record", middleware.RequireAnyRole("student", "admin")(http.HandlerFunc(paymentHandler.RecordPayment))).Methods("POST")
	protected.Handle("/payment/all", middleware.RequireAnyRole("student", "admin", "staff", "parent")(http.HandlerFunc(paymentHandler.GetAllPayment))).Methods("GET")
	protected.Handle("/payment/outstanding", middleware.RequireAnyRole("student")(http.HandlerFunc(paymentHandler.GetOutstandingFees))).Methods("GET")
	protected.Handle("/payment/initialize", middleware.RequireAnyRole("student")(http.HandlerFunc(paymentHandler.InitializePayment))).Methods("POST")
	protected.Handle("/payment/verify", middleware.RequireAnyRole("student", "admin", "staff")(http.HandlerFunc(paymentHandler.VerifyPayment))).Methods("GET")
	protected.Handle("/payment/{id}", middleware.RequireAnyRole("student", "admin", "parent")(http.HandlerFunc(paymentHandler.GetPayment))).Methods("GET")
	protected.Handle("/payment/{id}/update", middleware.RequireAnyRole("admin")(http.HandlerFunc(paymentHandler.UpdatePaymentStatus))).Methods("PUT")

	// Fee structures (admin/staff define what is due; students only ever pay what exists here)
	protected.Handle("/fees", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(feeStructureHandler.ListFeeStructures))).Methods("GET")
	protected.Handle("/fees", middleware.RequireAnyRole("admin")(http.HandlerFunc(feeStructureHandler.CreateFeeStructure))).Methods("POST")
	protected.Handle("/fees/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(feeStructureHandler.DeleteFeeStructure))).Methods("DELETE")

	// log.Print("Server Running on http://localhost:9000")
	// log.Fatal(http.ListenAndServe(":9000", r))

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	addr := ":" + port

	log.Printf("Server listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, r))
}
