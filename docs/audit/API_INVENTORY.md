# RCCU MASTER API ENDPOINT INVENTORY

**Project:** Richsteve Academy (RCCU) School Management System  
**Date:** October 30, 2026  
**Auditor:** Technical Documentation Architect, Go Backend Engineer  
**Status:** CURRENT & VERIFIED  

---

## 1. Public Endpoints (No Authentication Required)

| Method | Path | Description | Handler / Controller |
| :---: | :--- | :--- | :--- |
| `GET` | `/` | Public website homepage | `pageHandler.Home` |
| `GET` | `/gallery` | Public campus photo gallery | `pageHandler.Gallery` |
| `GET` | `/login` | Public login interface | `pageHandler.LoginPage` |
| `GET` | `/register` | Public student application page | `pageHandler.Register` |
| `GET` | `/feedback` | Public feedback submission page | `pageHandler.Feedback` |
| `POST` | `/login` | User credential authentication & JWT issue | `loginHandler.Login` |
| `POST` | `/token` | API token exchange | `tokenHandler.GetToken` |
| `POST` | `/student/register` | Student online registration submission | `registrationHandler.RegisterStudent` |
| `POST` | `/feedback` | Public visitor inquiry/feedback | `feedbackHandler.PublicSubmitFeedback` |
| `GET` | `/registration/status` | Admission window open/closed status | `registrationWindowHandler.GetStatus` |
| `GET` | `/static/*` | Static assets, images, React SPA bundles | `http.FileServer` |

---

## 2. Authentication & Session Endpoints

| Method | Path | Role / Gate | Description |
| :---: | :--- | :--- | :--- |
| `POST` | `/logout` | Any authenticated user | Revokes active JWT token in `jwt_sessions` |
| `POST` | `/first-login/complete` | Authenticated student | Completes password change & avatar photo setup |

---

## 3. Administrative & Onboarding Endpoints

| Method | Path | Role Required | Description |
| :---: | :--- | :--- | :--- |
| `GET` | `/admin/onboard` | `admin` strictly | Canonical teacher onboarding panel |
| `GET` | `/admin/registration` | `admin` | Legacy route — returns **301 Permanent Redirect** to `/admin/onboard` |
| `POST` | `/teacher/register` | `admin` strictly | Administrative teacher account onboarding |
| `GET` | `/admin/settings` | `admin` strictly | Global school & portal settings |
| `GET` | `/admin/profile` | `admin`, `staff` | Admin profile information |
| `GET` | `/admin/feedback` | `admin` | List all visitor feedback submissions |
| `GET` | `/admin/feedback/{id}` | `admin` | View individual feedback inquiry |
| `PUT` | `/admin/feedback/{id}/status` | `admin` | Update feedback status (reviewed, replied) |
| `PUT` | `/admin/feedback/{id}/notes` | `admin` | Add internal administrative notes |
| `GET` | `/admin/payments/export` | `admin` | Export approved payments as CSV / ZIP |

---

## 4. Student Management & Academic Progression Endpoints

| Method | Path | Role Required | Description |
| :---: | :--- | :--- | :--- |
| `GET` | `/student/all` | `admin`, `staff` | List active student directory |
| `GET` | `/student/pending` | `admin`, `staff` | List pending student registration applications |
| `GET` | `/student/{id}` | `admin`, `staff`, `student`, `parent` | Retrieve student profile details |
| `PUT` | `/student/{id}/status` | `admin`, `staff` | Approve or reject pending student application |
| `PUT` | `/student/{id}` | `admin`, `staff` | Update student profile information |
| `DELETE` | `/student/{id}` | `admin` strictly | Remove student record |
| `GET` | `/classes` | `admin`, `staff` | List all canonical classes |
| `GET` | `/classes/{id}/students` | `admin`, `staff` | List students enrolled in specified class |
| `GET` | `/promotion/preview` | `admin`, `staff` | Preview students eligible for promotion |
| `POST` | `/promotion/promote` | `admin`, `staff` | Bulk promote students to next class level |
| `POST` | `/promotion/graduate` | `admin`, `staff` | Transition terminal class to alumni status |
| `GET` | `/promotion/graduated` | `admin`, `staff` | List graduated student archive |
| `POST` | `/promotion/departure` | `admin`, `staff` | Record official student departure |

---

## 5. Continuous Assessment, Scores & Results Endpoints

| Method | Path | Role Required | Description |
| :---: | :--- | :--- | :--- |
| `POST` | `/scores/entry` | `teacher` | Submit subject scores (CA + Exam) |
| `GET` | `/scores/class/{class_id}` | `teacher`, `admin`, `staff` | View scores for specific class |
| `GET` | `/result/student/{id}` | `student`, `parent`, `admin`, `teacher` | Retrieve student terminal report card |
| `GET` | `/result/student/{id}/pdf` | `student`, `parent`, `admin` | Download printable official result PDF |
| `PUT` | `/result/{id}/remarks` | `teacher`, `admin` | Update teacher & principal remarks |
| `PUT` | `/result/{id}/publish` | `admin` strictly | Publish results to student/parent portal |

---

## 6. Financial & Payment Processing Endpoints

| Method | Path | Role Required | Description |
| :---: | :--- | :--- | :--- |
| `GET` | `/payment/all` | `student`, `admin`, `staff`, `parent` | Query payment transaction history |
| `GET` | `/payment/outstanding` | `student` | Query outstanding term fees |
| `POST` | `/payment/initialize` | `student` | Initialize Paystack payment transaction |
| `GET` | `/payment/verify` | `student`, `admin`, `staff` | Verify Paystack payment reference |
| `GET` | `/payment/{id}` | `student`, `admin`, `parent` | Retrieve payment receipt record |
| `PUT` | `/payment/{id}/update` | `admin` strictly | Manually update or approve offline fee payment |
| `GET` | `/fees` | `admin`, `staff` | List configured school fee structures |
| `POST` | `/fees` | `admin` strictly | Create new fee structure |
| `DELETE` | `/fees/{id}` | `admin` strictly | Delete fee structure |

---

## 7. Digital Noticeboard Endpoints

| Method | Path | Role Required | Description |
| :---: | :--- | :--- | :--- |
| `GET` | `/admin/noticeboard` | `admin` | Administrative noticeboard view |
| `GET` | `/admin-staff/noticeboard` | `staff` | Staff noticeboard view |
| `GET` | `/teacher/noticeboard` | `teacher` | Teacher noticeboard view |
| `GET` | `/student/noticeboard` | `student` | Student noticeboard view |
| `GET` | `/parent/noticeboard` | `parent` | Parent noticeboard view |
| `POST` | `/notices` | `admin`, `staff` | Publish new official school notice |
| `DELETE` | `/notices/{id}` | `admin` strictly | Archive or remove published notice |

