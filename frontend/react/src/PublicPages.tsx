import { useEffect, type ReactNode } from 'react';
import { Title, Photo } from './components';
import { CurvedGallery } from './CurvedGallery';
import { Registration } from './forms';
import { StickyPaperCard } from './StickyPaper';
import { ScrollReveal } from './ScrollReveal';
import { contactEmail, href, page } from './types';

// Helper to update SEO metadata and page title dynamically
export function usePageSEO(title: string, description: string, canonicalPath: string) {
    useEffect(() => {
        document.title = `${title} · Richsteve Academy`;
        let metaDesc = document.querySelector('meta[name="description"]');
        if (!metaDesc) {
            metaDesc = document.createElement('meta');
            metaDesc.setAttribute('name', 'description');
            document.head.appendChild(metaDesc);
        }
        metaDesc.setAttribute('content', description);

        let canonical = document.querySelector('link[rel="canonical"]');
        if (!canonical) {
            canonical = document.createElement('link');
            canonical.setAttribute('rel', 'canonical');
            document.head.appendChild(canonical);
        }
        canonical.setAttribute('href', `https://richsteveschool.com.ng${canonicalPath}`);
        window.scrollTo({ top: 0, behavior: 'instant' });
    }, [title, description, canonicalPath]);
}

// -------------------------------------------------------------
// PAGE A — ABOUT THE SCHOOL (/about)
// -------------------------------------------------------------
export function AboutPage() {
    usePageSEO(
        'About Us',
        'Learn about Richsteve Academy in Utonkon, Benue State. Discover our history, educational philosophy, mottos, and dedicated leadership.',
        '/about'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Our Story & Identity" title="Rooted in Community. Focused on Possibility.">
                    Richsteve Academy brings nursery, primary and comprehensive college education together in Utonkon, Ado L.G.A., Benue State.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="split public-page-split">
                    <article className="card public-content-card">
                        <h2>Our Educational Philosophy</h2>
                        <p>
                            Richsteve Academy was established to provide sound, disciplined, and transformative education.
                            Our purpose is to help every learner build dependable knowledge, develop moral character,
                            and approach their future with confidence.
                        </p>
                        <p>
                            Families and educators partner closely within a community that values curiosity, mutual respect,
                            and continuous personal growth. From foundational early learning to senior college preparation,
                            we nurture both academic excellence and human dignity.
                        </p>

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

                        <h2>Core School Values</h2>
                        <ul className="public-checklist">
                            <li><strong>Integrity:</strong> Upholding moral excellence, honesty, and accountability in and out of the classroom.</li>
                            <li><strong>Diligence:</strong> Cultivating disciplined study habits, perseverance, and a strong work ethic.</li>
                            <li><strong>Respect &amp; Community:</strong> Fostering mutual honor, kindness, and active civic responsibility.</li>
                            <li><strong>Intellectual Curiosity:</strong> Inspiring learners to ask meaningful questions and solve real-world problems.</li>
                        </ul>
                    </article>

                    <StickyPaperCard rotation={-1.5} pinColor="gold" as="aside" className="notice proprietor-card">
                        <h3>A welcome from the proprietor</h3>
                        <Photo name="proprietor.jpg" alt="Richsteve Academy proprietor" className="proprietor" />
                        <p>
                            “Welcome to Richsteve Academy. We are devoted to guiding every child toward discovering
                            their God-given talents and achieving their highest potential. Our doors are open to every family
                            seeking purposeful, high-standard education.”
                        </p>
                        <div className="actions">
                            <a className="button" href={href('/apply')}>Apply for Admission</a>
                            <a className="button secondary" href={href('/academics')}>Explore Academics</a>
                        </div>
                    </StickyPaperCard>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE B — QUALITY EDUCATION (/quality-education)
// -------------------------------------------------------------
export function QualityEducationPage() {
    usePageSEO(
        'Quality Education',
        'Discover the academic standards, curriculum, and learner-centered teaching approach at Richsteve Academy.',
        '/quality-education'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Academic Standards" title="Quality Education: Foundations for a Lifetime">
                    Building genuine mastery in literacy, numeracy, science, and critical thinking.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <h2>Our Educational Approach</h2>
                    <p>
                        At Richsteve Academy, quality education means teaching for true conceptual understanding rather than
                        fleeting rote memorization. We integrate practical engagement, structured textbooks, and clear
                        pedagogical benchmarks to ensure students build solid foundations at each level.
                    </p>

                    <div className="three-columns feature-grid">
                        <article className="card navy">
                            <h3>Strong Foundations</h3>
                            <p>Rigorous grounding in early reading, handwriting, mathematical problem-solving, and scientific inquiry.</p>
                        </article>
                        <article className="card">
                            <h3>Continuous Assessment</h3>
                            <p>Systematic continuous assessment (CA) tests, term examinations, and diagnostic feedback that track every student’s progress.</p>
                        </article>
                        <article className="card gold-accent">
                            <h3>Learning Support</h3>
                            <p>Individualized attention for pupils needing reinforcement, ensuring no student is left behind in core subjects.</p>
                        </article>
                    </div>

                    <h2>Academic Objectives</h2>
                    <p>
                        Whether preparing pupils for standard Common Entrance examinations or secondary learners for WAEC and NECO,
                        our curriculum emphasizes analytical clarity, articulate communication, and ethical leadership.
                    </p>

                    <div className="actions">
                        <a className="button" href={href('/apply')}>Apply Online</a>
                        <a className="button secondary" href={href('/academics')}>View All Academic Stages</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE C — EXPERIENCED TEACHERS (/experienced-teachers)
// -------------------------------------------------------------
export function ExperiencedTeachersPage() {
    usePageSEO(
        'Experienced Teachers',
        'Learn about our supportive and dedicated educators at Richsteve Academy who guide and mentor every learner.',
        '/experienced-teachers'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Teaching & Mentorship" title="Educators Dedicated to Every Child's Progress">
                    Supportive teachers who make space for questions, individual potential, and measured achievement.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <h2>Our Teaching Philosophy</h2>
                    <p>
                        A school is only as strong as the educators guiding its classrooms. At Richsteve Academy, our teachers
                        bring patience, subject competence, and genuine care to their daily instructional craft.
                    </p>

                    <div className="two-columns feature-grid">
                        <article className="card">
                            <h3>Student-Centered Engagement</h3>
                            <p>
                                Teachers create interactive classroom atmospheres where questions are welcomed, active discussion is
                                stimulated, and independent inquiry is encouraged.
                            </p>
                        </article>
                        <article className="card">
                            <h3>Continuous Professional Development</h3>
                            <p>
                                Our educators regularly participate in curriculum alignment workshops, pedagogical reviews, and
                                modern classroom management training.
                            </p>
                        </article>
                    </div>

                    <h2>Classroom Guidance and Mentorship</h2>
                    <p>
                        Beyond textbooks, our teachers serve as role models, cultivating habits of punctuality, mutual respect,
                        diligent homework completion, and positive peer collaboration.
                    </p>

                    <div className="actions">
                        <a className="button" href={href('/about')}>Read Our Story</a>
                        <a className="button secondary" href={href('/apply')}>Apply for Admission</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE D — SAFE ENVIRONMENT (/safe-environment)
// -------------------------------------------------------------
export function SafeEnvironmentPage() {
    usePageSEO(
        'Safe Environment',
        'Student welfare, campus discipline, and a caring community at Richsteve Academy.',
        '/safe-environment'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Student Welfare" title="A Safe, Orderly, and Welcoming Campus">
                    A disciplined setting where learners are protected, respected, and encouraged to thrive.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <h2>Prioritizing Child Safety &amp; Welfare</h2>
                    <p>
                        We believe that productive academic learning can only flourish in an environment of safety, dignity,
                        and emotional reassurance. Richsteve Academy maintains structured daily supervision and clear expectations.
                    </p>

                    <div className="three-columns feature-grid">
                        <article className="card">
                            <h3>Campus Supervision</h3>
                            <p>Orderly classroom routines, teacher duty schedules, and secure premises during learning and playtime hours.</p>
                        </article>
                        <article className="card navy">
                            <h3>Respect &amp; Anti-Bullying</h3>
                            <p>A zero-tolerance standard toward bullying, discrimination, or intimidation. Kindness and peer respect are actively taught.</p>
                        </article>
                        <article className="card">
                            <h3>Parent Communication</h3>
                            <p>Open and timely reporting to parents regarding attendance, health, and academic progress.</p>
                        </article>
                    </div>

                    <div className="actions">
                        <a className="button" href={href('/admissions')}>Admissions Information</a>
                        <a className="button secondary" href={href('/contact')}>Contact School Office</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE E — HOLISTIC DEVELOPMENT (/holistic-development)
// -------------------------------------------------------------
export function HolisticDevelopmentPage() {
    usePageSEO(
        'Holistic Development',
        'Character development, creativity, and extracurricular activities at Richsteve Academy.',
        '/holistic-development'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Character & Creativity" title="Holistic Development: Nurturing the Whole Person">
                    Cultivating character, creativity, and confidence alongside rigorous academic learning.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <h2>Beyond the Classroom</h2>
                    <p>
                        Education reaches far beyond textbooks. At Richsteve Academy, our mission encompasses the social,
                        physical, and moral growth of every student, preparing well-rounded individuals for modern society.
                    </p>

                    <div className="two-columns feature-grid">
                        <article className="card">
                            <h3>Moral Character &amp; Responsibility</h3>
                            <p>
                                Grounded in our school mottoes, we instill personal honesty, civic duty, leadership opportunities,
                                and communal responsibility.
                            </p>
                        </article>
                        <article className="card">
                            <h3>Sports &amp; Extracurriculars</h3>
                            <p>
                                Healthy physical education, sports competitions, debates, and cultural showcases that build teamwork,
                                public speaking, and self-esteem.
                            </p>
                        </article>
                    </div>

                    <div className="actions">
                        <a className="button" href={href('/apply')}>Apply Today</a>
                        <a className="button secondary" href={href('/gallery')}>View School Gallery</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE F — ACADEMICS OVERVIEW (/academics)
// -------------------------------------------------------------
export function AcademicsOverviewPage() {
    usePageSEO(
        'Academic Programmes',
        'Explore the academic stages at Richsteve Academy from Early Years Nursery to Senior Secondary College.',
        '/academics'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Curriculum & Learning Stages" title="A Considered Path Through Every Stage">
                    From early discovery in nursery through senior secondary college preparation, our curriculum builds continuous mastery.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="stagger" staggerDelay={80}>
                <div className="public-stages-grid">
                    <StickyPaperCard rotation={-1.5} pinColor="gold" className="card stage-card">
                        <span className="badge">Stage 01</span>
                        <h3>Early Years (Nursery)</h3>
                        <p>A gentle, play-based introduction to vocabulary, numbers, socialization, and creative discovery.</p>
                        <small>Motto: “Train Up a Child”</small>
                        <div className="stage-card-link">
                            <a className="button secondary" href={href('/academics/early-years')}>Learn More →</a>
                        </div>
                    </StickyPaperCard>

                    <StickyPaperCard rotation={1.2} pinColor="gold" className="card stage-card">
                        <span className="badge">Stage 02</span>
                        <h3>Primary School</h3>
                        <p>Primary 1 through 6: Developing confident readers, clear writers, and solid everyday mathematical skills.</p>
                        <small>Motto: “Train Up a Child”</small>
                        <div className="stage-card-link">
                            <a className="button secondary" href={href('/academics/primary')}>Learn More →</a>
                        </div>
                    </StickyPaperCard>

                    <StickyPaperCard rotation={-1.2} pinColor="navy" className="card navy stage-card">
                        <span className="badge">Stage 03</span>
                        <h3>Junior Secondary</h3>
                        <p>JSS 1 through 3: Broadening academic disciplines, foundational sciences, and critical reasoning.</p>
                        <small>Motto: “Enhancing Human Dignity”</small>
                        <div className="stage-card-link">
                            <a className="button secondary" href={href('/academics/junior-secondary')}>Learn More →</a>
                        </div>
                    </StickyPaperCard>

                    <StickyPaperCard rotation={1.5} pinColor="navy" className="card navy stage-card">
                        <span className="badge">Stage 04</span>
                        <h3>Senior Secondary</h3>
                        <p>SS 1 through 3: In-depth subject mastery, specialized academic tracks, and rigorous WAEC/NECO preparation.</p>
                        <small>Motto: “Enhancing Human Dignity”</small>
                        <div className="stage-card-link">
                            <a className="button secondary" href={href('/academics/senior-secondary')}>Learn More →</a>
                        </div>
                    </StickyPaperCard>
                </div>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card" style={{ marginTop: '40px' }}>
                    <h2>Admission Information</h2>
                    <p>
                        Richsteve Academy welcomes applications across all supported levels. Admissions for the current
                        academic session are managed through our secure online registration portal.
                    </p>
                    <div className="actions">
                        <a className="button" href={href('/apply')}>Apply Now</a>
                        <a className="button secondary" href={href('/admissions')}>Read Admissions Guidelines</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE G — EARLY YEARS (/academics/early-years)
// -------------------------------------------------------------
export function EarlyYearsPage() {
    usePageSEO(
        'Early Years (Nursery)',
        'Early childhood nursery education at Richsteve Academy: language, numbers, and discovery.',
        '/academics/early-years'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Academic Stage 01" title="Early Years Education (Nursery)">
                    A warm and nurturing introduction to foundational learning through play, language, and discovery.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <span className="badge">Motto: “Train Up a Child”</span>
                    <h2>Nurturing the First Steps</h2>
                    <p>
                        Our Early Years programme provides a safe, welcoming, and vibrant environment where children develop
                        early phonemic awareness, simple numeracy, motor coordination, and foundational social skills.
                    </p>

                    <h3>Learning Focus Areas:</h3>
                    <ul className="public-checklist">
                        <li><strong>Early Literacy &amp; Phonics:</strong> Recognizing letters, phonics sounds, storytelling, and vocabulary building.</li>
                        <li><strong>Foundational Numeracy:</strong> Counting, shape identification, sorting, and spatial awareness.</li>
                        <li><strong>Social &amp; Emotional Skills:</strong> Sharing, listening, cooperative play, and expressing feelings.</li>
                        <li><strong>Creative Expression:</strong> Drawing, coloring, music, and interactive movement.</li>
                    </ul>

                    <div className="actions">
                        <a className="button" href={href('/apply')}>Apply for Early Years</a>
                        <a className="button secondary" href={href('/academics')}>All Programmes</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE H — PRIMARY SCHOOL (/academics/primary)
// -------------------------------------------------------------
export function PrimaryPage() {
    usePageSEO(
        'Primary Education (Primary 1–6)',
        'Primary school curriculum, subjects, and learning approach at Richsteve Academy.',
        '/academics/primary'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Academic Stage 02" title="Primary School (Primary 1–6)">
                    Building confident readers, inquisitive thinkers, and strong everyday skills.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <span className="badge">Motto: “Train Up a Child”</span>
                    <h2>Primary Education Overview</h2>
                    <p>
                        Covering classes Primary 1 through Primary 6, our primary curriculum is designed to anchor essential
                        skills in language, mathematics, basic science, and cultural awareness.
                    </p>

                    <h3>Available Classes:</h3>
                    <p>Primary 1 · Primary 2 · Primary 3 · Primary 4 · Primary 5 · Primary 6</p>

                    <h3>Core Curriculum Areas:</h3>
                    <ul className="public-checklist">
                        <li><strong>English Studies:</strong> Reading comprehension, grammar, composition, spelling, and oral expression.</li>
                        <li><strong>Mathematics:</strong> Arithmetic, word problems, geometry, measurements, and practical problem solving.</li>
                        <li><strong>Basic Science &amp; Technology:</strong> Scientific observation, living things, simple machines, and computing.</li>
                        <li><strong>Social &amp; Civic Studies:</strong> Community values, national symbols, history, and personal hygiene.</li>
                    </ul>

                    <div className="actions">
                        <a className="button" href={href('/apply')}>Apply for Primary School</a>
                        <a className="button secondary" href={href('/academics')}>All Programmes</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE I — JUNIOR SECONDARY (/academics/junior-secondary)
// -------------------------------------------------------------
export function JuniorSecondaryPage() {
    usePageSEO(
        'Junior Secondary (JSS 1–3)',
        'Junior Secondary School education, subjects, and academic foundation at Richsteve Academy.',
        '/academics/junior-secondary'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Academic Stage 03" title="Junior Secondary School (JSS 1–3)">
                    Broadening subject disciplines, critical thinking, and preparing learners for higher studies.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <span className="badge">Motto: “Enhancing Human Dignity”</span>
                    <h2>Junior Secondary Education</h2>
                    <p>
                        The Junior Secondary level bridges primary fundamentals into distinct academic subjects. Students
                        develop disciplined study patterns, scientific reasoning, and analytical thinking.
                    </p>

                    <h3>Available Classes:</h3>
                    <p>JSS 1 · JSS 2 · JSS 3</p>

                    <h3>Curriculum Subjects:</h3>
                    <ul className="public-checklist">
                        <li><strong>Languages:</strong> English Language, Literature-in-English.</li>
                        <li><strong>Mathematical Sciences:</strong> General Mathematics.</li>
                        <li><strong>Sciences:</strong> Basic Science, Basic Technology, Agricultural Science, Computer Studies.</li>
                        <li><strong>Social Sciences:</strong> Social Studies, Civic Education, Christian Religious Studies.</li>
                        <li><strong>Vocational &amp; Creative:</strong> Business Studies, Cultural &amp; Creative Arts.</li>
                    </ul>

                    <div className="actions">
                        <a className="button" href={href('/apply')}>Apply for Junior Secondary</a>
                        <a className="button secondary" href={href('/academics')}>All Programmes</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE J — SENIOR SECONDARY (/academics/senior-secondary)
// -------------------------------------------------------------
export function SeniorSecondaryPage() {
    usePageSEO(
        'Senior Secondary (SS 1–3)',
        'Senior Secondary School education, academic tracks, and WAEC/NECO preparation at Richsteve Academy.',
        '/academics/senior-secondary'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Academic Stage 04" title="Senior Secondary School (SS 1–3)">
                    Advanced subject mastery, academic tracks, and comprehensive WAEC/NECO preparation.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <span className="badge">Motto: “Enhancing Human Dignity”</span>
                    <h2>Senior Secondary College</h2>
                    <p>
                        Our senior college programme provides focused academic instruction tailored toward external examinations
                        (WAEC / NECO / UTME) and subsequent tertiary education.
                    </p>

                    <h3>Available Classes:</h3>
                    <p>SS 1 · SS 2 · SS 3</p>

                    <h3>Academic Specializations:</h3>
                    <ul className="public-checklist">
                        <li><strong>Science Discipline:</strong> Physics, Chemistry, Biology, Further Mathematics, Agricultural Science.</li>
                        <li><strong>Arts &amp; Humanities:</strong> Government, Literature-in-English, History, Christian Religious Studies.</li>
                        <li><strong>Commercial Discipline:</strong> Financial Accounting, Commerce, Economics.</li>
                        <li><strong>Core Requisites:</strong> English Language, General Mathematics, Civic Education.</li>
                    </ul>

                    <div className="actions">
                        <a className="button" href={href('/apply')}>Apply for Senior Secondary</a>
                        <a className="button secondary" href={href('/academics')}>All Programmes</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE K — ADMISSIONS (/admissions)
// -------------------------------------------------------------
export function AdmissionsPage() {
    usePageSEO(
        'Admissions',
        'Official admissions requirements, application guidelines, and available classes at Richsteve Academy.',
        '/admissions'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Join Our Community" title="Admissions at Richsteve Academy">
                    We welcome applications from motivated learners into Nursery, Primary 1–6, JSS 1–3, and SS 1–3.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="card public-content-card">
                    <h2>Application Guidelines &amp; Requirements</h2>
                    <p>
                        Applying to Richsteve Academy is completed through our streamlined online registration system.
                        Please review the required details below before beginning your application.
                    </p>

                    <div className="three-columns feature-grid">
                        <article className="card">
                            <h3>01. Online Application</h3>
                            <p>Complete the student application with accurate biographical information, intended class, and guardian contact details.</p>
                        </article>
                        <article className="card navy">
                            <h3>02. Document Uploads</h3>
                            <p>Upload a clear passport photograph and previous academic result/transcript for transfer verification.</p>
                        </article>
                        <article className="card">
                            <h3>03. Office Review</h3>
                            <p>Our administrative office reviews submitted credentials. Upon approval, login credentials and admission confirmations are issued.</p>
                        </article>
                    </div>

                    <h2>Required Information</h2>
                    <ul className="public-checklist">
                        <li><strong>Student Full Name:</strong> Accurate official name as required on educational records.</li>
                        <li><strong>Intended Class:</strong> Selection of class level (Nursery, Primary 1–6, JSS 1–3, SS 1–3).</li>
                        <li><strong>Parent/Guardian Information:</strong> Full name, reachable phone number, email address, and relationship.</li>
                        <li><strong>Passport Photograph:</strong> Clear front-facing student photograph (JPEG/PNG).</li>
                        <li><strong>Previous Academic Record:</strong> Copy of the student’s most recent term report or transcript (PDF/JPEG/PNG).</li>
                    </ul>

                    <div className="notice" style={{ marginTop: '24px' }}>
                        <strong>Active Academic Session:</strong> {page.ActiveSession || 'Current Academic Session'} ·{' '}
                        {page.RegistrationOpen ? (
                            <span style={{ color: '#166534', fontWeight: 600 }}>Online Applications are Currently OPEN</span>
                        ) : (
                            <span style={{ color: '#8e1717', fontWeight: 600 }}>Applications are Temporarily Closed</span>
                        )}
                    </div>

                    <div className="actions" style={{ marginTop: '32px' }}>
                        <a className="button" href={href('/apply')}>→ Apply Now Online</a>
                        <a className="button secondary" href={href('/contact')}>Inquire With Admissions Office</a>
                    </div>
                </section>
            </ScrollReveal>
        </div>
    );
}

// -------------------------------------------------------------
// PAGE L — STUDENT APPLICATION (/apply)
// -------------------------------------------------------------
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

            {/* Registration Form Wrapper with all necessary classes for style and test compliance */}
            <div id="apply" className="particle-boundary-wrap apply-section register-page-wrap">
                <div className="apply-heading-wrapper">
                    <p className="eyebrow apply-eyebrow">Apply</p>
                </div>
                <Registration />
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

// -------------------------------------------------------------
// PAGE M — CONTACT (/contact)
// -------------------------------------------------------------
export function ContactPage() {
    usePageSEO(
        'Contact Us',
        'Get in touch with Richsteve Academy in Utonkon, Benue State. School address, telephone numbers, and email.',
        '/contact'
    );
    return (
        <div className="container public-page">
            <ScrollReveal animation="fade-up">
                <Title eyebrow="Get in Touch" title="Contact Richsteve Academy">
                    We welcome inquiries regarding admissions, student academics, and campus visits.
                </Title>
            </ScrollReveal>

            <ScrollReveal animation="fade-up">
                <section className="split public-page-split">
                    <article className="card public-content-card">
                        <h2>School Office Details</h2>
                        <p><strong>Richsteve Academy Nursery/Primary Comprehensive College</strong></p>
                        <p>Utonkon, Ado Local Government Area, Benue State, Nigeria.</p>

                        <div className="contact-info-list" style={{ marginTop: '24px' }}>
                            <div className="field">
                                <span>Official Telephone</span>
                                <a href="tel:+2348065599250" style={{ fontSize: '1.1rem', fontWeight: 600 }}>+234-806-559-9250</a>
                            </div>
                            <div className="field">
                                <span>Official Email</span>
                                <a href={`mailto:${contactEmail()}`} style={{ fontSize: '1.1rem', fontWeight: 600 }}>{contactEmail()}</a>
                            </div>
                            <div className="field">
                                <span>Office Hours</span>
                                <p style={{ margin: 0 }}>Monday – Friday: 8:00 AM – 3:30 PM</p>
                            </div>
                        </div>

                        <div className="actions" style={{ marginTop: '24px' }}>
                            <a className="button" href={href('/apply')}>Apply Online</a>
                            <a className="button secondary" href={href('/feedback')}>Send Feedback or Inquiry</a>
                        </div>
                    </article>

                    <StickyPaperCard rotation={1.5} pinColor="gold" className="card contact-location-card">
                        <h3>Campus Location</h3>
                        <p>Richsteve Academy is located in Utonkon, Ado L.G.A., Benue State.</p>
                        <a
                            className="button secondary"
                            href="https://maps.app.goo.gl/nqs42eWhcjiyyMsu9"
                            target="_blank"
                            rel="noopener noreferrer"
                        >
                            Open School Location in Google Maps ↗
                        </a>
                    </StickyPaperCard>
                </section>
            </ScrollReveal>
        </div>
    );
}

