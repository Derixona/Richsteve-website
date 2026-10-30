import { useState, useRef, useEffect, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { RegistrationFileUpload } from './RegistrationFileUpload';
import { AnimatedActionButton } from './AnimatedActionButton';

export interface StudentFirstLoginModalProps {
    scenario: 'A' | 'B';
    needsPhoto: boolean;
    needsPassword: boolean;
    onComplete: () => void;
    onPhotoUploaded: (src: string) => void;
    onPasswordChanged: () => void;
    onLogout: () => void;
    logoutBusy?: boolean;
}

export function StudentFirstLoginModal({
    scenario,
    needsPhoto: initialNeedsPhoto,
    needsPassword: initialNeedsPassword,
    onComplete,
    onPhotoUploaded,
    onPasswordChanged,
    onLogout,
    logoutBusy = false,
}: StudentFirstLoginModalProps) {
    const dialogRef = useRef<HTMLDialogElement>(null);

    // Track active requirements and partial completion state
    const [needsPhoto, setNeedsPhoto] = useState(initialNeedsPhoto);
    const [needsPassword, setNeedsPassword] = useState(initialNeedsPassword);
    const [photoSaved, setPhotoSaved] = useState(!initialNeedsPhoto);
    const [passwordSaved, setPasswordSaved] = useState(!initialNeedsPassword);

    // Photo state
    const [photoFile, setPhotoFile] = useState<File | null>(null);
    const [previewUrl, setPreviewUrl] = useState('');
    const [uniformException, setUniformException] = useState(false);
    const [uniformExceptionReason, setUniformExceptionReason] = useState('');

    // Password state
    const [currentPassword, setCurrentPassword] = useState('');
    const [newPassword, setNewPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [showCurrent, setShowCurrent] = useState(false);
    const [showNew, setShowNew] = useState(false);
    const [showConfirm, setShowConfirm] = useState(false);

    // UI feedback state
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [successMessage, setSuccessMessage] = useState('');
    const [shake, setShake] = useState(false);
    const [isComplete, setIsComplete] = useState(false);

    // Ensure native dialog is mounted modally and cannot be closed with Escape
    useEffect(() => {
        const dialog = dialogRef.current;
        if (!dialog) return;
        if (!dialog.open) {
            try {
                dialog.showModal();
            } catch {
                // Ignore if already open
            }
        }
    }, []);

    // Create object URL for photo preview when selected
    useEffect(() => {
        if (!photoFile) {
            setPreviewUrl('');
            return;
        }
        const url = URL.createObjectURL(photoFile);
        setPreviewUrl(url);
        return () => URL.revokeObjectURL(url);
    }, [photoFile]);

    // Handle form submission
    async function handleSubmit(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy || isComplete) return;

        setError('');
        setSuccessMessage('');
        setShake(false);

        // 1. Validate photo if still required
        if (needsPhoto && !photoSaved) {
            if (!photoFile) {
                setError('Student passport photograph is compulsory. Please select a valid passport photo.');
                setShake(true);
                return;
            }
            if (uniformException && !uniformExceptionReason.trim()) {
                setError('Please explain why the student does not yet have the school uniform (reason for uniform exception is required).');
                setShake(true);
                return;
            }
        }

        // 2. Validate password if still required
        if (needsPassword && !passwordSaved) {
            if (!currentPassword) {
                setError('Please enter your current temporary password.');
                setShake(true);
                return;
            }
            if (!newPassword) {
                setError('Please enter your new password.');
                setShake(true);
                return;
            }
            if (newPassword.length < 6) {
                setError('New password must be at least 6 characters.');
                setShake(true);
                return;
            }
            if (newPassword !== confirmPassword) {
                setError('New password and confirmation do not match.');
                setShake(true);
                return;
            }
            if (newPassword === currentPassword) {
                setError('New password must be different from your current temporary password.');
                setShake(true);
                return;
            }
        }

        setBusy(true);

        try {
            // Step 1: Upload photo if needed and not already saved
            if (needsPhoto && !photoSaved && photoFile) {
                const photoData = new FormData();
                photoData.append('avatar', photoFile);
                if (uniformException) {
                    photoData.append('uniform_exception', 'true');
                    photoData.append('passport_confirmation_type', 'uniform_exception');
                    photoData.append('uniform_exception_reason', uniformExceptionReason);
                } else {
                    photoData.append('passport_confirmation_type', 'compliant');
                }

                try {
                    const avatarRes = await request<{ avatar_path: string }>(
                        '/student/avatar',
                        'POST',
                        photoData
                    );
                    setPhotoSaved(true);
                    setNeedsPhoto(false);
                    onPhotoUploaded(avatarRes.avatar_path);
                } catch (photoErr) {
                    setError(`Passport photograph upload failed: ${(photoErr as Error).message}`);
                    setShake(true);
                    setBusy(false);
                    return;
                }
            }

            // Step 2: Change password if needed and not already saved
            if (needsPassword && !passwordSaved) {
                try {
                    await request<{ message: string }>(
                        '/change-password',
                        'PUT',
                        { old_password: currentPassword, new_password: newPassword }
                    );
                    setPasswordSaved(true);
                    setNeedsPassword(false);
                    onPasswordChanged();
                } catch (pwErr) {
                    const msg = (pwErr as Error).message || 'Failed to update password';
                    setError(
                        photoSaved
                            ? `Password update failed: ${msg}. Your uploaded photograph has been preserved.`
                            : msg
                    );
                    setShake(true);
                    setBusy(false);
                    return;
                }
            }

            // Step 3: Complete onboarding
            setIsComplete(true);
            setSuccessMessage('Your account setup is complete.');
            setTimeout(() => {
                onComplete();
            }, 1000);
        } catch (err) {
            setError((err as Error).message || 'An unexpected error occurred.');
            setShake(true);
        } finally {
            setBusy(false);
        }
    }

    const isScenarioA = scenario === 'A' || !initialNeedsPhoto;

    return (
        <dialog
            ref={dialogRef}
            className={`student-first-login-modal ${shake ? 'shake-animation' : ''}`}
            aria-labelledby="first-login-title"
            aria-describedby="first-login-subtitle"
            onCancel={e => {
                // Non-dismissible: prevent closing via Escape
                e.preventDefault();
            }}
        >
            <div className="student-modal-inner">
                {/* Header */}
                <div className="student-modal-header">
                    <span className="badge" style={{ marginBottom: '8px' }}>
                        First-Time Account Setup
                    </span>
                    <h2 id="first-login-title">
                        {isScenarioA
                            ? 'Welcome to Richsteve Academy'
                            : 'Complete Your Student Account Setup'}
                    </h2>
                    <p id="first-login-subtitle" className="student-modal-subtitle">
                        {isScenarioA
                            ? 'Secure your student account by creating a new password.'
                            : 'Upload your passport photograph and create a secure password to continue.'}
                    </p>
                </div>

                {/* Notifications & Error Banners */}
                {error && <Notice error>{error}</Notice>}
                {successMessage && <Notice>{successMessage}</Notice>}

                <form onSubmit={handleSubmit} noValidate>
                    {/* SCENARIO B ONLY: SECTION 1 - STUDENT PASSPORT PHOTOGRAPH */}
                    {!isScenarioA && (
                        <div className="setup-section passport-setup-section">
                            <h3 className="setup-section-heading">
                                SECTION 1: STUDENT PASSPORT PHOTOGRAPH
                            </h3>

                            {photoSaved ? (
                                <div className="photo-saved-banner">
                                    <span className="check-icon" aria-hidden="true">✓</span>
                                    <div>
                                        <strong>Passport Photograph Saved</strong>
                                        <p>Your photograph has been successfully attached to your student profile.</p>
                                    </div>
                                </div>
                            ) : (
                                <>
                                    {/* Requirements box */}
                                    <div className="passport-requirements-box">
                                        <h4>Passport Photograph Requirements</h4>
                                        <ul className="requirements-checklist">
                                            <li><span className="check-icon" aria-hidden="true">✓</span> Plain white background</li>
                                            <li><span className="check-icon" aria-hidden="true">✓</span> Official Richsteve Academy school uniform</li>
                                            <li><span className="check-icon" aria-hidden="true">✓</span> Clear, front-facing photograph</li>
                                            <li><span className="check-icon" aria-hidden="true">✓</span> Student's face clearly visible</li>
                                            <li><span className="check-icon" aria-hidden="true">✓</span> Recent photograph</li>
                                            <li><span className="check-icon" aria-hidden="true">✓</span> Good lighting</li>
                                            <li><span className="check-icon" aria-hidden="true">✓</span> Only the student appears</li>
                                        </ul>
                                    </div>

                                    {/* Modern Drag and Drop File Upload */}
                                    <RegistrationFileUpload
                                        id="student-setup-avatar"
                                        name="avatar"
                                        heading="Upload Student Passport Photograph *"
                                        subtext="JPG, JPEG or PNG — Maximum 5 MB"
                                        dropText="Drag & Drop Your Passport Photograph Here"
                                        browseText="Browse Files"
                                        accept="image/jpeg,image/png,image/gif"
                                        maxSizeBytes={5 * 1024 * 1024}
                                        file={photoFile}
                                        previewUrl={previewUrl}
                                        fileType="image"
                                        onFileChange={setPhotoFile}
                                        onError={setError}
                                        replaceText="Replace Photograph"
                                        removeText="Remove Photograph"
                                        required={needsPhoto && !photoSaved}
                                    />

                                    {/* Uniform Exception Workflow */}
                                    <div className="uniform-exception-container">
                                        <label className="uniform-exception-checkbox">
                                            <input
                                                type="checkbox"
                                                name="uniform_exception"
                                                checked={uniformException}
                                                onChange={e => {
                                                    setUniformException(e.target.checked);
                                                    if (!e.target.checked) setUniformExceptionReason('');
                                                }}
                                            />
                                            <span>Student does not yet have the school uniform (exception requested).</span>
                                        </label>

                                        {uniformException && (
                                            <div className="exception-reason-box" style={{ marginTop: '10px' }}>
                                                <label htmlFor="student-uniform-exception-reason">
                                                    Reason for Uniform Exception *
                                                </label>
                                                <textarea
                                                    id="student-uniform-exception-reason"
                                                    name="uniform_exception_reason"
                                                    className="exception-textarea"
                                                    required
                                                    value={uniformExceptionReason}
                                                    onChange={e => setUniformExceptionReason(e.target.value)}
                                                    placeholder="Explain why the student cannot currently provide a photograph wearing the official Richsteve Academy school uniform."
                                                    rows={3}
                                                />
                                                <div className="exception-pending-badge">
                                                    <span aria-hidden="true">ℹ</span> Exception Requested — Pending Administrative Review
                                                </div>
                                            </div>
                                        )}
                                    </div>
                                </>
                            )}
                        </div>
                    )}

                    {/* SECTION 2 / PASSWORD CHANGE SECTION */}
                    <div className="setup-section password-setup-section">
                        <h3 className="setup-section-heading">
                            {isScenarioA ? 'CHANGE PASSWORD' : 'SECTION 2: CHANGE PASSWORD'}
                        </h3>

                        {passwordSaved ? (
                            <div className="photo-saved-banner">
                                <span className="check-icon" aria-hidden="true">✓</span>
                                <div>
                                    <strong>Password Successfully Updated</strong>
                                    <p>Your new credentials are saved.</p>
                                </div>
                            </div>
                        ) : (
                            <fieldset disabled={busy || isComplete} style={{ border: 0, padding: 0, margin: 0 }}>
                                <div className="setup-password-field">
                                    <Field label="Current / Temporary Password *">
                                        <div className="password-input-wrapper">
                                            <input
                                                name="current_password"
                                                type={showCurrent ? 'text' : 'password'}
                                                required
                                                autoComplete="current-password"
                                                value={currentPassword}
                                                onChange={e => setCurrentPassword(e.target.value)}
                                                placeholder="Enter temporary password received via email"
                                            />
                                            <button
                                                type="button"
                                                className="password-toggle-btn"
                                                aria-label={showCurrent ? 'Hide password' : 'Show password'}
                                                onClick={() => setShowCurrent(!showCurrent)}
                                            >
                                                {showCurrent ? 'Hide' : 'Show'}
                                            </button>
                                        </div>
                                    </Field>
                                </div>

                                <div className="setup-password-field">
                                    <Field label="New Password *" hint="Must be at least 6 characters and different from temporary password.">
                                        <div className="password-input-wrapper">
                                            <input
                                                name="new_password"
                                                type={showNew ? 'text' : 'password'}
                                                minLength={6}
                                                required
                                                autoComplete="new-password"
                                                value={newPassword}
                                                onChange={e => setNewPassword(e.target.value)}
                                                placeholder="Enter your new secure password"
                                            />
                                            <button
                                                type="button"
                                                className="password-toggle-btn"
                                                aria-label={showNew ? 'Hide password' : 'Show password'}
                                                onClick={() => setShowNew(!showNew)}
                                            >
                                                {showNew ? 'Hide' : 'Show'}
                                            </button>
                                        </div>
                                    </Field>
                                </div>

                                <div className="setup-password-field">
                                    <Field label="Confirm New Password *">
                                        <div className="password-input-wrapper">
                                            <input
                                                name="confirm_password"
                                                type={showConfirm ? 'text' : 'password'}
                                                minLength={6}
                                                required
                                                autoComplete="new-password"
                                                value={confirmPassword}
                                                onChange={e => setConfirmPassword(e.target.value)}
                                                placeholder="Re-enter your new password"
                                            />
                                            <button
                                                type="button"
                                                className="password-toggle-btn"
                                                aria-label={showConfirm ? 'Hide password' : 'Show password'}
                                                onClick={() => setShowConfirm(!showConfirm)}
                                            >
                                                {showConfirm ? 'Hide' : 'Show'}
                                            </button>
                                        </div>
                                    </Field>
                                </div>
                            </fieldset>
                        )}
                    </div>

                    {/* Actions Row */}
                    <div className="student-modal-actions">
                        <AnimatedActionButton
                            className="wide setup-submit-btn"
                            type="submit"
                            label={isScenarioA ? 'Change Password' : 'Complete Setup'}
                            loadingLabel={isScenarioA ? 'Updating Password...' : 'Completing Setup...'}
                            successLabel={isScenarioA ? 'Password Updated!' : 'Setup Complete!'}
                            loading={busy}
                            success={isComplete}
                            disabled={busy || isComplete}
                            shake={shake}
                            onShakeEnd={() => setShake(false)}
                        >
                            {isScenarioA ? 'Change Password' : 'Complete Setup'}
                        </AnimatedActionButton>

                        <div className="student-modal-secondary-actions">
                            <button
                                type="button"
                                className="secondary modal-logout-btn"
                                disabled={busy}
                                onClick={onLogout}
                            >
                                {logoutBusy ? 'Signing out…' : 'Log out'}
                            </button>
                        </div>
                    </div>
                </form>
            </div>
        </dialog>
    );
}

