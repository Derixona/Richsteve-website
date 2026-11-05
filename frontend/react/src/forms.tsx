import { useEffect, useRef, useState, type FormEvent } from 'react';
import { submit, submitWithProgress, portalDestination } from './api';
import { Field, Notice, Title } from './components';
import { asset, href, page } from './types';
import { TypewriterHeading } from './TypewriterHeading';
import { ImageSlideshow, LOGIN_INTRO_SLIDES } from './ImageSlideshow';
import { AnimatedActionButton } from './AnimatedActionButton';
import { RegistrationFileUpload } from './RegistrationFileUpload';
export function Registration() {
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [success, setSuccess] = useState<{
        reg_number: string;
        message: string;
    } | null>(null);
    const [shake, setShake] = useState(false);
    const [regSuccess, setRegSuccess] = useState(false);
    const [uploadPercent, setUploadPercent] = useState<number | null>(null);

    // Form field states for real-time validation and progress calculation
    const [fullName, setFullName] = useState('');
    const [email, setEmail] = useState('');
    const [phoneNumber, setPhoneNumber] = useState('');
    const [className, setClassName] = useState('');
    const [admissionType, setAdmissionType] = useState('standard');
    const [previousSchool, setPreviousSchool] = useState('');
    const [gender, setGender] = useState('');
    const [dateOfBirth, setDateOfBirth] = useState('');
    const [guardianName, setGuardianName] = useState('');
    const [guardianEmail, setGuardianEmail] = useState('');
    const [guardianPhone, setGuardianPhone] = useState('');
    const [smsConsent, setSmsConsent] = useState(false);

    // Passport photo state (Phase 24.3 & 24.5)
    const [photo, setPhoto] = useState<File | null>(null);
    const [preview, setPreview] = useState('');
    const [passportConfirmationType, setPassportConfirmationType] = useState<'compliant' | 'uniform_exception' | ''>('');
    const uniformException = passportConfirmationType === 'uniform_exception';
    const passportConfirmed = passportConfirmationType === 'compliant';
    const [uniformExceptionReason, setUniformExceptionReason] = useState('');
    const photoFileInput = useRef<HTMLInputElement>(null);

    // Academic result state (Phase 24.2 & 24.5)
    const [resultFile, setResultFile] = useState<File | null>(null);
    const [resultPreview, setResultPreview] = useState('');
    const [resultFileType, setResultFileType] = useState<'image' | 'pdf' | ''>('');
    const [academicException, setAcademicException] = useState(false);
    const [academicExceptionReason, setAcademicExceptionReason] = useState('');
    const resultFileInput = useRef<HTMLInputElement>(null);

    // Passport preview cleanup
    useEffect(() => {
        if (!photo) {
            setPreview('');
            return;
        }
        const url = URL.createObjectURL(photo);
        setPreview(url);
        return () => URL.revokeObjectURL(url);
    }, [photo]);

    // Academic result preview cleanup
    useEffect(() => {
        if (!resultFile) {
            setResultPreview('');
            setResultFileType('');
            return;
        }
        const url = URL.createObjectURL(resultFile);
        setResultPreview(url);
        setResultFileType(resultFile.type === 'application/pdf' ? 'pdf' : 'image');
        return () => URL.revokeObjectURL(url);
    }, [resultFile]);

    // Helper: is previous academic result required for this class / admission type?
    const isResultRequired = (c: string, adm: string) => {
        if (adm === 'transfer') return true;
        if (!c) return false;
        const upper = c.trim().toUpperCase();
        if (upper.startsWith('JSS') || upper.startsWith('SS')) return true;
        if (upper.startsWith('PRIMARY')) {
            if (upper === 'PRIMARY 1' || upper === 'PRIMARY 1A' || upper === 'PRIMARY 1B') return false;
            return true;
        }
        return false;
    };

    const resultMandatory = isResultRequired(className, admissionType);

    // Helper: validate email address format
    const isValidEmail = (addr: string) => {
        const trimmed = addr.trim();
        if (!trimmed.includes('@')) return false;
        const parts = trimmed.split('@');
        return parts.length === 2 && parts[1].includes('.') && parts[1].length >= 3;
    };

    // Calculate real-time applicable required fields and progress
    const isGenderValid = gender === 'male' || gender === 'female';
    const isDateOfBirthValid = dateOfBirth.trim().length > 0 && new Date(`${dateOfBirth}T00:00:00`) < new Date(new Date().toDateString());
    const isPassportConfirmationValid = passportConfirmationType === 'compliant' || (passportConfirmationType === 'uniform_exception' && uniformExceptionReason.trim().length > 0);
    const isAcademicResultValid = resultFile !== null || (academicException && academicExceptionReason.trim().length > 0);

    const requiredChecks = [
        { id: 'full_name', label: 'Full name', valid: fullName.trim().length > 0, applicable: true },
        { id: 'email', label: 'Email address', valid: isValidEmail(email), applicable: true },
        { id: 'class', label: 'Class', valid: className.trim().length > 0, applicable: true },
        { id: 'gender', label: 'Gender', valid: isGenderValid, applicable: true },
        { id: 'date_of_birth', label: 'Date of birth', valid: isDateOfBirthValid, applicable: true },
        { id: 'previous_school', label: 'Previous school', valid: previousSchool.trim().length > 0, applicable: admissionType === 'transfer' },
        { id: 'passport', label: 'Student passport photograph', valid: photo !== null, applicable: true },
        { id: 'passport_confirmed', label: 'Passport requirements confirmation', valid: isPassportConfirmationValid, applicable: true },
        { id: 'uniform_exception_reason', label: 'Uniform exception reason', valid: uniformExceptionReason.trim().length > 0, applicable: uniformException },
        { id: 'academic_result', label: 'Previous academic result', valid: isAcademicResultValid, applicable: true },
        { id: 'guardian_name', label: 'Parent/Guardian full name', valid: guardianName.trim().length > 0, applicable: true },
        { id: 'guardian_email', label: 'Parent/Guardian email address', valid: isValidEmail(guardianEmail), applicable: true },
        { id: 'guardian_phone', label: 'Parent/Guardian phone number', valid: guardianPhone.trim().length > 0, applicable: true },
    ];

    const applicableFields = requiredChecks.filter(c => c.applicable);
    const completedFields = applicableFields.filter(c => c.valid);
    const progressPercent = applicableFields.length > 0 ? Math.round((completedFields.length / applicableFields.length) * 100) : 0;
    const isComplete = progressPercent === 100;

    async function send(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy || success || regSuccess)
            return;
        setError('');
        setShake(false);

        const form = new FormData(e.currentTarget);
        if (form.get('sms_consent') && !String(form.get('phone_number') || '').trim()) {
            setError('Enter a phone number to receive SMS updates.');
            setShake(true);
            return;
        }

        // Student gender & date of birth validation — mandatory in Phase 26.1
        if (!gender || (gender !== 'male' && gender !== 'female')) {
            setError("Please select the student's gender.");
            setShake(true);
            return;
        }
        if (!dateOfBirth) {
            setError("Please enter the student's date of birth.");
            setShake(true);
            return;
        }
        const birth = String(form.get('date_of_birth') || '');
        if (birth && new Date(`${birth}T00:00:00`) >= new Date(new Date().toDateString())) {
            setError('Date of birth must be before today.');
            setShake(true);
            return;
        }

        // Student phone number is optional, but if provided validate format
        if (phoneNumber.trim() && !/^(\+?[0-9\s\-()]{7,20})$/.test(phoneNumber.trim())) {
            setError('Please enter a valid student phone number or leave it blank.');
            setShake(true);
            return;
        }

        // Guardian validation — all three fields are compulsory
        const gName  = String(form.get('guardian_name')  || '').trim();
        const gEmail = String(form.get('guardian_email') || '').trim();
        const gPhone = String(form.get('guardian_phone') || '').trim();
        if (!gName) {
            setError('Parent/Guardian full name is required.');
            setShake(true);
            return;
        }
        if (!gEmail) {
            setError('Parent/Guardian email address is required.');
            setShake(true);
            return;
        }
        if (!gEmail.includes('@') || !gEmail.split('@')[1]?.includes('.')) {
            setError('Please enter a valid parent/guardian email address.');
            setShake(true);
            return;
        }
        if (!gPhone) {
            setError('Parent/Guardian phone number is required.');
            setShake(true);
            return;
        }

        // Passport photograph check (Phase 24.3 & 24.5)
        if (!photo) {
            setError('Student passport photograph is required.');
            setShake(true);
            return;
        }
        if (!passportConfirmationType) {
            setError('Please confirm whether the passport meets the school requirements or requires a school-uniform exception.');
            setShake(true);
            return;
        }
        if (passportConfirmationType === 'uniform_exception' && !uniformExceptionReason.trim()) {
            setError('Please explain why the student does not yet have the school uniform.');
            setShake(true);
            return;
        }

        // Academic result check (Phase 24.5)
        if (!academicException && !resultFile) {
            setError('Previous academic result is required. If unavailable, please request an exception and provide a reason.');
            setShake(true);
            return;
        }
        if (academicException && !academicExceptionReason.trim()) {
            setError("Please explain why the student's previous academic result is unavailable.");
            setShake(true);
            return;
        }

        // Overall progress validation check
        if (!isComplete) {
            const firstIncomplete = applicableFields.find(c => !c.valid);
            setError(`Please complete all required fields before submitting. Incomplete: ${firstIncomplete?.label || 'Required field'} (Progress: ${progressPercent}%)`);
            setShake(true);
            return;
        }

        setBusy(true);
        try {
            if (photo && !form.has('avatar')) {
                form.set('avatar', photo);
            }
            if (resultFile && !form.has('academic_result')) {
                form.set('academic_result', resultFile);
            }
            form.set('passport_confirmation_type', passportConfirmationType);
            form.set('passport_confirmed', passportConfirmationType === 'compliant' ? 'true' : 'false');
            form.set('uniform_exception', passportConfirmationType === 'uniform_exception' ? 'true' : 'false');
            if (passportConfirmationType === 'uniform_exception') {
                form.set('uniform_exception_reason', uniformExceptionReason);
            }
            if (academicException) {
                form.set('academic_exception', 'true');
                form.set('academic_result_exception_requested', 'true');
                form.set('academic_exception_reason', academicExceptionReason);
            }
            setUploadPercent(0);
            const res = await submitWithProgress<{ reg_number: string; message: string }>('/register', form, setUploadPercent);
            setRegSuccess(true);
            setTimeout(() => {
                setSuccess(res);
            }, 600);
        }
        catch (err) {
            setError((err as Error).message);
            setShake(true);
        }
        finally {
            setBusy(false);
            setUploadPercent(null);
        }
    }
    if (success)
        return (
            <div className="auth-portal-page">
                <header className="auth-brand-bar">
                    <div className="auth-brand-container">
                        <a href={href('/')} className="auth-brand-link">
                            <img src={asset('Rcculogo.png')} alt="Richsteve Academy Shield" className="auth-brand-logo" />
                            <div className="auth-brand-text">
                                <strong className="auth-brand-name">RICHSTEVE ACADEMY</strong>
                                <span className="auth-brand-divider" aria-hidden="true">|</span>
                                <span className="auth-brand-levels">Nursery • Primary • Comprehensive College</span>
                            </div>
                        </a>
                    </div>
                </header>
                <div className="registration-portal-wrap">
                    <section className="registration-portal-card" style={{ maxWidth: '640px', margin: '32px auto' }}>
                        <Notice>
                            <h2>Application submitted</h2>
                            <p>Your registration number: <strong>{success.reg_number}</strong></p>
                            <p>{success.message}</p>
                            <p>Keep this reference. Your application awaits office review. Login credentials will be emailed after approval.</p>
                            <p>Your passport photograph and documents were received with your application.</p>
                        </Notice>
                        <a className="button secondary" href={href('/login')}>Return to login</a>
                    </section>
                </div>
            </div>
        );

    return (
        <div className="auth-portal-page">
            {/* Corner Decorative SVGs */}
            <svg className="auth-corner-tr" viewBox="0 0 500 350" fill="none" aria-hidden="true">
                <path d="M120 0C280 80 420 180 500 350V0H120Z" fill="#002045" />
                <path d="M100 0C260 85 410 195 500 375" stroke="#FED65B" strokeWidth="16" strokeLinecap="round" />
            </svg>
            <svg className="auth-corner-bl" viewBox="0 0 450 320" fill="none" aria-hidden="true">
                <path d="M0 320V120C120 160 260 220 380 320H0Z" fill="#002045" />
                <path d="M0 100C130 145 280 210 410 320" stroke="#FED65B" strokeWidth="10" opacity="0.75" strokeLinecap="round" />
            </svg>

            {/* School Branding Header Bar */}
            <header className="auth-brand-bar">
                <div className="auth-brand-container">
                    <a href={href('/')} className="auth-brand-link">
                        <img src={asset('Rcculogo.png')} alt="Richsteve Academy Shield" className="auth-brand-logo" />
                        <div className="auth-brand-text">
                            <strong className="auth-brand-name">RICHSTEVE ACADEMY</strong>
                            <span className="auth-brand-divider" aria-hidden="true">|</span>
                            <span className="auth-brand-levels">Nursery • Primary • Comprehensive College</span>
                        </div>
                    </a>
                </div>
            </header>

            <div className="registration-portal-wrap">
                <div className="registration-portal-header">
                    <h1 className="registration-portal-title">Apply to Richsteve Academy</h1>
                    <p className="registration-portal-subtitle">Begin your child's educational journey with Richsteve Academy.</p>
                    <span className={`badge ${page.RegistrationOpen ? 'success' : ''}`}>
                        {page.RegistrationOpen ? '✓ Registration open' : page.RegistrationUnavailable ? 'Registration unavailable' : 'Registration closed'}
                    </span>
                    {page.ActiveSession && <p style={{ margin: '8px 0 0', fontSize: '0.92rem', color: '#64748b' }}>Academic session: <strong>{page.ActiveSession}</strong></p>}
                </div>

                {!page.RegistrationOpen ? (
                    <section className="registration-portal-card">
                        <Notice>{page.ClosedMessage || 'Registration is unavailable. Please contact the school office.'}</Notice>
                    </section>
                ) : (
                    <section className="registration-portal-card">
                        {/* Phase 24.2: Registration Progress Indicator */}
                        <div className="registration-progress-card" role="region" aria-label="Registration Progress">
                            <div className="progress-header">
                                <h3>Registration Progress</h3>
                                <span className="progress-stats">{completedFields.length} of {applicableFields.length} required fields completed</span>
                            </div>
                            <div className="progress-track" role="progressbar" aria-valuenow={progressPercent} aria-valuemin={0} aria-valuemax={100} aria-label="Registration completion percentage">
                                <div className={`progress-fill${isComplete ? ' complete' : ''}`} style={{ width: `${progressPercent}%` }} />
                            </div>
                            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: '6px' }}>
                                <p className="progress-status-msg">
                                    {isComplete ? <span className="badge success">✓ All required information has been completed.</span> : `Progress: ${progressPercent}%`}
                                </p>
                                <strong style={{ fontSize: '0.95rem', color: isComplete ? '#166534' : 'var(--navy)' }}>{progressPercent}%</strong>
                            </div>
                        </div>

                        <form onSubmit={send} aria-busy={busy}>
                            {error && <Notice error>{error}</Notice>}
                            <fieldset disabled={busy}>
                                <legend className="sr-only">Applicant details</legend>

        <div className="form-grid">
            <Field label="Full name *"><input name="full_name" required autoComplete="name" value={fullName} onChange={e => setFullName(e.target.value)} placeholder="Enter applicant’s full name"/></Field>
            <Field label="Email address *" hint="Use an email you can access."><input name="email" type="email" required autoComplete="email" value={email} onChange={e => setEmail(e.target.value)} placeholder="applicant@example.com"/></Field>
            <Field label="Student Phone Number (Optional)"><input name="phone_number" type="tel" autoComplete="tel" value={phoneNumber} onChange={e => setPhoneNumber(e.target.value)} placeholder="Enter student phone number (optional)"/></Field>
            <Field label="Admission Type *">
                <select name="admission_type" value={admissionType} onChange={e => setAdmissionType(e.target.value)}>
                    <option value="standard">Standard Admission</option>
                    <option value="transfer">Transfer from Another School</option>
                </select>
            </Field>
            <Field label="Class *" hint="Choose an official school class."><select name="class" required value={className} onChange={e => setClassName(e.target.value)}><option value="" disabled>Select a class</option>{page.Classes?.map(c => <option key={c}>{c}</option>)}</select></Field>
            {admissionType === 'transfer' && (
                <Field label="Previous School Name *" hint="Name of school previously attended.">
                    <input name="previous_school" required value={previousSchool} onChange={e => setPreviousSchool(e.target.value)} placeholder="Enter previous school name" />
                </Field>
            )}
            <Field label="Gender *"><select name="gender" required value={gender} onChange={e => setGender(e.target.value)}><option value="">Select Gender</option><option value="male">Male</option><option value="female">Female</option></select></Field>
            <Field label="Date of Birth *" hint="Must be a date before today."><input name="date_of_birth" type="date" required value={dateOfBirth} onChange={e => setDateOfBirth(e.target.value)} autoComplete="bday"/></Field>
        </div>

        {/* Phase 24.3: Student Passport Photograph */}
        <fieldset className="passport-upload-section" style={{ border: '1px solid #d2dced', borderRadius: '12px', padding: '20px', margin: '24px 0', background: '#ffffff' }}>
            <legend style={{ fontWeight: 700, color: 'var(--navy)', textTransform: 'uppercase', padding: '0 8px' }}>
                Student Passport Photograph *
            </legend>

            <div className="passport-requirements-card">
                <h4>Passport Photograph Requirements</h4>
                <ul>
                    <li><span className="check-icon">✓</span> Plain white background</li>
                    <li><span className="check-icon">✓</span> Official Richsteve Academy school uniform</li>
                    <li><span className="check-icon">✓</span> Clear, front-facing photograph</li>
                    <li><span className="check-icon">✓</span> Student's face must be fully visible</li>
                    <li><span className="check-icon">✓</span> Recent photograph with good lighting</li>
                    <li><span className="check-icon">✓</span> Only the student should appear in the photograph</li>
                    <li><span className="check-icon">✓</span> No heavy filters or distracting accessories</li>
                </ul>
            </div>

            <p style={{ fontSize: '0.86rem', color: '#64748b', margin: '0 0 14px' }}>
                Upload a recent, clear passport photograph with a plain white background while wearing the official Richsteve Academy school uniform. (JPEG, PNG or GIF · maximum 5 MB)
            </p>

            <RegistrationFileUpload
                id="application-photo"
                name="avatar"
                heading="Upload Student Passport Photograph *"
                subtext="JPG, JPEG or PNG — Maximum 5 MB"
                dropText="Drag & Drop Your Photo Here"
                maxSizeNotice="Max. file size 5MB"
                browseText="Browse Files"
                accept="image/jpeg,image/png,image/gif"
                maxSizeBytes={5 * 1024 * 1024}
                file={photo}
                previewUrl={preview}
                fileType="image"
                onFileChange={setPhoto}
                onError={setError}
                replaceText="Replace Photo"
                removeText="Remove Photo"
                inputRef={photoFileInput}
            />

            {/* Phase 24.5: Passport Photograph Confirmation — Single Choice */}
            <div className="passport-confirmation-section">
                <h4 className="passport-confirmation-title">
                    PASSPORT PHOTOGRAPH CONFIRMATION *
                </h4>
                <div className="passport-radio-group" role="radiogroup" aria-required="true" aria-label="Passport photograph confirmation">
                    <label className={`passport-radio-option ${passportConfirmationType === 'compliant' ? 'selected' : ''}`}>
                        <input
                            type="radio"
                            name="passport_confirmation_type"
                            value="compliant"
                            checked={passportConfirmationType === 'compliant'}
                            onChange={() => {
                                setPassportConfirmationType('compliant');
                                setUniformExceptionReason('');
                                setError('');
                            }}
                        />
                        <span className="passport-radio-text">
                            My uploaded passport photograph meets the school's requirements, including a plain white background and the official Richsteve Academy school uniform.
                        </span>
                    </label>

                    <label className={`passport-radio-option ${passportConfirmationType === 'uniform_exception' ? 'selected' : ''}`}>
                        <input
                            type="radio"
                            name="passport_confirmation_type"
                            value="uniform_exception"
                            checked={passportConfirmationType === 'uniform_exception'}
                            onChange={() => {
                                setPassportConfirmationType('uniform_exception');
                                setError('');
                            }}
                        />
                        <span className="passport-radio-text">
                            The student does not yet have the official Richsteve Academy school uniform, and I am requesting a uniform exception.
                            {/* Student does not yet have the school uniform */}
                        </span>
                    </label>
                </div>

                {passportConfirmationType === 'uniform_exception' && (
                    <div className="exception-reason-box">
                        <label htmlFor="uniform-exception-reason">Reason for Uniform Exception *</label>
                        <textarea
                            id="uniform-exception-reason"
                            name="uniform_exception_reason"
                            className="exception-textarea"
                            required
                            value={uniformExceptionReason}
                            onChange={e => setUniformExceptionReason(e.target.value)}
                            placeholder="Explain why the student cannot currently provide a photograph wearing the official Richsteve Academy school uniform."
                            rows={3}
                        />
                        <div className="exception-pending-badge">
                            <span aria-hidden="true">ℹ</span> Exception Requested — Pending Review
                        </div>
                    </div>
                )}
            </div>
            {/* Backward-compatibility metadata */}
            <input type="hidden" name="passport_confirmed" value={passportConfirmationType === 'compliant' ? 'true' : 'false'} />
            <input type="hidden" name="uniform_exception" value={uniformException ? 'true' : 'false'} />
        </fieldset>

        {/* Phase 24.2 & 24.5: Previous Academic Result Upload */}
        <fieldset className="result-upload-section" style={{ border: '1px solid #d2dced', borderRadius: '12px', padding: '20px', margin: '24px 0', background: '#ffffff' }}>
            <legend style={{ fontWeight: 700, color: 'var(--navy)', textTransform: 'uppercase', padding: '0 8px' }}>
                PREVIOUS ACADEMIC RESULT *
            </legend>
            <p style={{ fontSize: '0.86rem', color: '#64748b', margin: '0 0 14px' }}>
                {className.toUpperCase().startsWith('JSS 1')
                    ? 'Primary 6 completion result / certificate is compulsory for admission into JSS 1.'
                    : admissionType === 'transfer'
                    ? "Previous school's last-term academic report card is compulsory for transfer students."
                    : 'Most recent academic report card is compulsory for admission into this class. If unavailable, request an exception below.'}
            </p>

            <RegistrationFileUpload
                id="academic-result-file"
                name="academic_result"
                heading="Upload Previous Academic Result *"
                subtext="PDF, JPG, JPEG or PNG — Maximum 5 MB"
                dropText="Drag & Drop Your Result Here"
                maxSizeNotice="Max. file size 5MB"
                browseText="Browse Files"
                accept=".pdf,image/jpeg,image/png,image/gif"
                maxSizeBytes={5 * 1024 * 1024}
                file={resultFile}
                previewUrl={resultPreview}
                fileType={resultFileType}
                onFileChange={setResultFile}
                onError={setError}
                replaceText="Replace Document"
                removeText="Remove Document"
                inputRef={resultFileInput}
            />

            {/* Academic Result Exception Option (Phase 24.5) */}
            <div className="academic-exception-section">
                <label className="academic-exception-label">
                    <input
                        name="academic_exception"
                        type="checkbox"
                        checked={academicException}
                        onChange={e => {
                            const checked = e.target.checked;
                            setAcademicException(checked);
                            if (!checked) {
                                setAcademicExceptionReason('');
                            }
                            setError('');
                        }}
                    />
                    <span>I cannot provide the required previous academic result and would like to request an exception.</span>
                </label>

                {academicException && (
                    <div className="exception-reason-box">
                        <label htmlFor="academic-exception-reason">Reason for Academic Result Exception *</label>
                        <textarea
                            id="academic-exception-reason"
                            name="academic_exception_reason"
                            className="exception-textarea"
                            required
                            value={academicExceptionReason}
                            onChange={e => setAcademicExceptionReason(e.target.value)}
                            placeholder="Explain why the student's previous academic result is unavailable."
                            rows={3}
                        />
                        <div className="exception-pending-badge">
                            <span aria-hidden="true">ℹ</span> Exception Requested — Pending Review
                        </div>
                    </div>
                )}
            </div>
        </fieldset>

        {/* Parent / Guardian Information Section */}
        <fieldset className="guardian-section">
            <legend>Parent / Guardian Information</legend>
            <p className="guardian-intro">All three fields below are required. The school will contact the parent or guardian when this application is reviewed.</p>
            <div className="form-grid">
                <Field label="Parent/Guardian Full Name *"><input name="guardian_name" required autoComplete="name" value={guardianName} onChange={e => setGuardianName(e.target.value)} placeholder="Enter parent or guardian's full name"/></Field>
                <Field label="Parent/Guardian Email Address *" hint="Approval notification will be sent here."><input name="guardian_email" type="email" required autoComplete="email" value={guardianEmail} onChange={e => setGuardianEmail(e.target.value)} placeholder="guardian@example.com"/></Field>
                <Field label="Parent/Guardian Phone Number *" hint="Nigerian or international number (e.g. 08012345678)."><input name="guardian_phone" type="tel" required autoComplete="tel" value={guardianPhone} onChange={e => setGuardianPhone(e.target.value)} placeholder="e.g. 08012345678"/></Field>
            </div>
        </fieldset>

        <label className="check"><input name="sms_consent" type="checkbox" value="true" checked={smsConsent} onChange={e => setSmsConsent(e.target.checked)}/> Send SMS updates about this application</label>
        <AnimatedActionButton
            className="wide"
            type="submit"
            label="Submit registration"
            disabled={busy || regSuccess}
            loading={busy}
            loadingText="Submitting..."
            loadingLabel="Submitting..."
            success={regSuccess}
            successText="Submitted!"
            successLabel="Registration Submitted"
            shake={shake}
            onShakeEnd={() => setShake(false)}
        >
            Submit registration
            {/* → Submit registration */}
        </AnimatedActionButton>
        {uploadPercent !== null && (
            <div role="status" aria-live="polite" className="registration-upload-status">
                <progress max={100} value={uploadPercent} aria-label="Application upload progress" />
                <span>{uploadPercent < 100 ? `Uploading your application… ${uploadPercent}%` : 'Saving your application and documents… please keep this page open.'}</span>
            </div>
        )}
        <small>No password is needed to apply. Credentials will be issued following administrative review and verification.</small>
        </fieldset></form></section>)}
        </div>
        </div>
    );
}
export function Login() {
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [visible, setVisible] = useState(false);
    const [loginSuccess, setLoginSuccess] = useState(false);
    const [shake, setShake] = useState(false);

    async function send(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy || loginSuccess)
            return;
        setBusy(true);
        setError('');
        setShake(false);
        const data = new FormData(e.currentTarget);
        try {
            const result = await submit<{
                redirect: string;
                token: string;
                role: string;
            }>('/login', { email: data.get('identifier'), password: data.get('password') });
            const destination = portalDestination(result.redirect);
            if (!result.token)
                throw new Error('Sign-in could not be completed. Please try again.');
            setLoginSuccess(true);
            setTimeout(() => {
                window.location.assign(destination);
            }, 600);
        }
        catch (err) {
            setError((err as Error).message);
            setBusy(false);
            setShake(true);
        }
    }

    return (
        <div className="auth-portal-page">
            {/* Corner Decorative SVGs */}
            <svg className="auth-corner-tr" viewBox="0 0 500 350" fill="none" aria-hidden="true">
                <path d="M120 0C280 80 420 180 500 350V0H120Z" fill="#002045" />
                <path d="M100 0C260 85 410 195 500 375" stroke="#FED65B" strokeWidth="16" strokeLinecap="round" />
            </svg>
            <svg className="auth-corner-bl" viewBox="0 0 450 320" fill="none" aria-hidden="true">
                <path d="M0 320V120C120 160 260 220 380 320H0Z" fill="#002045" />
                <path d="M0 100C130 145 280 210 410 320" stroke="#FED65B" strokeWidth="10" opacity="0.75" strokeLinecap="round" />
            </svg>

            {/* Top School Branding Bar */}
            <header className="auth-brand-bar">
                <div className="auth-brand-container">
                    <a href={href('/')} className="auth-brand-link">
                        <img src={asset('Rcculogo.png')} alt="Richsteve Academy Shield" className="auth-brand-logo" />
                        <div className="auth-brand-text">
                            <strong className="auth-brand-name">RICHSTEVE ACADEMY</strong>
                            <span className="auth-brand-divider" aria-hidden="true">|</span>
                            <span className="auth-brand-levels">Nursery • Primary • Comprehensive College</span>
                        </div>
                    </a>
                </div>
            </header>

            {/* Main Two-Column Layout */}
            <main className="auth-main-container">
                <div className="auth-grid">
                    {/* Left Column: Welcome Intro, Heading, Description, Slideshow, Mottos */}
                    <div className="auth-left-col">
                        <div className="auth-pill-badge">
                            Welcome to Richsteve Academy (RCCU)
                        </div>
                        <h1 className="auth-hero-heading">
                            Small beginnings.<br />
                            Extraordinary futures.
                        </h1>
                        <p className="auth-hero-desc">
                            A caring community where curiosity grows, character matters and every learner has room to thrive.
                        </p>

                        <div className="auth-slideshow-container">
                            <ImageSlideshow
                                images={LOGIN_INTRO_SLIDES}
                                containerClassName="login-slideshow-wrap"
                                interval={5000}
                                transitionDuration={1000}
                                enableZoom={false}
                                showIndicators={true}
                                showCaptions={false}
                                ariaLabel="Richsteve Academy learning materials and student achievement slideshow"
                            />
                        </div>

                        {/* Official School Mottos */}
                        <div className="auth-mottos-row">
                            <div className="auth-motto-card">
                                <span className="motto-badge-icon" aria-hidden="true">🌱</span>
                                <div className="motto-text-wrap">
                                    <span className="motto-level">Nursery & Primary</span>
                                    <strong className="motto-text">"Train Up a Child"</strong>
                                </div>
                            </div>
                            <div className="auth-motto-card">
                                <span className="motto-badge-icon" aria-hidden="true">🎓</span>
                                <div className="motto-text-wrap">
                                    <span className="motto-level">Comprehensive College</span>
                                    <strong className="motto-text">"Enhancing Human Dignity"</strong>
                                </div>
                            </div>
                        </div>
                    </div>

                    {/* Right Column: Modern White Login Card */}
                    <div className="auth-right-col">
                        <section className="auth-card">
                            <div className="auth-card-header">
                                <h2 className="auth-card-title">
                                    <TypewriterHeading />
                                </h2>
                                <p className="auth-card-subtitle">Log in to your account to continue</p>
                            </div>

                            <form onSubmit={send} aria-busy={busy} className="auth-form">
                                {error && <Notice error>{error}</Notice>}
                                <fieldset disabled={busy || loginSuccess} className="auth-fieldset">
                                    <legend className="sr-only">Sign in credentials</legend>

                                    {/* Username or Email field */}
                                    <div className="auth-input-group">
                                        <label htmlFor="identifier" className="sr-only">Username or Email Address</label>
                                        <div className="auth-input-wrap">
                                            <span className="auth-input-icon" aria-hidden="true">
                                                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                                                    <path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"></path>
                                                    <circle cx="12" cy="7" r="4"></circle>
                                                </svg>
                                            </span>
                                            <input
                                                id="identifier"
                                                name="identifier"
                                                required
                                                autoComplete="username"
                                                placeholder="Username or Email Address"
                                                className="auth-input-field"
                                            />
                                        </div>
                                    </div>

                                    {/* Password field */}
                                    <div className="auth-input-group">
                                        <label htmlFor="password" className="sr-only">Password</label>
                                        <div className="auth-input-wrap">
                                            <span className="auth-input-icon" aria-hidden="true">
                                                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                                                    <rect x="3" y="11" width="18" height="11" rx="2" ry="2"></rect>
                                                    <path d="M7 11V7a5 5 0 0 1 10 0v4"></path>
                                                </svg>
                                            </span>
                                            <input
                                                id="password"
                                                name="password"
                                                type={visible ? 'text' : 'password'}
                                                required
                                                autoComplete="current-password"
                                                placeholder="Password"
                                                className="auth-input-field has-toggle"
                                            />
                                            <button
                                                type="button"
                                                className="auth-toggle-btn"
                                                aria-pressed={visible}
                                                aria-label={visible ? 'Hide password' : 'Show password'}
                                                onClick={() => setVisible(!visible)}
                                            >
                                                {visible ? (
                                                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                                                        <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"></path>
                                                        <line x1="1" y1="1" x2="23" y2="23"></line>
                                                    </svg>
                                                ) : (
                                                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                                                        <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"></path>
                                                        <circle cx="12" cy="12" r="3"></circle>
                                                    </svg>
                                                )}
                                            </button>
                                        </div>
                                    </div>

                                    {/* Remember me & Forgot password */}
                                    <div className="auth-options-row">
                                        <label className="auth-remember-check">
                                            <input name="remember" type="checkbox" />
                                            <span>Remember me</span>
                                        </label>
                                        <a href={href('/forgot-password')} className="auth-forgot-link">
                                            Forgot password?
                                        </a>
                                    </div>

                                    {/* Liquid Gold Action Button */}
                                    <AnimatedActionButton
                                        className="wide auth-action-btn"
                                        type="submit"
                                        label="Secure Login"
                                        disabled={busy || loginSuccess}
                                        loading={busy}
                                        loadingText="Signing in..."
                                        loadingLabel="Signing In..."
                                        success={loginSuccess}
                                        successText="Login successful!"
                                        successLabel="Login Successful"
                                        shake={shake}
                                        onShakeEnd={() => setShake(false)}
                                    >
                                        Secure Login
                                        {/* Secure Login → */}
                                    </AnimatedActionButton>
                                </fieldset>
                            </form>

                            {/* Divider */}
                            <div className="auth-or-divider">
                                <span>OR</span>
                            </div>

                            {/* Register Link */}
                            <p className="auth-switch-text">
                                Don't have an account? <a href={href('/register')} className="auth-register-link">Register now</a>
                            </p>
                        </section>
                    </div>
                </div>
            </main>
        </div>
    );
}
export function Feedback() {
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [success, setSuccess] = useState(page.Submitted ? page.NoticeMessage || 'Thank you for your feedback.' : ''), [message, setMessage] = useState('');
    async function send(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy || success)
            return;
        setBusy(true);
        setError('');
        const data = new FormData(e.currentTarget);
        try {
            const result = await submit<{
                message: string;
            }>('/feedback', Object.fromEntries(data));
            setSuccess(result.message || 'Thank you for your feedback.');
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <div className="container"><Title eyebrow="Our community" title="Share your feedback">Help us improve the Richsteve Academy experience.</Title><section className="card">{success ? <Notice><h2>Thank you</h2>{success}</Notice> : <><div className="notice"><strong>Your voice matters</strong><p>You may submit anonymously. Only the main school Admin can review your feedback; this is not a public thread.</p></div><form onSubmit={send} aria-busy={busy}>{error && <Notice error>{error}</Notice>}{!error && page.NoticeMessage && <Notice error>{page.NoticeMessage}</Notice>}<fieldset disabled={busy}><legend className="sr-only">Feedback details</legend><div className="trap" aria-hidden="true"><label>Website (leave empty)<input name="website" tabIndex={-1} autoComplete="off"/></label></div><input type="hidden" name="form_started" value={page.FormStarted || ''}/><div className="form-grid"><Field label="Your Name (optional)" hint="Maximum 120 characters"><input name="name" maxLength={120} autoComplete="name" placeholder="Enter your name"/></Field><Field label="Your Email (optional)" hint="Maximum 254 characters"><input name="email" type="email" maxLength={254} autoComplete="email" placeholder="you@example.com"/></Field></div><Field label="Feedback Type"><select name="category" defaultValue="general">{page.Categories?.map(c => <option key={c.Value} value={c.Value}>{c.Label}</option>)}</select></Field><fieldset className="ratings"><legend>Rating (optional)</legend>{['', '1', '2', '3', '4', '5'].map(value => <label key={value}><input type="radio" name="rating" value={value} defaultChecked={value === ''}/><span>{value || 'No rating'}</span></label>)}</fieldset><Field label="Your Feedback *" hint={`5–4000 characters · ${message.length} / 4000`}><textarea name="message" value={message} onChange={e => setMessage(e.target.value)} minLength={5} maxLength={4000} required rows={5} placeholder="Tell us what worked well or what we could improve…"/></Field><button type="submit">{busy ? 'Submitting…' : 'Give Feedback'}</button></fieldset></form></>}</section></div>;
}
