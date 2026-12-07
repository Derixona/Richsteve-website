package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"school-backend/database"
	"school-backend/handlers"
	"school-backend/helpers"
	"school-backend/internal/dotenv"
	"school-backend/middleware"
	"school-backend/services"
	"school-backend/sms"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/mux"
)

func main() {
	// Schema changes never happen as a side effect of starting. -migrate is the one
	// path that changes a schema, and on anything but an explicitly local environment
	// it also needs -confirm-production-migration, so it cannot be run by accident.
	// -migrate-status only reads.
	migrateOnly := flag.Bool("migrate", false, "apply pending database migrations and exit")
	migrateTarget := flag.String("migrate-target", "", "target migration version to apply up to (e.g. 025 or 025_parent_guardian_automation.sql)")
	migrateStatus := flag.Bool("migrate-status", false, "report pending database migrations (read-only) and exit")
	confirmMigration := flag.Bool("confirm-production-migration", false, "required with -migrate outside APP_ENV=development/test")
	flag.Parse()

	if err := dotenv.Load(); err != nil {
		log.Fatal("Unable to load environment configuration")
	}

	if *migrateStatus {
		db, err := database.OpenMigrationDB()
		if err != nil {
			log.Fatal(err)
		}
		defer db.Close()
		pending, err := database.PendingMigrationsReadOnly(context.Background(), db)
		if err != nil {
			log.Fatalf("Error checking pending migrations: %v", err)
		}
		if len(pending) == 0 {
			log.Println("migrations: database schema is up to date (0 pending migrations)")
		} else {
			log.Printf("migrations: %d pending migration(s) found:\n", len(pending))
			for i, p := range pending {
				log.Printf("  %d. %s\n", i+1, p)
			}
		}
		return
	}

	if *migrateOnly {
		// APP_ENV alone is not proof that the migration target is local. A
		// development-named environment pointed at a remote database still needs
		// the explicit production-migration confirmation.
		migrationTargetIsLocal := helpers.IsLocalEnvironment() &&
			database.DSNIsLocal(os.Getenv(database.EnvMigrationDatabaseURL))
		if err := migrationAuthorized(migrationTargetIsLocal, *confirmMigration); err != nil {
			log.Fatal(err)
		}
		db, err := database.OpenMigrationDB()
		if err != nil {
			log.Fatal(err)
		}
		defer db.Close()
		// When -migrate-target is supplied, only migrations up to and including that
		// target version will execute (e.g. 025 executes without triggering 026/027).
		if err := database.RunMigrationsUpTo(db, *migrateTarget); err != nil {
			log.Fatal(err)
		}
		log.Println("migrations: done")
		return
	}

	// Refuse to serve on an unsafe configuration. The platform then keeps the previous
	// instance running, which is the right outcome for every problem this reports.
	if err := helpers.ValidateDeploymentConfiguration(services.CloudinaryMissingVariables()); err != nil {
		log.Fatal(err)
	}
	if err := helpers.ValidateJWTConfiguration(); err != nil {
		log.Fatal(err)
	}
	// Every page must be able to render before this instance takes traffic.
	if err := handlers.ValidateFrontend(); err != nil {
		log.Fatal(err)
	}
	db, err := database.ConnectDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Verify the payment schema is compatible before any worker or route starts.
	// These checks are read-only and fail closed: a missing migration or missing
	// required object stops startup rather than silently downgrading payments.
	if err := handlers.InitMigration038Check(db); err != nil {
		log.Fatal(err)
	}
	if err := handlers.InitMigration039Check(db); err != nil {
		log.Fatal(err)
	}
	// Verify migration 040 compatibility (read-only startup check; never runs migrations).
	// This is fatal in every environment: an incomplete payment/refund schema must
	// never be served, and a local warning must not be mistaken for compatibility.
	if err := handlers.InitMigration040Check(db); err != nil {
		log.Fatal(err)
	}

	// A non-zero exit fails the deploy, so the platform keeps the previous instance.
	// The same fail-closed rule applies locally: a database with no applied
	// migrations is rejected rather than having schema silently created at boot.
	if err := database.VerifySchemaCurrent(db); err != nil {
		log.Fatal(err)
	}

	// The SMS outbox worker. Starting it here rather than inside a handler keeps
	// delivery out of the request that caused it: an approval or a registration
	// records a row and returns, and this is what drains that row.
	//
	// WHEN SMS IS DISABLED -- the default -- this starts no goroutine and returns
	// a no-op, so a deployment that has not opted in has no worker polling, no
	// provider credentials in use, and nothing to shut down. See the sms
	// package.
	stopSMSWorker := sms.StartWorker(db)
	defer stopSMSWorker()

	// Retries undelivered admission login details and drains the guardian outbox.
	stopNotificationWorker := handlers.StartNotificationWorker(db)
	defer stopNotificationWorker()

	r := newRouter(db)

	// The port comes from helpers so the Paystack callback URL built in
	// handlers/payment.go resolves to this same server; see helpers/server.go.
	addr := ":" + helpers.ServerPort()

	log.Printf("Server listening on %s", addr)
	server := newHTTPServer(addr, r)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP shutdown did not finish within the deadline")
			_ = server.Close()
		}
	}()
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		stop()
		<-done
		log.Printf("HTTP server stopped: %v", err)
		return
	}
	<-done
}

// migrationAuthorized is the gate on the one command that changes a schema.
func migrationAuthorized(localEnvironment, confirmed bool) error {
	if localEnvironment || confirmed {
		return nil
	}
	return errors.New("refusing to migrate: the target is not an explicitly local database and -confirm-production-migration was not supplied. Complete a verified backup, obtain authorization, and re-run with -confirm-production-migration")
}

// newHTTPServer sets the limits on a connection (audit RSA-008). ReadTimeout covers
// the whole request, so it has to allow a 12 MB application over a slow mobile
// connection; WriteTimeout runs from the end of the request headers, so it has to
// outlast that read plus the upload to storage and the mail call that follow.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       90 * time.Second,
		WriteTimeout:      150 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// canonicalOrigin is the origin browsers are redirected to in production only.
func canonicalOrigin() string {
	if helpers.AppEnv() != helpers.EnvProduction {
		return ""
	}
	return helpers.PublicBaseURL()
}

