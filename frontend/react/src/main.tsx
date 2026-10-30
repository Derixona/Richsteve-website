import { Component, useEffect, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { Layout, Photo, Title } from './components';
import { Feedback, Login, Registration } from './forms';
import { href, page } from './types';
import './styles.css';
import { Portal } from './portal';
import { ScrollReveal } from './ScrollReveal';
import { StickyPaperCard } from './StickyPaper';
import { CurvedGallery } from './CurvedGallery';
import { EducationalParticleField } from './EducationalParticleField';
import { ImageSlideshow, HOMEPAGE_HERO_SLIDES } from './ImageSlideshow';
import { ThemeProvider } from './theme';

function Home() {
    useEffect(() => {
        const clean = (page.Path || '').replace(/\/$/, '');
        if (clean === '/admissions') {
            const el = document.getElementById('admissions');
            if (el) el.scrollIntoView({ behavior: 'smooth' });
        } else if (clean === '/contact') {
            const el = document.getElementById('contact');
            if (el) el.scrollIntoView({ behavior: 'smooth' });
        }
    }, []);
    return (
        <>
            <section className="hero container">
                <div>
                    <span className="badge">Nursery · Primary · Comprehensive College</span>
                    <h1>Small beginnings.<br />Extraordinary futures.</h1>
                    <p>A caring community where curiosity grows, character matters and every learner has room to thrive.</p>
                    <p><strong>Richsteve Academy Nursery/Primary Comprehensive College, Utonkon, Ado L.G.A., Benue State</strong></p>
                    <div className="actions">
                        <a className="button" href="#apply">→ Apply Now</a>
                        <a className="button secondary" href="#about">Learn More</a>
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

            <ScrollReveal animation="fade-up">
                <section className="stats" aria-label="School community">
                    {[['Students', page.TotalStudents], ['Teachers', page.TotalTeachers], ['Parents', page.TotalParents]].map(([label, count]) => (
                        <div key={label}>
                            <strong>{page.StatisticsAvailable ? Number(count).toLocaleString() : '—'}</strong>
                            <p>{label}</p>
                            {!page.StatisticsAvailable && <small>Live count unavailable</small>}
                        </div>
                    ))}
                </section>
            </ScrollReveal>

            <div className="container home-sections">
                <section>
                    <ScrollReveal animation="fade-up">
                        <p className="eyebrow">The Richsteve difference</p>
                        <h2>More than lessons. A foundation for life.</h2>
                    </ScrollReveal>
                    <ScrollReveal animation="stagger" staggerDelay={80}>
                        <div className="benefits">
                            {[
                                ['Quality Education', 'Strong foundations in literacy, numeracy and discovery, with learning that builds understanding.', -1.8, 'gold'],
                                ['Experienced Teachers', 'Supportive educators who make space for questions, progress and individual potential.', 1.6, 'navy'],
                                ['Safe Environment', 'A welcoming setting where learners are supported, respected and encouraged to grow.', -1.4, 'gold'],
                                ['Holistic Development', 'Character, creativity and confidence developed alongside academic learning.', 2.0, 'blue']
                            ].map(([title, copy, rot, pin]) => (
                                <StickyPaperCard key={title as string} rotation={rot as number} pinColor={pin as any} className="card">
                                    <h3>{title}</h3>
                                    <p>{copy}</p>
                                </StickyPaperCard>
                            ))}
                        </div>
                    </ScrollReveal>
                </section>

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
                        </div>
                        <StickyPaperCard rotation={-1.5} pinColor="gold" as="aside" className="notice">
                            <h3>A welcome from the proprietor</h3>
                            <Photo name="proprietor.jpg" alt="Richsteve Academy proprietor" className="proprietor" />
                            <p>Welcome to the Richsteve Academy community. Explore our programmes, learn about admissions and discover how to begin your child’s application.</p>
                        </StickyPaperCard>
                    </section>
                </ScrollReveal>

                <section id="academics">
                    <ScrollReveal animation="fade-up">
                        <p className="eyebrow">Academics</p>
                        <h2>A considered path through every stage.</h2>
                    </ScrollReveal>
                    <ScrollReveal animation="stagger" staggerDelay={90}>
                        <div className="three-columns">
                            {[
                                ['Nursery', 'A warm introduction to learning through play, language and discovery.', 'Early foundations', -1.6, 'gold', 'Train Up a Child'],
                                ['Primary', 'Building confident readers, curious thinkers and strong everyday skills.', 'Primary 1–6', 1.8, 'gold', 'Train Up a Child'],
                                ['Comprehensive College', 'Deeper subject knowledge, independent thinking and preparation for what comes next.', 'JSS 1–3 · SS 1–3', -1.2, 'navy', 'Enhancing Human Dignity']
                            ].map(([title, copy, detail, rot, pin, motto], i) => (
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
                                </StickyPaperCard>
                            ))}
                        </div>
                    </ScrollReveal>
                    <small>Nursery is a public programme. Online class options are Primary 1–6, JSS 1–3 and SS 1–3.</small>
                </section>

                <section id="admissions">
                    <ScrollReveal animation="fade-up">
                        <p className="eyebrow">Admissions</p>
                        <h2>Your next chapter starts here.</h2>
                    </ScrollReveal>
                    <ScrollReveal animation="stagger" staggerDelay={90}>
                        <div className="three-columns steps">
                            {[
                                ['Apply online', 'Complete the student registration form with your name, email and intended class.', 1.5, 'gold'],
                                ['Office review', 'Keep your registration reference. The school office reviews every pending application.', -1.8, 'navy'],
                                ['Begin your journey', 'After approval, login details are emailed. Sign in and complete account setup.', 1.4, 'gold']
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
                            <strong>Before you apply</strong>
                            <p>Have the applicant’s full name, a reachable email address and an official class choice ready. Phone, gender, date of birth and passport photograph are optional. Additional office requirements must be confirmed with the school.</p>
                        </StickyPaperCard>
                    </ScrollReveal>
                </section>

                {/* Phase 26.1: Tiny decorative particles removed from registration section */}
                {/* <EducationalParticleField /> */}
                <section id="apply" className="particle-boundary-wrap apply-section">
                    <ScrollReveal animation="fade-up">
                        <div className="apply-heading-wrapper">
                            <p className="eyebrow apply-eyebrow">Apply</p>
                        </div>
                        <Registration />
                    </ScrollReveal>
                </section>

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

                <ScrollReveal animation="fade-up">
                    <section id="contact">
                        <p className="eyebrow">Visit us</p>
                        <h2>Learning, close to home.</h2>
                        <p>Utonkon, Ado L.G.A., Benue State, Nigeria.</p>
                        <StickyPaperCard rotation={1.5} pinColor="gold" className="card">
                            <h3>School location</h3>
                            <a className="button secondary" href="https://maps.app.goo.gl/nqs42eWhcjiyyMsu9" target="_blank" rel="noopener noreferrer">Open school location in Maps ↗</a>
                        </StickyPaperCard>
                        <p><a href="tel:+2348065599250">+234-806-559-9250</a> · <a href="mailto:richsteve503@gmail.com">richsteve503@gmail.com</a></p>
                    </section>
                </ScrollReveal>
            </div>
        </>
    );
}

function Gallery() {
    return (
        <div className="container">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Our school" title="Life at Richsteve">Moments that define our learning journey.</Title>
            </ScrollReveal>
            <CurvedGallery />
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
        return <Portal />;
    let content: ReactNode;
    const cleanPath = (page.Path || '').replace(/\/$/, '') || '/';
    switch (cleanPath) {
        case '/':
        case '/admissions':
        case '/contact':
            content = <Home />;
            break;
        case '/login':
            content = <Login />;
            break;
        case '/register':
            content = (
                <div className="register-page-wrap">
                    <Registration />
                </div>
            );
            break;
        case '/feedback':
            content = <Feedback />;
            break;
        case '/gallery':
            content = <Gallery />;
            break;
        default: content = <div className="container"><h1>Page unavailable</h1><a href="/">Return home</a></div>;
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
