import { Component, Suspense, lazy, useEffect, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { Layout, Photo, Title } from './components';
import { Feedback, Login, Registration } from './forms';
import { contactEmail, href, page } from './types';
import './styles.css';
import { ActivateAccount, ForgotPassword, ResetPassword } from './PasswordRecovery';
import { ScrollReveal } from './ScrollReveal';
import { StickyPaperCard } from './StickyPaper';
import { RoyaltyShowcase } from './RoyaltyShowcase';
import { GalleryCoverflow } from './GalleryCoverflow';
// Split out of the first download (audit RSA-020): the portal is only ever needed
// by someone signed in, and it is most of the application's code.
const Portal = lazy(() => import('./portal').then(m => ({ default: m.Portal })));
import { ImageSlideshow, HOMEPAGE_HERO_SLIDES } from './ImageSlideshow';
import { ThemeProvider } from './theme';
import {
    AboutPage,
    QualityEducationPage,
    ExperiencedTeachersPage,
    SafeEnvironmentPage,
    HolisticDevelopmentPage,
    AcademicsOverviewPage,
    EarlyYearsPage,
    PrimaryPage,
    JuniorSecondaryPage,
    SeniorSecondaryPage,
    AdmissionsPage,
    ContactPage,
    usePageSEO
} from './PublicPages';

// Dedicated Student Application Page (/apply and /register)
export function ApplyPage() {
    usePageSEO(
        'Apply to Richsteve Academy',
        'Official online student application form for Richsteve Academy Nursery, Primary, and Comprehensive College.',
        '/apply'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Online Application" title="Apply to Richsteve Academy">
                    Complete your student admission application. Please ensure all guardian and student information is accurate.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <div className="notice public-apply-banner">
                    <strong>Admission Session: {page.ActiveSession || 'Current Academic Session'}</strong>
                    <p>
                        Available classes: Primary 1–6, JSS 1–3, and SS 1–3. Nursery admission is processed directly through the school office.
                        A clear student passport photo and previous term academic result are required for admission verification.
                    </p>
                </div>
            </ScrollReveal>

            {/* Application and registration container */}
            <div id="apply" className="particle-boundary-wrap apply-section">
                <div className="register-page-wrap">
                    <div className="apply-heading-wrapper">
                        <p className="eyebrow apply-eyebrow">Apply</p>
                    </div>
                    {/* EducationalParticleField removed from registration section for clean focus */}
                    {/* <EducationalParticleField /> */}
                    <Registration />
                </div>
            </div>

            <ScrollReveal animation="fade-up">
                <section className="notice" style={{ marginTop: '32px' }}>
                    <strong>Privacy &amp; Data Protection:</strong>
                    <p>
                        All applicant and guardian information submitted through this portal is securely handled in accordance
                        with educational record safety protocols. Your contact details will only be used for official school
                        communications, portal account creation, and emergency notifications.
                    </p>
                </section>
            </ScrollReveal>
        </div>
    );
}

function Home() {
    usePageSEO(
        'Welcome',
        'Richsteve Academy Nursery, Primary and Comprehensive College in Utonkon, Benue State. A caring community where curiosity grows and character matters.',
        '/'
    );

    return (
        <>
            <section className="hero container">
                <div>
                    <span className="badge">Nursery · Primary · Comprehensive College</span>
                    <h1>Small beginnings.<br />Extraordinary futures.</h1>
                    <p>A caring community where curiosity grows, character matters and every learner has room to thrive.</p>
                    <p><strong>Richsteve Academy Nursery/Primary Comprehensive College, Utonkon, Ado L.G.A., Benue State</strong></p>
                    <div className="actions">
                        <a className="button" href={href('/apply')}>→ Apply Now</a>
                        <a className="button secondary" href={href('/about')}>Learn More</a>
                    </div>
                </div>
                <ImageSlideshow
                    images={HOMEPAGE_HERO_SLIDES}
                    containerClassName="hero-slideshow-wrap"
                    interval={5000}
                    transitionDuration={1000}
                    enableZoom={false}
                    showIndicators={true}
                    showCaptions={false}
                    ariaLabel="Richsteve Academy campus and student life slideshow"
                />
            </section>

            <div className="container home-sections">
                {/* SECTION 1: Educational Values Overview */}
                <section>
                    <ScrollReveal animation="fade-up">
                        <p className="eyebrow">The Richsteve difference</p>
                        <h2>More than lessons. A foundation for life.</h2>
                    </ScrollReveal>
                    <ScrollReveal animation="stagger" staggerDelay={80}>
                        <div className="benefits">
                            {[
                                ['Quality Education', 'Strong foundations in literacy, numeracy and discovery, with learning that builds understanding.', -1.8, 'gold', '/quality-education'],
                                ['Experienced Teachers', 'Supportive educators who make space for questions, progress and individual potential.', 1.6, 'navy', '/experienced-teachers'],
                                ['Safe Environment', 'A welcoming setting where learners are supported, respected and encouraged to grow.', -1.4, 'gold', '/safe-environment'],
                                ['Holistic Development', 'Character, creativity and confidence developed alongside academic learning.', 2.0, 'blue', '/holistic-development']
                            ].map(([title, copy, rot, pin, route]) => (
                                <StickyPaperCard key={title as string} rotation={rot as number} pinColor={pin as any} className="card">
                                    <h3>{title}</h3>
                                    <p>{copy}</p>
                                    <div className="card-action-link">
                                        <a className="button secondary learn-more-btn" href={href(route as string)}>
                                            Learn More →
                                        </a>
                                    </div>
                                </StickyPaperCard>
                            ))}
                        </div>
                    </ScrollReveal>
                </section>

                {/* SECTION 2: Short Introduction to the School */}
                <ScrollReveal animation="fade-up">
                    <section id="about" className="split">
                        <div>
                            <p className="eyebrow">About</p>
                            <h2>Rooted in community. Focused on possibility.</h2>
                            <p>Richsteve Academy brings nursery, primary and comprehensive college education together in Utonkon, Ado L.G.A., Benue State.</p>
                            <p>Our purpose is to help learners build knowledge, develop sound character and approach the future with confidence. Families and educators work together in a community that values growth.</p>

                            {/* Official School Mottos Presentation */}
                            <div className="school-mottos-card" aria-label="Official School Mottos">
                                <div className="motto-block">
                                    <span className="motto-badge">Nursery &amp; Primary</span>
                                    <p className="motto-quote">Train Up a Child</p>
                                </div>
                                <div className="motto-divider" aria-hidden="true" />
                                <div className="motto-block">
                                    <span className="motto-badge">Comprehensive College</span>
                                    <p className="motto-quote">Enhancing Human Dignity</p>
                                </div>
                            </div>

                            <div className="actions" style={{ marginTop: '20px' }}>
                                <a className="button secondary" href={href('/about')}>Read Our Full Story →</a>
                            </div>
                        </div>
                        <StickyPaperCard rotation={-1.5} pinColor="gold" as="aside" className="notice proprietor-card">
                            <h3>A welcome from the proprietor</h3>
                            <Photo name="proprietor.jpg" alt="Richsteve Academy proprietor" className="proprietor" />
                            <p>Welcome to the Richsteve Academy community. Explore our programmes, learn about admissions and discover how to begin your child’s application.</p>
                            <div className="actions">
                                <a className="button" href={href('/apply')}>Apply for Admission</a>
                            </div>
                        </StickyPaperCard>
                    </section>
                </ScrollReveal>

                {/* SECTION 3: Academic Stages Preview */}
                <section id="academics">
                    <ScrollReveal animation="fade-up">
                        <p className="eyebrow">Academics</p>
                        <h2>A considered path through every stage.</h2>
                    </ScrollReveal>
                    <ScrollReveal animation="stagger" staggerDelay={90}>
                        <div className="three-columns">
                            {[
                                ['Nursery', 'A warm introduction to learning through play, language and discovery.', 'Early foundations', -1.6, 'gold', 'Train Up a Child', '/academics/early-years'],
                                ['Primary', 'Building confident readers, curious thinkers and strong everyday skills.', 'Primary 1–6', 1.8, 'gold', 'Train Up a Child', '/academics/primary'],
                                ['Comprehensive College', 'Deeper subject knowledge, independent thinking and preparation for what comes next.', 'JSS 1–3 · SS 1–3', -1.2, 'navy', 'Enhancing Human Dignity', '/academics/junior-secondary']
                            ].map(([title, copy, detail, rot, pin, motto, route], i) => (
                                <StickyPaperCard
                                    key={title as string}
                                    rotation={rot as number}
                                    pinColor={pin as any}
                                    className={`card ${i === 1 ? 'navy' : ''}`}
                                >
                                    <span className="number">0{i + 1}</span>
                                    <h3>{title}</h3>
                                    <p>{copy}</p>
                                    <small>{detail}</small>
                                    <div className="level-motto">
                                        <span className="motto-label">Motto:</span>
                                        <span className="motto-text">“{motto}”</span>
                                    </div>
                                    <div className="card-action-link" style={{ marginTop: '16px' }}>
                                        <a className="button secondary" href={href(route as string)}>
                                            Explore Stage →
                                        </a>
                                    </div>
                                </StickyPaperCard>
                            ))}
                        </div>
                    </ScrollReveal>
                    <div style={{ marginTop: '20px', display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '12px' }}>
                        <small>Nursery is a public programme. Online class options are Primary 1–6, JSS 1–3 and SS 1–3.</small>
                        <a className="button secondary" href={href('/academics')}>View Full Curriculum Overview →</a>
                    </div>
                </section>

                {/* SECTION 4: Admissions Call-to-Action Preview */}
                <section id="admissions">
                    <ScrollReveal animation="fade-up">
                        <p className="eyebrow">Admissions</p>
                        <h2>Your next chapter starts here.</h2>
                    </ScrollReveal>
                    <ScrollReveal animation="stagger" staggerDelay={90}>
                        <div className="three-columns steps">
                            {[
                                ['Apply online', 'Complete the student application form with verified student and guardian details.', 1.5, 'gold'],
                                ['Office review', 'Our administration reviews submitted credentials, previous results and passports.', -1.8, 'navy'],
                                ['Begin your journey', 'Upon approval, student and parent accounts are activated with login credentials.', 1.4, 'gold']
                            ].map(([title, copy, rot, pin], i) => (
                                <StickyPaperCard key={title as string} rotation={rot as number} pinColor={pin as any}>
                                    <h3>0{i + 1} / {title}</h3>
                                    <p>{copy}</p>
                                </StickyPaperCard>
                            ))}
                        </div>
                    </ScrollReveal>
                    <ScrollReveal animation="fade-up" delay={100}>
                        <StickyPaperCard rotation={-1.0} pinColor="gold" className="notice">
                            <strong>Ready to apply?</strong>
                            <p>Have the applicant’s full name, intended class, parent/guardian phone, email, student passport photo and previous term academic result ready.</p>
                            <div className="actions" style={{ marginTop: '16px' }}>
                                <a className="button" href={href('/apply')}>→ Begin Online Application</a>
                                <a className="button secondary" href={href('/admissions')}>Admissions Requirements &amp; FAQ</a>
                            </div>
                        </StickyPaperCard>
                    </ScrollReveal>
                </section>

                {/* SECTION 5: Community & Account Access */}
                <ScrollReveal animation="fade-up">
                    <section className="split">
                        <article className="card navy">
                            <h2>Already part of our community?</h2>
                            <p>Students and parents can access published results and their own school information securely.</p>
                            <div className="actions">
                                <a className="button" href={href('/login')}>Student Login</a>
                                <a className="button secondary" href={href('/login')}>Parent Login</a>
                            </div>
                        </article>
                        <article className="notice">
                            <h2>We’re listening.</h2>
                            <p>Share a suggestion, a concern or a compliment. Anonymous feedback is welcome.</p>
                            <a className="button secondary" href={href('/feedback')}>Share Feedback</a>
                        </article>
                    </section>
                </ScrollReveal>

                {/* SECTION 6: Royalty Showcase (Replacing gallery preview) */}
                <section id="royalty" className="royalty-homepage-section">
                    <ScrollReveal animation="fade-up">
                        <RoyaltyShowcase />
                    </ScrollReveal>
                    <div style={{ textAlign: 'center', marginTop: '32px' }}>
                        <a className="button secondary" href={href('/gallery')}>View Full School Gallery →</a>
                    </div>
                </section>

                {/* SECTION 7: Contact Call-to-Action */}
                <ScrollReveal animation="fade-up">
                    <section id="contact">
                        <p className="eyebrow">Visit us</p>
                        <h2>Learning, close to home.</h2>
                        <p>Utonkon, Ado L.G.A., Benue State, Nigeria.</p>
                        <StickyPaperCard rotation={1.5} pinColor="gold" className="card">
                            <h3>School location</h3>
                            <a className="button secondary" href="https://maps.app.goo.gl/nqs42eWhcjiyyMsu9" target="_blank" rel="noopener noreferrer">Open school location in Maps ↗</a>
                        </StickyPaperCard>
                        <p><a href="tel:+2348065599250">+234-806-559-9250</a> · <a href={`mailto:${contactEmail()}`}>{contactEmail()}</a></p>
                        <div className="actions">
                            <a className="button secondary" href={href('/contact')}>View Complete Office &amp; Contact Info →</a>
                        </div>
                    </section>
                </ScrollReveal>
            </div>
        </>
    );
}

function Gallery() {
    usePageSEO(
        'Life at Richsteve Academy',
        'Moments that define our learning journey at Richsteve Academy in Utonkon, Benue State.',
        '/gallery'
    );
    return (
        <div className="gallery-page-container">
            <h1 className="sr-only">Life at Richsteve Academy</h1>
            <ScrollReveal animation="fade-up">
                <GalleryCoverflow />
            </ScrollReveal>
        </div>
    );
}

class Boundary extends Component<{
    children: ReactNode;
}, {
    failed: boolean;
}> {
    state = { failed: false };
    static getDerivedStateFromError() { return { failed: true }; }
    render() { return this.state.failed ? <div className="container"><h1>This page could not load</h1><p><button className="button" onClick={() => window.location.reload()}>Try again</button></p></div> : this.props.children; }
}

function App() {
    if (page.Role)
        return <Suspense fallback={<p role="status" className="container">Loading your portal…</p>}><Portal /></Suspense>;
    let content: ReactNode;
    const cleanPath = (page.Path || '').replace(/\/$/, '') || '/';
    switch (cleanPath) {
        case '/':
            content = <Home />;
            break;
        case '/about':
            content = <AboutPage />;
            break;
        case '/quality-education':
            content = <QualityEducationPage />;
            break;
        case '/experienced-teachers':
            content = <ExperiencedTeachersPage />;
            break;
        case '/safe-environment':
            content = <SafeEnvironmentPage />;
            break;
        case '/holistic-development':
            content = <HolisticDevelopmentPage />;
            break;
        case '/academics':
            content = <AcademicsOverviewPage />;
            break;
        case '/academics/early-years':
            content = <EarlyYearsPage />;
            break;
        case '/academics/primary':
            content = <PrimaryPage />;
            break;
        case '/academics/junior-secondary':
            content = <JuniorSecondaryPage />;
            break;
        case '/academics/senior-secondary':
            content = <SeniorSecondaryPage />;
            break;
        case '/admissions':
            content = <AdmissionsPage />;
            break;
        case '/apply':
        case '/register':
            content = <ApplyPage />;
            break;
        case '/contact':
            content = <ContactPage />;
            break;
        case '/login':
            content = <Login />;
            break;
        case '/forgot-password':
            content = <ForgotPassword />;
            break;
        case '/reset-password':
            content = <ResetPassword />;
            break;
        case '/activate':
            content = <ActivateAccount />;
            break;
        case '/feedback':
            content = <Feedback />;
            break;
        case '/gallery':
            content = <Gallery />;
            break;
        default:
            content = (
                <div className="container">
                    <h1>Page unavailable</h1>
                    <p>The requested page could not be found.</p>
                    <a className="button" href="/">Return to Homepage</a>
                </div>
            );
    }
    return <Layout>{content}</Layout>;
}

document.title = `${page.Title || 'Welcome'} · Richsteve Academy`;
createRoot(document.getElementById('root')!).render(
    <Boundary>
        <ThemeProvider>
            <App />
        </ThemeProvider>
    </Boundary>
);