// newRouter builds the whole route table and returns the router the server
// serves.
//
// It is a function rather than part of main so that the routing itself can be
// tested -- in particular that an unauthenticated request for an uploaded
// avatar is refused by the route that checks permissions instead of being
// answered by the public static file server (see main_test.go). Reading the
// registrations does not prove which of two overlapping prefixes wins; driving
// a request through them does.
//
// db may be nil for a test that only exercises paths that reject before any
// handler queries.
func registerPublicPageRoute(r *mux.Router, path string, handler http.HandlerFunc) {
	r.HandleFunc(path, handler).Methods("GET", "HEAD")
	r.HandleFunc(path+"/", handler).Methods("GET", "HEAD")
}

func newRouter(db *sql.DB) *mux.Router {
	authHandler := &handlers.AuthHandler{DB: db}
	avatarHandler := &handlers.AvatarHandler{DB: db}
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
	registrationHandler := handlers.NewStudentRegistrationHandler(db)
	feedbackHandler := handlers.NewFeedbackHandler(db)
	studentAttendanceHandler := handlers.NewStudentAttendanceHandler(db)
	caHandler := handlers.NewContinuousAssessmentHandler(db)
	noticeHandler := handlers.NewNoticeHandler(db)
	royaltyHandler := handlers.NewRoyaltyHandler(db)
	galleryHandler := handlers.NewGalleryHandler(db)
	passwordResetHandler := handlers.NewPasswordResetHandler(db)
	admissionDocumentHandler := &handlers.AdmissionDocumentHandler{DB: db}
	activationHandler := handlers.NewAccountActivationHandler(db)
	notificationQueueHandler := handlers.NewNotificationOutboxHandler(db)
	paymentHandler.PaystackService = services.NewPaystackService()

	r := mux.NewRouter()
	r.NotFoundHandler = http.HandlerFunc(pageHandler.NotFound)

	// Security headers, applied to EVERY response including the static files
	// below. Registered before the routes so nothing can be added ahead of it
	// and escape it; see middleware/security.go for what each header buys and
	// why the CSP is shaped the way it is.
	r.Use(middleware.RecoverAndLogFailures)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CanonicalHost(canonicalOrigin()))
	r.Use(middleware.SameOriginWrites)
	r.Use(middleware.LimitRequestBody)

	// Uploaded profile photographs.
	//
	// These live under the same on-disk tree as the public assets, so the
	// generic /static/ mount below would serve them to anyone who asked. It is
	// moved out of the way two ways, and it needs both:
	//
	//  1. This route, registered BEFORE that mount. gorilla/mux matches in
	//     registration order, so the first route to claim the prefix is the one
	//     that answers -- and this one checks who is asking before it opens
	//     anything (handlers/avatars.go).
	//  2. helpers.NoUploadsServed on the public handler below, so the file
	//     server refuses the uploads subtree even if these two lines are ever
	//     reordered. The protection must not rest on the order of two
	//     registrations that look interchangeable.
	//
	// Uploads are untouched: the handlers write the same files to the same
	// places and store the same paths, and every template keeps using the stored
	// path, because that URL is now the protected one.
	r.Handle("/static/uploads/{rest:.*}",
		middleware.AuthMiddleWare(db)(http.HandlerFunc(avatarHandler.ServeAvatar))).Methods("GET", "HEAD")

	// Static files.
	//
	// Both prefixes are mounted on the ROOT router, ahead of the authenticated
	// subrouter below, so everything they serve is public by construction --
	// which is the point for stylesheets, scripts and site images, and the
	// reason uploads are claimed above before either of them is registered.
	// NoDirectoryListing stops http.FileServer answering a directory request
	// with a generated index: without it, GET /static/uploads/avatars/ listed
	// every avatar filename on the system to anyone who asked.
	// imgDir must name the directory the assets really live in. It previously
	// read "../img/", a path that has not existed since the images moved under
	// frontend/static/, and because this route is registered before the general
	// /static/ mount below it claimed the whole /static/assets/img/ prefix and
	// answered every request under it with a 404 -- the site logo, the
	// proprietor's portrait, and the default-avatar.svg that eleven templates
	// and notify.js fall back to when an account has no photograph. The
	// fallback 404ing too is what turned "no picture" into a broken-image icon
	// on every dashboard. It is spelled the same way as staticDir and
	// handlers/uploadsDir so the three cannot drift apart again.
	imgDir := "../frontend/static/assets/img/"
	staticDir := "../frontend/static/"
	if _, err := os.Stat(staticDir); err != nil {
		if _, err := os.Stat("frontend/static/"); err == nil {
			imgDir = "frontend/static/assets/img/"
			staticDir = "frontend/static/"
		}
	}
	r.PathPrefix("/static/assets/img/").Handler(http.StripPrefix("/static/assets/img/",
		helpers.NoDirectoryListing(imgDir)(http.FileServer(http.Dir(imgDir)))))
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/",
		helpers.RevalidateCode(helpers.NoUploadsServed("uploads")(
			helpers.NoDirectoryListing(staticDir)(http.FileServer(http.Dir(staticDir)))))))

	// Page routes
	r.HandleFunc("/", pageHandler.Home).Methods("GET", "HEAD")
	r.HandleFunc("/gallery", pageHandler.Gallery).Methods("GET", "HEAD")
	r.HandleFunc("/gallery/", pageHandler.Gallery).Methods("GET", "HEAD")
	r.HandleFunc("/login", pageHandler.LoginPage).Methods("GET", "HEAD")
	r.HandleFunc("/login/", pageHandler.LoginPage).Methods("GET", "HEAD")
	// Password recovery. The pages are public; everything they do is the token.
	registerPublicPageRoute(r, "/forgot-password", pageHandler.PublicPage("Forgot Password"))
	registerPublicPageRoute(r, "/reset-password", pageHandler.PublicPage("Reset Password"))
	registerPublicPageRoute(r, "/activate", pageHandler.PublicPage("Activate Your Account"))
	r.HandleFunc("/admissions", pageHandler.Admissions).Methods("GET", "HEAD")
	r.HandleFunc("/admissions/", pageHandler.Admissions).Methods("GET", "HEAD")
	r.HandleFunc("/contact", pageHandler.Contact).Methods("GET", "HEAD")
	r.HandleFunc("/contact/", pageHandler.Contact).Methods("GET", "HEAD")

	// Phase 31.29: Dedicated public information pages
	registerPublicPage := func(path, title string) {
		r.HandleFunc(path, pageHandler.PublicPage(title)).Methods("GET", "HEAD")
		if !strings.HasSuffix(path, "/") {
			r.HandleFunc(path+"/", pageHandler.PublicPage(title)).Methods("GET", "HEAD")
		}
	}
	registerPublicPage("/about", "About Us")
	registerPublicPage("/quality-education", "Quality Education")
	registerPublicPage("/experienced-teachers", "Experienced Teachers")
	registerPublicPage("/safe-environment", "Safe Environment")
	registerPublicPage("/holistic-development", "Holistic Development")
	registerPublicPage("/academics", "Academic Programmes")
	registerPublicPage("/academics/early-years", "Early Years (Nursery)")
	registerPublicPage("/academics/primary", "Primary Education")
	registerPublicPage("/academics/junior-secondary", "Junior Secondary")
	registerPublicPage("/academics/senior-secondary", "Senior Secondary")

	// Dedicated Student Application Page
	r.HandleFunc("/apply", pageHandler.ApplyPage).Methods("GET", "HEAD")
	r.HandleFunc("/apply/", pageHandler.ApplyPage).Methods("GET", "HEAD")
	// One allowance shared by both addresses of the same form. Generous, because a whole
	// family or a cyber cafe can share one address; see docs for the settings.
	applicationLimit := middleware.RateLimit(30, time.Hour)
	r.Handle("/apply", applicationLimit(http.HandlerFunc(registrationHandler.PublicRegisterStudent))).Methods("POST")
	adminPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(handler))).Methods("GET", "HEAD")
		if !strings.HasSuffix(path, "/") {
			r.Handle(path+"/", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(handler))).Methods("GET", "HEAD")
		}
	}
	staffPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("staff")(handler))).Methods("GET", "HEAD")
		if !strings.HasSuffix(path, "/") {
			r.Handle(path+"/", middleware.AuthMiddleWare(db)(middleware.RequireRole("staff")(handler))).Methods("GET", "HEAD")
		}
	}
	studentPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("student")(handler))).Methods("GET", "HEAD")
		if !strings.HasSuffix(path, "/") {
			r.Handle(path+"/", middleware.AuthMiddleWare(db)(middleware.RequireRole("student")(handler))).Methods("GET", "HEAD")
		}
	}
	parentPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("parent")(handler))).Methods("GET", "HEAD")
		if !strings.HasSuffix(path, "/") {
			r.Handle(path+"/", middleware.AuthMiddleWare(db)(middleware.RequireRole("parent")(handler))).Methods("GET", "HEAD")
		}
	}
	teacherPage := func(path string, handler http.HandlerFunc) {
		r.Handle(path, middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(handler))).Methods("GET", "HEAD")
		if !strings.HasSuffix(path, "/") {
			r.Handle(path+"/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(handler))).Methods("GET", "HEAD")
		}
	}
	adminPage("/admin/dashboard", pageHandler.AdminDashboard)
	r.Handle("/admin/settings", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.AdminSettings)))).Methods("GET", "HEAD")
	r.Handle("/admin/settings/", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.AdminSettings)))).Methods("GET", "HEAD")
	r.Handle("/admin/onboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.Onboard)))).Methods("GET", "HEAD")
	r.Handle("/admin/onboard/", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.Onboard)))).Methods("GET", "HEAD")
	adminPage("/admin/parents", pageHandler.AdminParents)
	adminPage("/admin/registration", pageHandler.Registration)
	adminPage("/admin/students", pageHandler.Students)
	adminPage("/admin/pending-students", pageHandler.PendingStudents)
	adminPage("/admin/teachers", pageHandler.Teachers)
	adminPage("/admin/emails", pageHandler.Emails)
	adminPage("/admin/payments", pageHandler.Payments)
	adminPage("/admin/attendance", pageHandler.Attendance)
	// Attendance HISTORY is a separate page from /admin/attendance, which marks
	// today's register. Reviewing weeks of records and writing today's are
	// different jobs on the same data; see PageHandler.TeacherAttendanceHistory.
	adminPage("/admin/attendance-history", pageHandler.TeacherAttendanceHistory)
	adminPage("/admin/results", pageHandler.Results)
	adminPage("/admin/classes", pageHandler.ClassManagement)
	adminPage("/admin/academic-sessions", pageHandler.AcademicSessions)
	adminPage("/admin/promotion", pageHandler.Promotion)
	adminPage("/admin/graduated-students", pageHandler.GraduatedStudents)
	adminPage("/admin/fees", pageHandler.FeeStructures)
	// Visitor feedback. ADMIN ONLY, and that is the point of the whole feature:
	// this table holds complaints about the school and, occasionally, about the
	// staff who would otherwise be reading it. It is registered with adminPage
	// (RequireRole("admin")) and NOT with staffPage, so an ADMIN STAFF account
	// is refused by the router even though it can reach every other admin page
	// below. The JSON endpoints are guarded the same way further down, and each
	// handler re-checks the role itself.
	adminPage("/admin/feedback", pageHandler.AdminFeedback)
	// Public content the school manages itself. On these portal pages rather than the
	// homepage, because public pages never carry a signed-in role.
	adminPage("/admin/royalty", pageHandler.AdminMediaPage("Royalty Showcase"))
	adminPage("/admin/notification-queue", pageHandler.AdminMediaPage("Notification Queue"))
	staffPage("/admin-staff/dashboard", pageHandler.AdminStaffDashboard)
	// "/admin-staff/add-student" used to sit here, with a matching
	// "/student/register" endpoint below. Both were retired deliberately: that
	// pair was a SECOND intake path that created an immediately-active student
	// with an office-chosen password, bypassing the public application and the
	// approval queue entirely. Students now enter through the one route that
	// has an office review in it -- the public form at /register, admitted
	// through /registration/{id}/approve (see handlers/registration.go). The
	// page, its template, its handler and its endpoint went with it; the
	// office's own intake action is Pending Registrations, below.
	staffPage("/admin-staff/pending-students", pageHandler.PendingStudents)
	staffPage("/admin-staff/add-parent", pageHandler.AdminStaffAddParent)
	// One result workspace for admin staff. "/admin-staff/results" and
	// "/admin-staff/result-compilation" used to render a second, different
	// result implementation for the same job; both were retired, and
	// admin/results.html with them. /admin/results above now renders this same
	// template, so admin and staff review results the same way.
	//
	// This page REVIEWS and PUBLISHES. It does not enter marks, and neither does
	// any other page left for an admin or admin-staff account: entering subject
	// scores is the teacher's job at /teacher/score-entry, enforced server-side
	// by ResultHandler.authorizeScoreWrite. The admin and admin-staff
	// score-entry pages that used to sit here ("/admin/score-entry" and
	// "/admin-staff/score-entry") are gone, with their handlers and the
	// admin-staff/score-entry.html template.
	staffPage("/admin-staff/result-entry", pageHandler.AdminStaffResultEntry)
	staffPage("/admin-staff/attendance-history", pageHandler.TeacherAttendanceHistory)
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
	// Where a teacher enters subject scores. Its class and subject dropdowns
	// come from the teacher's own assignments, and every write is re-checked
	// server-side against the same table.
	teacherPage("/teacher/score-entry", pageHandler.TeacherScoreEntry)
	teacherPage("/teacher/settings", pageHandler.TeacherSettings)

	// Digital Noticeboard across all authenticated portal roles
	r.Handle("/admin/noticeboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/admin/noticeboard/", middleware.AuthMiddleWare(db)(middleware.RequireRole("admin")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/admin-staff/noticeboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("staff")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/admin-staff/noticeboard/", middleware.AuthMiddleWare(db)(middleware.RequireRole("staff")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/noticeboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/noticeboard/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/student/noticeboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("student")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/student/noticeboard/", middleware.AuthMiddleWare(db)(middleware.RequireRole("student")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/parent/noticeboard", middleware.AuthMiddleWare(db)(middleware.RequireRole("parent")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")
	r.Handle("/parent/noticeboard/", middleware.AuthMiddleWare(db)(middleware.RequireRole("parent")(http.HandlerFunc(pageHandler.Noticeboard)))).Methods("GET", "HEAD")

	// Phase 29 Academic Management & Attendance Direct Route Handlers
	// The same address is also the class-roster API. A browser's fetch asks for JSON and a
	// page load does not, so match the API first; otherwise the page route answers every
	// GET and My Class and Publish Results can never load their data.
	r.Handle("/teacher/my-class", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(resultHandler.GetMyClass)))).Methods("GET").Headers("Accept", "application/json")
	r.Handle("/teacher/my-class", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/my-class/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/attendance", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/attendance/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/ca", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/ca/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/ca-review", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/ca-review/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/result-prep", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/result-prep/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/publish-results", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/teacher/publish-results/", middleware.AuthMiddleWare(db)(middleware.RequireRole("teacher")(http.HandlerFunc(pageHandler.TeacherDashboard)))).Methods("GET", "HEAD")
	r.Handle("/student/attendance", middleware.AuthMiddleWare(db)(middleware.RequireRole("student")(http.HandlerFunc(pageHandler.StudentDashboard)))).Methods("GET", "HEAD")
	r.Handle("/student/attendance/", middleware.AuthMiddleWare(db)(middleware.RequireRole("student")(http.HandlerFunc(pageHandler.StudentDashboard)))).Methods("GET", "HEAD")

	// Public API routes
	//
	// Login is the one endpoint on this server that accepts a password, so it
	// is the one endpoint that needs a cap on how many times it can be asked.
	// The limiter counts FAILED attempts per client address and wraps only this
	// route; see middleware/login_ratelimit.go for the thresholds and for why a
	// success clears the count.
	r.Handle("/login", middleware.LoginRateLimit()(http.HandlerFunc(authHandler.Login))).Methods("POST")

	// Liveness probe for the deployment platform (e.g. Render) and uptime
	// monitors. Answers HTTP 200 immediately with {"status":"ok"} without
	// querying PostgreSQL, so routine automated probes cannot wake a
	// scale-to-zero database or keep one awake.
	r.HandleFunc("/healthz", handlers.Healthz()).Methods("GET", "HEAD")

	// /health is permanently database-free (identical to /healthz), ensuring that
	// legacy automated uptime monitors or crawlers targeting /health cannot
	// wake a suspended database or keep one awake under any circumstances.
	r.HandleFunc("/health", handlers.Healthz()).Methods("GET", "HEAD")

	// Password recovery. Both are anonymous, so both are limited per address, and
	// RequestReset answers identically whether or not the address has an account.
	r.Handle("/password/forgot", middleware.RateLimit(10, 15*time.Minute)(http.HandlerFunc(passwordResetHandler.RequestReset))).Methods("POST")
	r.Handle("/password/reset", middleware.RateLimit(10, 15*time.Minute)(http.HandlerFunc(passwordResetHandler.CompleteReset))).Methods("POST")
	r.Handle("/account/activate", middleware.RateLimit(10, 15*time.Minute)(http.HandlerFunc(activationHandler.CompleteActivation))).Methods("POST")

	// Public student self-registration. This is the ONLY way a student account
	// is created: this endpoint writes a 'pending' row that cannot log in until
	// the school office approves it (see handlers/registration.go and
	// AuthHandler.Login, which refuses a non-active account).
	//
	// The admin/staff-only POST /student/register that used to be described
	// here as its counterpart is gone. It created an immediately-active student
	// with a password the office typed, so the school had two admission
	// processes with different guarantees -- one reviewed, one not -- and no
	// way to tell from a student record which had been used.
	r.HandleFunc("/register", pageHandler.RegisterPage).Methods("GET")
	r.Handle("/register", applicationLimit(http.HandlerFunc(registrationHandler.PublicRegisterStudent))).Methods("POST")

	// Public visitor feedback. Both verbs are on the ROOT router, so the form
	// is reachable by someone who has never signed in -- which is the entire
	// point: a visitor reporting a problem with the website has no account to
	// sign in with.
	//
	// POST /feedback is the only endpoint on this server that accepts a write
	// from an anonymous caller without a signature (the other is the Paystack
	// webhook, which proves itself with an HMAC). It is therefore treated as
	// hostile input throughout: see handlers/feedback.go, which caps the body,
	// rate limits by peer address, validates every field server-side, and
	// returns a fixed message rather than any database detail.
	r.HandleFunc("/feedback", pageHandler.FeedbackForm).Methods("GET")
	r.HandleFunc("/feedback", feedbackHandler.SubmitFeedback).Methods("POST")

	// Paystack's payment webhook. Public by necessity, and the one route on this
	// server that is deliberately reachable without a session.
	//
	// Paystack calls it from its own servers, which hold no account here and
	// send no JWT -- registering it on the `protected` subrouter below would
	// reject every delivery with a 401, and because Paystack retries silently,
	// the result would look like nothing was wrong while no payment was ever
	// recorded. The request proves who sent it with an HMAC-SHA512 signature
	// over the body, keyed by PAYSTACK_SECRET_KEY, which PaystackWebhook
	// verifies before reading anything else in the request.
	//
	// See handlers/payment_webhook.go. The student-facing callback at
	// /payment/verify is unchanged and still works; this is the independent
	// server-to-server path that records a payment when the student's browser
	// never comes back.
	r.HandleFunc("/payment/webhook", paymentHandler.PaystackWebhook).Methods("POST")
	r.HandleFunc("/api/royalty/current", royaltyHandler.GetCurrentRoyalty).Methods("GET")
	// Public photographs. Each handler serves only a file a published record names.
	r.HandleFunc("/api/royalty/photo/{file}", royaltyHandler.ServeRoyaltyPhoto).Methods("GET", "HEAD")
	r.HandleFunc("/api/gallery", galleryHandler.ListGallery).Methods("GET")
	r.HandleFunc("/api/gallery/photo/{file}", galleryHandler.ServeGalleryPhoto).Methods("GET", "HEAD")

	// Protected API routes
	protected := r.PathPrefix("/").Subrouter()
	protected.Use(middleware.AuthMiddleWare(db))
	protected.Handle("/api/royalty/publish", middleware.RequireRole("admin")(http.HandlerFunc(royaltyHandler.PublishRoyalty))).Methods("POST")
	protected.Handle("/api/royalty/records", middleware.RequireRole("admin")(http.HandlerFunc(royaltyHandler.ListRoyaltyRecords))).Methods("GET")
	protected.Handle("/api/royalty/records/{id}/unpublish", middleware.RequireRole("admin")(http.HandlerFunc(royaltyHandler.UnpublishRoyalty))).Methods("POST")
	protected.Handle("/api/royalty/photo", middleware.RequireRole("admin")(http.HandlerFunc(royaltyHandler.UploadRoyaltyPhoto))).Methods("POST")
	protected.Handle("/api/gallery", middleware.RequireRole("admin")(http.HandlerFunc(galleryHandler.CreateGalleryItem))).Methods("POST")
	protected.Handle("/api/gallery/{id}", middleware.RequireRole("admin")(http.HandlerFunc(galleryHandler.DeleteGalleryItem))).Methods("DELETE")
	protected.HandleFunc("/change-password", authHandler.ChangePassword).Methods("PUT")
	protected.HandleFunc("/logout", authHandler.Logout).Methods("POST")
	// Sending mail goes through the school's SMTP account, so it is limited to
	// admin and admin staff. Previously any signed-in user (including students
	// and parents) could send arbitrary email to any address through it.
	protected.Handle("/email/send", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(emailHandler.SendEmail))).Methods("POST")

	protected.Handle("/student/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(studentHandler.GetAllStudents))).Methods("GET")
	// Literal paths first: mux takes the first match, so below /student/{id} this was
	// answered by GetStudentByID with a 403 and the attendance page could never load.
	protected.Handle("/student/my-attendance", middleware.RequireRole("student")(http.HandlerFunc(studentAttendanceHandler.GetStudentMyAttendance))).Methods("GET")
	protected.HandleFunc("/student/{id}", studentHandler.GetStudentByID).Methods("GET")
	// Only the student themselves may update their own profile. The handler
	// Phase 28: Student onboarding status & first-time login setup detection
	protected.Handle("/student/onboarding-status", middleware.RequireAnyRole("student")(http.HandlerFunc(studentHandler.GetOnboardingStatus))).Methods("GET")
	// (StudentHandler.UpdateStudent) writes to the students row matching the
	// AUTHENTICATED user ID -- not the URL id -- so no other role (teacher,
	// parent, staff) may reach this route and risk updating the wrong row.
	protected.Handle("/student/{id}", middleware.RequireAnyRole("student")(middleware.RequireStudentOnboardingComplete(db)(http.HandlerFunc(studentHandler.UpdateStudent)))).Methods("PUT")
	protected.Handle("/student/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(studentHandler.DeleteStudent))).Methods("DELETE")
	// Students may upload their own avatar; the handler also verifies the
	// caller actually has a students row before saving anything.
	protected.Handle("/student/avatar", middleware.RequireAnyRole("student")(http.HandlerFunc(adminSettingsHandler.UpdateStudentAvatar))).Methods("POST")
	// Self-registration approval queue. Registered under /registration/ rather
	// than /student/{id}/approve so it cannot be shadowed by the /student/{id}
	// routes above, whose {id} wildcard would otherwise swallow the literal
	// segment. Both handlers scope their writes to status='pending' in SQL, so
	// neither can be used to alter or remove a real, admitted student.
	protected.Handle("/registration/pending", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(registrationHandler.ListPendingStudents))).Methods("GET")
	protected.Handle("/registration/{id}/approve", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(registrationHandler.ApproveStudent))).Methods("POST")
	protected.Handle("/registration/{id}/reject", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(registrationHandler.RejectStudent))).Methods("POST")
	// An applicant's academic result. Confidential, so admin and staff only, and
	// served through this process rather than by a link to the store.
	protected.Handle("/registration/{id}/document", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(admissionDocumentHandler.ServeDocument))).Methods("GET", "HEAD")
	protected.Handle("/account/{role}/{id}/resend-activation", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(activationHandler.ResendActivation))).Methods("POST")
	// Held and failed guardian messages. Main admin only: see handlers/notification_outbox.go.
	protected.Handle("/api/notification-queue", middleware.RequireRole("admin")(http.HandlerFunc(notificationQueueHandler.ListForReview))).Methods("GET")
	protected.Handle("/api/notification-queue/all-held/{action}", middleware.RequireRole("admin")(http.HandlerFunc(notificationQueueHandler.DecideAllHeld))).Methods("POST")
	protected.Handle("/api/notification-queue/{id:[0-9]+}/{action}", middleware.RequireRole("admin")(http.HandlerFunc(notificationQueueHandler.Decide))).Methods("POST")
	protected.Handle("/registration/undelivered", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(registrationHandler.ListUndeliveredNotifications))).Methods("GET")
	protected.Handle("/registration/{id}/resend-credentials", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(registrationHandler.ResendCredentials))).Methods("POST")

	protected.Handle("/teacher/register", middleware.RequireRole("admin")(http.HandlerFunc(teacherHandler.RegisterTeachers))).Methods("POST")
	// Teachers may upload their own avatar. Without the role guard any signed-in
	// account could POST here, and the handler resolves the teachers row from
	// the context user ID alone -- a student whose ID matched a teacher ID would
	// have overwritten that teacher's photo.
	protected.Handle("/teacher/avatar", middleware.RequireAnyRole("teacher")(http.HandlerFunc(teacherHandler.UpdateAvatar))).Methods("POST")
	protected.Handle("/teacher/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(teacherHandler.GetAllTeachers))).Methods("GET")
	protected.HandleFunc("/teacher/{id}", teacherHandler.GetTeacherByID).Methods("GET")
	protected.Handle("/teacher/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(teacherHandler.DeleteTeacherByID))).Methods("DELETE")
	protected.Handle("/teacher/{id}/attendance", middleware.RequireAnyRole("admin", "staff", "teacher")(http.HandlerFunc(teacherHandler.MarkAttendance))).Methods("PUT")
	// Teacher attendance history -- READ ONLY. Admin and admin staff only: the
	// register covers every employee, and there is no ownership rule that would
	// let a teacher read the staff roll. Marking attendance is the separate
	// route above and is unchanged.
	protected.Handle("/attendance/history", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(teacherHandler.GetTeacherAttendanceHistory))).Methods("GET")
	// Teaching assignments: which (class, subject) pairs a teacher may enter
	// marks for. This is the record the whole teacher score-entry model is
	// checked against.
	//
	// Reading is open to admin, staff AND teachers -- a teacher has to be able
	// to see what they are allowed to enter, and the handler narrows a teacher
	// to their own row. Writing is admin-only, because granting score-entry
	// authority is a staffing decision and admin staff are explicitly not
	// permitted to change who may write marks.
	protected.Handle("/teacher/{id}/assignments", middleware.RequireAnyRole("admin", "staff", "teacher")(http.HandlerFunc(resultHandler.GetTeacherAssignments))).Methods("GET")
	protected.Handle("/teacher/{id}/assignments", middleware.RequireAnyRole("admin")(http.HandlerFunc(resultHandler.CreateTeacherAssignment))).Methods("POST")
	protected.Handle("/teacher/assignments/{assignmentID}", middleware.RequireAnyRole("admin")(http.HandlerFunc(resultHandler.DeleteTeacherAssignment))).Methods("DELETE")
	// The calling teacher's OWN assignments. Separate from /teacher/{id}/assignments
	// so the score-entry page never has to name a teacher ID at all, and so the
	// school-wide class list is never in the response body of a request a
	// teacher is allowed to make.
	protected.Handle("/result/my-assignments", middleware.RequireRole("teacher")(http.HandlerFunc(resultHandler.GetMyTeachingAssignments))).Methods("GET")

	// Class Teacher assignments & Teacher dynamic roles
	protected.Handle("/admin/class-teacher-assignment", middleware.RequireRole("admin")(http.HandlerFunc(resultHandler.AssignClassTeacher))).Methods("POST")
	protected.Handle("/admin/class-teacher-assignment/{classID}", middleware.RequireRole("admin")(http.HandlerFunc(resultHandler.DeleteClassTeacherAssignment))).Methods("DELETE")
	protected.Handle("/admin/class-teacher-assignments", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.GetClassTeacherAssignments))).Methods("GET")
	protected.Handle("/teacher/role-status", middleware.RequireRole("teacher")(http.HandlerFunc(resultHandler.GetTeacherRoleStatus))).Methods("GET")

	// Class Teacher Attendance (Morning and Closing twice-daily attendance)
	protected.Handle("/teacher/attendance/records", middleware.RequireRole("teacher")(http.HandlerFunc(studentAttendanceHandler.GetClassAttendanceRecords))).Methods("GET")
	protected.Handle("/teacher/attendance/save", middleware.RequireRole("teacher")(http.HandlerFunc(studentAttendanceHandler.SaveClassAttendance))).Methods("POST")

	// Student Attendance Dashboard (Phase 29.1)

	// Continuous Assessment (CA) routes
	protected.Handle("/teacher/ca/classes", middleware.RequireRole("teacher")(http.HandlerFunc(caHandler.GetCAClasses))).Methods("GET")
	protected.Handle("/teacher/ca/students", middleware.RequireRole("teacher")(http.HandlerFunc(caHandler.GetCAClassStudents))).Methods("GET")
	protected.Handle("/teacher/ca/student-entry", middleware.RequireRole("teacher")(http.HandlerFunc(caHandler.GetStudentCAEntry))).Methods("GET")
	protected.Handle("/teacher/ca/save", middleware.RequireRole("teacher")(http.HandlerFunc(caHandler.SaveStudentCAScore))).Methods("POST")
	protected.Handle("/teacher/ca/class-review", middleware.RequireRole("teacher")(http.HandlerFunc(caHandler.GetClassCAReview))).Methods("GET")

	// Digital Noticeboard routes (7-day auto-expiration)
	protected.Handle("/api/notices", http.HandlerFunc(noticeHandler.GetNotices)).Methods("GET")
	protected.Handle("/api/notices", middleware.RequireAnyRole("admin", "staff", "teacher")(http.HandlerFunc(noticeHandler.CreateNotice))).Methods("POST")
	protected.Handle("/api/notices/{id}", middleware.RequireAnyRole("admin", "staff", "teacher")(http.HandlerFunc(noticeHandler.DeleteNotice))).Methods("DELETE")

	protected.Handle("/parent/register", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.RegisterParent))).Methods("POST")
	protected.Handle("/parent/all", middleware.RequireRole("admin", "staff")(http.HandlerFunc(parentHandler.GetAllParents))).Methods("GET")
	// Parents may upload their own avatar, like every other role. Registered
	// above /parent/{id} so the literal path always wins the match.
	protected.Handle("/parent/avatar", middleware.RequireAnyRole("parent")(http.HandlerFunc(parentHandler.UpdateAvatar))).Methods("POST")
	protected.HandleFunc("/parent/{id}", parentHandler.GetParentByID).Methods("GET")
	protected.Handle("/parent/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(parentHandler.DeleteParent))).Methods("DELETE")
	protected.HandleFunc("/parent/{id}/children", parentHandler.GetParentChildren).Methods("GET")
	protected.Handle("/parent/link-child", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.LinkParentToChild))).Methods("POST")
	protected.Handle("/parent/verify-link", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.VerifyParentLink))).Methods("POST")
	protected.Handle("/parent/unlink-child", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(parentHandler.UnlinkParentFromChild))).Methods("POST")

	// Result API routes
	protected.HandleFunc("/result/sessions", resultHandler.GetAcademicSessions).Methods("GET")
	protected.HandleFunc("/result/terms", resultHandler.GetTerms).Methods("GET")
	protected.Handle("/result/classes", middleware.RequireRole("admin", "staff")(http.HandlerFunc(resultHandler.GetClasses))).Methods("GET")
	// The class timetable. Admin and staff read it to review; a teacher reads it
	// scoped to their OWN assignments (the handler joins teacher_assignments),
	// which is why the teacher role appears here at all.
	protected.Handle("/result/subjects-for-class", middleware.RequireAnyRole("admin", "staff", "teacher")(http.HandlerFunc(resultHandler.GetSubjectsForClass))).Methods("GET")

	// ---------------------------------------------------------------------
	// SCORE WRITE. TEACHERS ONLY.
	//
	// These four routes are the only way a subject score enters the database,
	// and they are the reason the model changed: admin and admin staff no longer
	// enter marks. The route guard is teacher-only and the handlers re-check it,
	// because a role guard alone is not the whole rule -- a teacher may only
	// write the (class, subject) pairs an administrator has assigned to them,
	// which is checked in ResultHandler.authorizeScoreWrite against
	// teacher_assignments on every request.
	//
	// Expect a 403 from an admin or admin staff account here. That is the
	// intended behaviour now, not a bug: their result workspace is the review
	// and publish flow at /result/class-overview, /result/admin-remark,
	// /result/compile and /result/publish below.
	// ---------------------------------------------------------------------
	protected.Handle("/result/students-for-class", middleware.RequireRole("teacher")(http.HandlerFunc(resultHandler.GetStudentsForClassAndSubject))).Methods("GET")
	protected.Handle("/result/save", middleware.RequireRole("teacher")(http.HandlerFunc(resultHandler.SaveSubjectResults))).Methods("POST")
	// Batch save: the whole score sheet in one request, validated in full and
	// written in one transaction. This is what the score-entry grid's "Save All"
	// calls, and it exists because typing marks that never reached the database
	// was a silent loss -- the teacher saw no error, and the work was gone.
	//
	// /result/save above is unchanged and still works; it saves one subject at a
	// time and is kept for the flows that already use it.
	protected.Handle("/result/save-batch", middleware.RequireRole("teacher")(http.HandlerFunc(resultHandler.SaveResultsBatch))).Methods("POST")
	// The admin's remark about a student's whole term. Persisted in
	// result_remarks, keyed (student, session, term) so one term's remark can
	// never overwrite another's. Admin and staff only -- a student only ever
	// reads a remark, and only on a published result.
	protected.Handle("/result/admin-remark", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.SetAdminRemark))).Methods("POST")
	protected.Handle("/result/compile", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.CompileResults))).Methods("GET")
	// Only the assigned class teacher may publish class results. Admin and staff direct publication is removed.
	protected.Handle("/result/publish", middleware.RequireRole("teacher")(http.HandlerFunc(resultHandler.PublishResults))).Methods("POST")
	// The result-review workspace: for one class/session/term, every student
	// with their completion status, and one student's full result on demand.
	//
	// These are the read side of result entry, kept separate from
	// /result/students-for-class above because that endpoint is scoped to a
	// SINGLE subject -- it answers "who is in this class, and what did each of
	// them score in this one subject". These answer "is this class finished,
	// and what does this student's whole result look like", which is the
	// question an admin reviewing before publish actually has.
	//
	// Both handlers re-check the role themselves, so a future change to this
	// wiring cannot silently open the review of every student's result to a
	// teacher, student or parent.
	protected.Handle("/result/class-overview", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.GetClassResultOverview))).Methods("GET")
	protected.Handle("/result/student-result", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(resultHandler.GetStudentTermResult))).Methods("GET")
	// A student reading their OWN results. The role guard is load-bearing and
	// not merely tidy: GetStudentResults resolves the caller's user ID straight
	// against students.id, and this codebase has already documented that IDs
	// collide across the students/teachers/parents tables (the three are
	// separate sequences). Without the guard, a teacher or parent whose numeric
	// ID happens to match a student's would be handed that student's results.
	protected.Handle("/result/my-results", middleware.RequireRole("student")(http.HandlerFunc(resultHandler.GetStudentResults))).Methods("GET")
	// /result/my is a redundant alias of /result/my-results kept for
	// backward compatibility. Nothing in this repository calls it (verified by
	// searching every file, not just templates), but a browser still holding a
	// cached copy of an older results page would request it, and removing it
	// would turn that into a 404. It carries the same guard as its sibling so
	// the alias cannot become the softer way in.
	protected.Handle("/result/my", middleware.RequireRole("student")(http.HandlerFunc(resultHandler.GetStudentResults))).Methods("GET")
	// A parent reading a linked child's results. GetParentChildResults does
	// check parent_children before returning anything, but the route itself was
	// reachable by every authenticated role -- and with IDs colliding across
	// tables, "every authenticated role" is how a student reaches another
	// student's results by presenting a parent ID that matches.
	protected.Handle("/result/child-results", middleware.RequireRole("parent")(http.HandlerFunc(resultHandler.GetParentChildResults))).Methods("GET")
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
	// Database-aware readiness and diagnostic endpoints for administrators only.
	// No unauthenticated HTTP endpoint is permitted to trigger database pings.
	protected.Handle("/readyz", middleware.RequireRole("admin")(http.HandlerFunc(handlers.Health(db)))).Methods("GET")
	protected.Handle("/api/admin/health", middleware.RequireRole("admin")(http.HandlerFunc(handlers.AdminHealth(db)))).Methods("GET")

	// Visitor feedback management. RequireRole("admin") and NOT
	// RequireAnyRole("admin", "staff"), because admin staff must not reach
	// these: the router refuses the request before the handler runs, and each
	// handler also re-checks the role, so hiding the sidebar link is never what
	// is protecting this.
	//
	// The path shapes are distinct by segment count -- /admin/feedback/{id} is
	// three segments and /admin/feedback/{id}/status is four -- so no route can
	// shadow another, and the literal page route registered earlier on the root
	// router is a different path entirely.
	protected.Handle("/admin/feedback/{id}", middleware.RequireRole("admin")(http.HandlerFunc(feedbackHandler.AdminFeedbackDetail))).Methods("GET")
	protected.Handle("/admin/feedback/{id}/status", middleware.RequireRole("admin")(http.HandlerFunc(feedbackHandler.AdminFeedbackSetStatus))).Methods("PUT")
	protected.Handle("/admin/feedback/{id}/notes", middleware.RequireRole("admin")(http.HandlerFunc(feedbackHandler.AdminFeedbackSetNotes))).Methods("PUT")

	// Academic session & term management (admin/staff)
	protected.Handle("/academic/current", middleware.RequireAnyRole("admin", "staff", "teacher", "student", "parent")(http.HandlerFunc(academicSessionHandler.CurrentAcademic))).Methods("GET")
	protected.Handle("/academic/sessions", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(academicSessionHandler.ListSessions))).Methods("GET")
	protected.Handle("/academic/sessions", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.CreateSession))).Methods("POST")
	protected.Handle("/academic/sessions/{id}/activate", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.ActivateSession))).Methods("PUT")
	protected.Handle("/academic/sessions/{id}/close", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.CloseSession))).Methods("PUT")
	// Student registration window -- deliberately admin-only, not admin/staff.
	// Reading the session list is a staff task (ListSessions above); deciding
	// whether the school is accepting applicants is not. See
	// handlers/academic_session.go SetRegistration.
	protected.Handle("/academic/sessions/{id}/registration", middleware.RequireAnyRole("admin")(http.HandlerFunc(academicSessionHandler.SetRegistration))).Methods("PUT")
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

	// NOTE: a "/payment/record" route used to live here. It is gone, and the
	// handler with it. Two independent problems justified removing it:
	//
	//   1. Nothing called it. Searching every file in the repository (not just
	//      templates) found no fetch(), form action or link to it -- only its
	//      own definition and this registration.
	//   2. It could not work for anyone. RecordPayment used the CALLER's user ID
	//      as the student ID, so an admin calling it recorded a payment against
	//      whichever student happened to share that number (IDs collide across
	//      the students/teachers/parents tables). And it never set
	//      payment_status, which defaults to 'pending' -- so its rows could
	//      never count toward a balance, because every balance query sums only
	//      payment_status = 'success'. The Paystack initialize/verify flow
	//      replaced the capability it was reaching for.
	protected.Handle("/payment/all", middleware.RequireAnyRole("student", "admin", "staff", "parent")(http.HandlerFunc(paymentHandler.GetAllPayment))).Methods("GET")
	protected.Handle("/payment/outstanding", middleware.RequireAnyRole("student")(middleware.RequireStudentOnboardingComplete(db)(http.HandlerFunc(paymentHandler.GetOutstandingFees)))).Methods("GET")
	protected.Handle("/payment/initialize", middleware.RequireAnyRole("student")(middleware.RequireStudentOnboardingComplete(db)(http.HandlerFunc(paymentHandler.InitializePayment)))).Methods("POST")
	protected.Handle("/payment/verify", middleware.RequireAnyRole("student", "admin", "staff")(http.HandlerFunc(paymentHandler.VerifyPayment))).Methods("GET")
	protected.Handle("/payment/{id}", middleware.RequireAnyRole("student", "admin", "parent")(http.HandlerFunc(paymentHandler.GetPayment))).Methods("GET")
	protected.Handle("/payment/{id}/update", middleware.RequireAnyRole("admin")(http.HandlerFunc(paymentHandler.UpdatePaymentStatus))).Methods("PUT")
	protected.Handle("/admin/payments/export", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.ExportApprovedPayments))).Methods("GET")

	// Refund case management, verification, and audit history (Main Admin only)
	protected.Handle("/admin/payments/refunds", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.ListRefundCases))).Methods("GET")
	protected.Handle("/admin/payments/refunds", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.CreateRefundCase))).Methods("POST")
	protected.Handle("/admin/payments/refunds/reconciliation", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.GetRefundReconciliationStatus))).Methods("GET")
	protected.Handle("/admin/payments/refunds/audit", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.GetRefundAuditHistory))).Methods("GET")
	protected.Handle("/admin/payments/refunds/{id:[0-9]+}", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.GetRefundCaseDetail))).Methods("GET")
	protected.Handle("/admin/payments/refunds/{id:[0-9]+}/transition", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.TransitionRefundCase))).Methods("POST", "PUT")
	protected.Handle("/admin/payments/refunds/{id:[0-9]+}/tranches", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.RecordRefundTranche))).Methods("POST")
	protected.Handle("/admin/payments/refunds/{id:[0-9]+}/events", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.GetRefundCaseEvents))).Methods("GET")
	protected.Handle("/admin/payments/refunds/{id:[0-9]+}/tranches", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.GetRefundCaseTranches))).Methods("GET")
	protected.Handle("/admin/payments/refunds/{id:[0-9]+}/provider-verification", middleware.RequireRole("admin")(http.HandlerFunc(paymentHandler.GetRefundProviderVerification))).Methods("GET")

	// Fee structures (admin/staff define what is due; students only ever pay what exists here)
	protected.Handle("/fees", middleware.RequireAnyRole("admin", "staff")(http.HandlerFunc(feeStructureHandler.ListFeeStructures))).Methods("GET")
	protected.Handle("/fees", middleware.RequireAnyRole("admin")(http.HandlerFunc(feeStructureHandler.CreateFeeStructure))).Methods("POST")
	protected.Handle("/fees/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(feeStructureHandler.UpdateFeeStructure))).Methods("PUT")
	protected.Handle("/fees/{id}/archive", middleware.RequireAnyRole("admin")(http.HandlerFunc(feeStructureHandler.ArchiveFeeStructure))).Methods("POST", "PUT")
	protected.Handle("/fees/{id}", middleware.RequireAnyRole("admin")(http.HandlerFunc(feeStructureHandler.DeleteFeeStructure))).Methods("DELETE")

	// log.Print("Server Running on http://localhost:9000")
	// log.Fatal(http.ListenAndServe(":9000", r))

	return r
}
