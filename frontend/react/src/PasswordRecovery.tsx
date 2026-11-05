import { useState, type FormEvent } from 'react';
import { submit } from './api';
import { Field, Notice, Title } from './components';
import { href } from './types';

/** Asks for a reset link. The answer is the same whether or not the address exists. */
export function ForgotPassword() {
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function send(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        setBusy(true);
        setError('');
        const data = new FormData(e.currentTarget);
        try {
            const result = await submit<{ message: string }>('/password/forgot', { email: data.get('email') });
            setMessage(result.message);
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return (
        <div className="container public-page">
            <Title eyebrow="Account help" title="Forgot your password?">Enter the email address on your account and we will send you a link to choose a new password.</Title>
            <section className="card password-recovery-card">
                {error && <Notice error>{error}</Notice>}
                {message
                    ? <Notice>{message}</Notice>
                    : <form onSubmit={send}>
                        <fieldset disabled={busy}>
                            <legend className="sr-only">Request a password reset link</legend>
                            <Field label="Email address *"><input name="email" type="email" required autoComplete="email" /></Field>
                            <button type="submit">{busy ? 'Sending…' : 'Send reset link'}</button>
                        </fieldset>
                    </form>}
                <p><a href={href('/login')}>Back to sign in</a></p>
                <p><small>School administrators and office staff: please contact the system administrator to reset your account.</small></p>
            </section>
        </div>
    );
}

/** Chooses a new password, from the link in the email. */
export function ResetPassword() {
    const token = new URLSearchParams(window.location.search).get('token') || '';
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [done, setDone] = useState('');
    async function send(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const data = new FormData(e.currentTarget);
        const password = String(data.get('new_password') || '');
        if (password !== String(data.get('confirm_password') || '')) {
            setError('The two passwords do not match.');
            return;
        }
        setBusy(true);
        setError('');
        try {
            const result = await submit<{ message: string }>('/password/reset', { token, new_password: password });
            setDone(result.message);
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return (
        <div className="container public-page">
            <Title eyebrow="Account help" title="Choose a new password">You will be signed out everywhere else once it is changed.</Title>
            <section className="card password-recovery-card">
                {error && <Notice error>{error}</Notice>}
                {done
                    ? <><Notice>{done}</Notice><a className="button" href={href('/login')}>Go to sign in</a></>
                    : !token
                        ? <><Notice error>This reset link is incomplete. Please request a new one.</Notice><a className="button secondary" href={href('/forgot-password')}>Request a new link</a></>
                        : <form onSubmit={send}>
                            <fieldset disabled={busy}>
                                <legend className="sr-only">New password</legend>
                                <Field label="New password *" hint="At least 8 characters."><input name="new_password" type="password" required minLength={8} autoComplete="new-password" /></Field>
                                <Field label="Confirm new password *"><input name="confirm_password" type="password" required minLength={8} autoComplete="new-password" /></Field>
                                <button type="submit">{busy ? 'Saving…' : 'Change password'}</button>
                            </fieldset>
                        </form>}
            </section>
        </div>
    );
}

/** A new account's owner chooses their password, from the link in their own email. */
export function ActivateAccount() {
    const token = new URLSearchParams(window.location.search).get('token') || '';
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [done, setDone] = useState('');
    async function send(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const data = new FormData(e.currentTarget);
        const password = String(data.get('new_password') || '');
        if (password !== String(data.get('confirm_password') || '')) {
            setError('The two passwords do not match.');
            return;
        }
        setBusy(true);
        setError('');
        try {
            const result = await submit<{ message: string }>('/account/activate', { token, new_password: password });
            setDone(result.message);
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return (
        <div className="container public-page">
            <Title eyebrow="Welcome" title="Activate your account">Choose the password you will use to sign in. Nobody else, including the school, will know it.</Title>
            <section className="card password-recovery-card">
                {error && <Notice error>{error}</Notice>}
                {done
                    ? <><Notice>{done}</Notice><a className="button" href={href('/login')}>Go to sign in</a></>
                    : !token
                        ? <><Notice error>This activation link is incomplete. Use "Forgot password?" on the sign-in page, or contact the school office.</Notice><a className="button secondary" href={href('/forgot-password')}>Forgot password</a></>
                        : <form onSubmit={send}>
                            <fieldset disabled={busy}>
                                <legend className="sr-only">Choose a password</legend>
                                <Field label="New password *" hint="At least 8 characters."><input name="new_password" type="password" required minLength={8} autoComplete="new-password" /></Field>
                                <Field label="Confirm password *"><input name="confirm_password" type="password" required minLength={8} autoComplete="new-password" /></Field>
                                <button type="submit">{busy ? 'Activating…' : 'Activate account'}</button>
                            </fieldset>
                        </form>}
            </section>
        </div>
    );
}
