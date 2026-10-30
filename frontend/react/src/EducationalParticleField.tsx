import { useEffect, useRef } from 'react';
import {
    EDUCATIONAL_SHAPES_MAP,
    VERIFIED_FORMATION_IDS,
    type ParticleTarget,
} from './EducationalShapeRegistry';

// Upright screen coordinates: -Y is top, +Y is bottom
export type Point = { x: number; y: number };

// Preserved for backwards compatibility with existing unit tests
export const SHAPE_GENERATORS: Record<string, () => Point[]> = {
    // 1. Open Book: Pages arch upward into negative Y, spine connects at bottom positive Y
    book: () => {
        const pts: Point[] = [];
        // Center spine
        for (let y = -25; y <= 45; y += 5) pts.push({ x: 0, y });
        // Left page curves and text lines
        for (let i = 0; i <= 14; i++) {
            const t = (i * Math.PI) / 14;
            const x = -Math.sin(t) * 68;
            pts.push({ x, y: -35 + Math.cos(t) * 12 });
            pts.push({ x, y: 5 + Math.cos(t) * 10 });
            pts.push({ x, y: 45 + Math.cos(t) * 12 });
        }
        // Right page curves and text lines
        for (let i = 0; i <= 14; i++) {
            const t = (i * Math.PI) / 14;
            const x = Math.sin(t) * 68;
            pts.push({ x, y: -35 + Math.cos(t) * 12 });
            pts.push({ x, y: 5 + Math.cos(t) * 10 });
            pts.push({ x, y: 45 + Math.cos(t) * 12 });
        }
        return pts;
    },

    // 2. Pencil: Pointed sharpened lead tip at top (y = -72), shaft down to metal ferrule & eraser (y = +70)
    pencil: () => {
        const pts: Point[] = [];
        // Sharp point tip
        pts.push({ x: 0, y: -72 });
        for (let step = 1; step <= 5; step++) {
            const r = step / 5;
            pts.push({ x: -15 * r, y: -72 + 25 * r });
            pts.push({ x: 15 * r, y: -72 + 25 * r });
            pts.push({ x: 0, y: -72 + 25 * r });
        }
        // Wood bevel line
        for (let x = -15; x <= 15; x += 5) pts.push({ x, y: -47 });
        // Hexagonal shaft facets
        for (let y = -45; y <= 45; y += 6) {
            pts.push({ x: -15, y });
            pts.push({ x: -5, y });
            pts.push({ x: 5, y });
            pts.push({ x: 15, y });
        }
        // Ferrule collar bands
        for (let x = -15; x <= 15; x += 4) {
            pts.push({ x, y: 45 });
            pts.push({ x, y: 54 });
        }
        // Rounded eraser cap
        for (let i = 0; i <= 8; i++) {
            const a = (i * Math.PI) / 8;
            pts.push({ x: -14 * Math.cos(a), y: 54 + Math.sin(a) * 16 });
        }
        return pts;
    },

    // 3. Pen: Pointed metallic fountain nib at top (y = -72), grip, barrel, side clip, end cap (y = +66)
    pen: () => {
        const pts: Point[] = [];
        // Fountain nib tip & ink slit
        pts.push({ x: 0, y: -72 });
        for (let step = 1; step <= 5; step++) {
            const r = step / 5;
            pts.push({ x: -12 * r, y: -72 + 26 * r });
            pts.push({ x: 12 * r, y: -72 + 26 * r });
            pts.push({ x: 0, y: -72 + 26 * r });
        }
        // Breather hole & collar
        for (let i = 0; i < 8; i++) {
            const a = (i * Math.PI) / 4;
            pts.push({ x: Math.cos(a) * 3, y: -56 + Math.sin(a) * 3 });
        }
        for (let x = -12; x <= 12; x += 4) pts.push({ x, y: -46 });
        // Grip section
        for (let y = -44; y <= -18; y += 5) {
            pts.push({ x: -10, y });
            pts.push({ x: 10, y });
        }
        for (let x = -10; x <= 10; x += 4) pts.push({ x, y: -18 });
        // Cylindrical barrel
        for (let y = -18; y <= 58; y += 6) {
            pts.push({ x: -11, y });
            pts.push({ x: 0, y });
            pts.push({ x: 11, y });
        }
        // Pocket clip on right
        for (let y = -16; y <= 26; y += 5) pts.push({ x: 16, y });
        pts.push({ x: 14, y: 28 });
        // End cap
        for (let x = -10; x <= 10; x += 4) pts.push({ x, y: 58 });
        for (let i = 0; i <= 6; i++) {
            const a = (i * Math.PI) / 6;
            pts.push({ x: Math.cos(a) * 9, y: 58 + Math.sin(a) * 8 });
        }
        return pts;
    },

    // 4. Graduation Cap: Diamond mortarboard at top (-50 to 6), skull cap underneath, button & tassel down (+63)
    gradCap: () => {
        const pts: Point[] = [];
        const corners = [
            { x: 0, y: -50 },
            { x: 72, y: -22 },
            { x: 0, y: 6 },
            { x: -72, y: -22 },
        ];
        // Diamond perimeter
        for (let i = 0; i < 4; i++) {
            const p1 = corners[i];
            const p2 = corners[(i + 1) % 4];
            for (let step = 0; step < 9; step++) {
                const r = step / 9;
                pts.push({
                    x: p1.x + (p2.x - p1.x) * r,
                    y: p1.y + (p2.y - p1.y) * r,
                });
            }
        }
        // Center button
        for (let i = 0; i < 6; i++) {
            const a = (i * Math.PI) / 3;
            pts.push({ x: Math.cos(a) * 3, y: -22 + Math.sin(a) * 3 });
        }
        // Skull cap arch beneath
        for (let step = 0; step <= 14; step++) {
            const r = step / 14;
            const x = -36 + 72 * r;
            pts.push({ x, y: -6 + Math.sin(r * Math.PI) * 28 });
        }
        // Tassel ribbon dropping to right
        const tasselJoints = [
            { x: 0, y: -22 },
            { x: 28, y: -16 },
            { x: 48, y: 2 },
            { x: 58, y: 24 },
            { x: 62, y: 44 },
            { x: 62, y: 54 },
        ];
        for (let i = 0; i < tasselJoints.length - 1; i++) {
            const j1 = tasselJoints[i];
            const j2 = tasselJoints[i + 1];
            for (let step = 0; step < 4; step++) {
                const r = step / 4;
                pts.push({
                    x: j1.x + (j2.x - j1.x) * r,
                    y: j1.y + (j2.y - j1.y) * r,
                });
            }
        }
        // Tassel fringe brush
        for (let x = 56; x <= 68; x += 3) {
            pts.push({ x, y: 58 });
            pts.push({ x, y: 66 });
        }
        return pts;
    },

    // 5. Alphabet Letter 'A': Peak at top (-60), legs downward (+60), horizontal crossbar
    letterA: () => {
        const pts: Point[] = [];
        for (let i = 0; i <= 14; i++) {
            const r = i / 14;
            pts.push({ x: 0 - 32 * r, y: -60 + 120 * r });
            pts.push({ x: 0 + 32 * r, y: -60 + 120 * r });
        }
        for (let x = -20; x <= 20; x += 5) {
            pts.push({ x, y: 15 });
        }
        return pts;
    },

    // 6. Alphabet Letter 'R': Vertical stem, top loop, diagonal leg downward
    letterR: () => {
        const pts: Point[] = [];
        for (let y = -60; y <= 60; y += 6) pts.push({ x: -25, y });
        for (let i = 0; i <= 10; i++) {
            const a = -Math.PI / 2 + (i * Math.PI) / 10;
            pts.push({
                x: -25 + Math.cos(a) * 44,
                y: -24 + Math.sin(a) * 28,
            });
        }
        for (let i = 0; i <= 10; i++) {
            const r = i / 10;
            pts.push({ x: -5 + 40 * r, y: 4 + 56 * r });
        }
        return pts;
    },

    // 7. Alphabet Letters ('A' and 'R' together)
    letters: () => {
        const pts: Point[] = [];
        for (let i = 0; i <= 13; i++) {
            const r = i / 13;
            pts.push({ x: -37 - 24 * r, y: -60 + 120 * r });
            pts.push({ x: -37 + 24 * r, y: -60 + 120 * r });
        }
        for (let x = -50; x <= -23; x += 4) pts.push({ x, y: 10 });
        for (let y = -60; y <= 60; y += 7) pts.push({ x: 18, y });
        for (let i = 0; i <= 8; i++) {
            const a = -Math.PI / 2 + (i * Math.PI) / 8;
            pts.push({
                x: 18 + Math.cos(a) * 34,
                y: -26 + Math.sin(a) * 26,
            });
        }
        for (let i = 0; i <= 9; i++) {
            const r = i / 9;
            pts.push({ x: 26 + 32 * r, y: 0 + 60 * r });
        }
        return pts;
    },

    // 8. Number 7
    numberSeven: () => {
        const pts: Point[] = [];
        for (let x = -35; x <= 35; x += 6) pts.push({ x, y: -60 });
        for (let i = 0; i <= 16; i++) {
            const r = i / 16;
            pts.push({ x: 35 - 55 * r, y: -60 + 120 * r });
        }
        for (let x = -10; x <= 18; x += 5) pts.push({ x, y: 5 });
        return pts;
    },

    // 9. Numbers ('1' and '7' together)
    numbers: () => {
        const pts: Point[] = [];
        for (let i = 0; i <= 5; i++) {
            const r = i / 5;
            pts.push({ x: -52 + 16 * r, y: -44 - 16 * r });
        }
        for (let y = -60; y <= 60; y += 7) pts.push({ x: -36, y });
        for (let x = -56; x <= -16; x += 5) pts.push({ x, y: 60 });
        for (let x = 14; x <= 64; x += 4) pts.push({ x, y: -60 });
        for (let i = 0; i <= 14; i++) {
            const r = i / 14;
            pts.push({ x: 62 - 42 * r, y: -60 + 120 * r });
        }
        for (let x = 25; x <= 48; x += 4) pts.push({ x, y: 5 });
        return pts;
    },

    // 10. School Bell: Top suspension handle (-67), flared dome, wide rim, clapper ball (+59)
    schoolBell: () => {
        const pts: Point[] = [];
        // Suspension ring at top
        for (let i = 0; i < 12; i++) {
            const a = (i * 2 * Math.PI) / 12;
            pts.push({ x: Math.cos(a) * 9, y: -58 + Math.sin(a) * 9 });
        }
        // Top dome collar
        for (let x = -12; x <= 12; x += 4) pts.push({ x, y: -46 });
        // Flared bell flanks
        for (let step = 0; step <= 13; step++) {
            const t = step / 13;
            const y = -46 + 76 * t;
            const flare = Math.pow(t, 2.2) * 44 + 14;
            pts.push({ x: -flare, y });
            pts.push({ x: flare, y });
            if (step % 2 === 0) pts.push({ x: 0, y });
        }
        // Wide curved rim lip
        for (let i = 0; i <= 10; i++) {
            const a = (i * Math.PI) / 10;
            pts.push({ x: -58 * Math.cos(a), y: 30 + Math.sin(a) * 10 });
        }
        // Hanging clapper stem and ball
        for (let y = 30; y <= 52; y += 4) pts.push({ x: 0, y });
        for (let i = 0; i < 8; i++) {
            const a = (i * 2 * Math.PI) / 8;
            pts.push({ x: Math.cos(a) * 7, y: 52 + Math.sin(a) * 7 });
        }
        // Acoustic resonance arcs
        for (let t = -20; t <= 20; t += 8) {
            pts.push({ x: -72 - (1 - Math.pow(t / 20, 2)) * 8, y: 15 + t });
            pts.push({ x: 72 + (1 - Math.pow(t / 20, 2)) * 8, y: 15 + t });
        }
        return pts;
    },

    // 11. Notebook: Spiral wire binding rings on left, crisp rectangle, top fold, ruled lines
    notebook: () => {
        const pts: Point[] = [];
        for (let y = -52; y <= 52; y += 13) {
            for (let i = 0; i < 8; i++) {
                const a = (i * 2 * Math.PI) / 8;
                pts.push({ x: -56 + Math.cos(a) * 6, y: y + Math.sin(a) * 6 });
            }
        }
        for (let y = -62; y <= 62; y += 7) {
            pts.push({ x: -50, y });
            pts.push({ x: 54, y });
        }
        for (let x = -50; x <= 54; x += 6) {
            pts.push({ x, y: -62 });
            pts.push({ x, y: 62 });
        }
        for (let step = 0; step <= 4; step++) {
            const r = step / 4;
            pts.push({ x: 54 - 16 * r, y: -62 + 16 * r });
        }
        const lineY = [-38, -19, 0, 19, 38];
        for (const ly of lineY) {
            for (let x = -40; x <= 46; x += 7) pts.push({ x, y: ly });
        }
        return pts;
    },

    // 12. Math Symbol Pi
    symbolPi: () => {
        const pts: Point[] = [];
        for (let x = -36; x <= 36; x += 6) pts.push({ x, y: -38 });
        for (let y = -38; y <= 38; y += 7) pts.push({ x: -18, y });
        pts.push({ x: -24, y: 40 });
        for (let y = -38; y <= 38; y += 7) pts.push({ x: 18, y });
        pts.push({ x: 24, y: 40 });
        return pts;
    },

    // 13. Math Symbol Sigma (Summation)
    symbolSigma: () => {
        const pts: Point[] = [];
        for (let x = -30; x <= 30; x += 7) pts.push({ x, y: -45 });
        for (let i = 0; i <= 8; i++) {
            const r = i / 8;
            pts.push({ x: 28 - 28 * r, y: -45 + 45 * r });
            pts.push({ x: 0 + 28 * r, y: 0 + 45 * r });
        }
        for (let x = -30; x <= 30; x += 7) pts.push({ x, y: 45 });
        return pts;
    },
};

interface Particle {
    x: number;
    y: number;
    baseX: number;
    baseY: number;
    vx: number;
    vy: number;
    radius: number;
    color: string;
    alpha: number;
    phase: number;
    sparkleSpeed: number;
    sparklePhase: number;
    // Stable target assignment
    assignedIndex: number;
    targetX: number;
    targetY: number;
    targetColor: string;
    importance: number;
    drawOrder: number;
}

export function EducationalParticleField({
    density = 1500,
    className = '',
    fullPage = false,
}: {
    density?: number;
    className?: string;
    fullPage?: boolean;
}) {
    const canvasRef = useRef<HTMLCanvasElement>(null);
    const containerRef = useRef<HTMLDivElement>(null);

    // Pointer tracking state
    const mousePos = useRef<{ x: number; y: number; active: boolean }>({
        x: -2000,
        y: -2000,
        active: false,
    });
    const ringPos = useRef<{ x: number; y: number }>({ x: 0, y: 0 });
    const currentShapeIndex = useRef<number>(0);
    const isVisible = useRef<boolean>(true);

    useEffect(() => {
        const canvas = canvasRef.current;
        if (!canvas) return;

        const ctx = canvas.getContext('2d');
        if (!ctx) return;

        let animationFrameId: number;

        // Viewport density
        const getDensityForViewport = (w: number) => {
            if (w <= 640) return Math.min(density, 450);
            if (w <= 1024) return Math.min(density, 900);
            return density;
        };

        const getShapeScaleForViewport = (w: number) => {
            if (w <= 640) return 0.58; // 70px–100px mobile target
            if (w <= 1024) return 0.80; // 100px–135px tablet target
            return 1.05; // 135px–175px desktop target
        };

        let width = fullPage
            ? window.innerWidth
            : canvas.parentElement?.clientWidth || window.innerWidth;
        let height = fullPage
            ? window.innerHeight
            : canvas.parentElement?.clientHeight || window.innerHeight;

        let particleCount = getDensityForViewport(width);
        let shapeScale = getShapeScaleForViewport(width);

        const dpr = Math.min(window.devicePixelRatio || 1, 2);
        canvas.width = Math.floor(width * dpr);
        canvas.height = Math.floor(height * dpr);
        ctx.scale(dpr, dpr);

        const handleResize = () => {
            if (!canvas) return;
            width = fullPage
                ? window.innerWidth
                : canvas.parentElement?.clientWidth || window.innerWidth;
            height = fullPage
                ? window.innerHeight
                : canvas.parentElement?.clientHeight || window.innerHeight;

            particleCount = getDensityForViewport(width);
            shapeScale = getShapeScaleForViewport(width);

            canvas.width = Math.floor(width * dpr);
            canvas.height = Math.floor(height * dpr);
            ctx.scale(dpr, dpr);
        };

        window.addEventListener('resize', handleResize);

        // RCCU Brand Color Palette
        const palette = [
            '#002045', // Navy
            '#FED65B', // Academic Gold
            '#FFFFFF', // White
            '#93C5FD', // Soft Sky Blue
            '#1E3A8A', // Deep Blue Accent
        ];

        // Initialize crystal particles
        const particles: Particle[] = [];
        for (let i = 0; i < particleCount; i++) {
            const bx = Math.random() * width;
            const by = Math.random() * height;
            particles.push({
                x: bx,
                y: by,
                baseX: bx,
                baseY: by,
                vx: 0,
                vy: 0,
                radius: Math.random() * 0.95 + 1.25, // 1.2px–2.2px faceted crystals
                color: palette[i % palette.length],
                alpha: Math.random() * 0.35 + 0.30,
                phase: Math.random() * Math.PI * 2,
                sparkleSpeed: Math.random() * 0.004 + 0.002,
                sparklePhase: Math.random() * Math.PI * 2,
                assignedIndex: -1,
                targetX: 0,
                targetY: 0,
                targetColor: '',
                importance: 1,
                drawOrder: 1,
            });
        }

        // Check prefers-reduced-motion
        const prefersReducedMotion =
            typeof window !== 'undefined' &&
            window.matchMedia('(prefers-reduced-motion: reduce)').matches;

        // If reduced motion is requested, render static crystal constellation
        if (prefersReducedMotion) {
            ctx.clearRect(0, 0, width, height);
            for (let i = 0; i < particles.length; i++) {
                const p = particles[i];
                ctx.save();
                ctx.translate(p.baseX, p.baseY);
                ctx.beginPath();
                const r = p.radius;
                ctx.moveTo(0, -r);
                ctx.lineTo(r * 0.75, 0);
                ctx.lineTo(0, r);
                ctx.lineTo(-r * 0.75, 0);
                ctx.closePath();
                ctx.fillStyle = p.color;
                ctx.globalAlpha = p.alpha;
                ctx.fill();
                ctx.restore();
            }
            return () => {
                window.removeEventListener('resize', handleResize);
            };
        }

        let time = 0;
        let lastShapeCycleTime = Date.now();
        let lastAssignedShapeId = '';
        let wasMouseActive = false;

        // Animation Loop
        const render = () => {
            if (!isVisible.current) {
                animationFrameId = requestAnimationFrame(render);
                return;
            }

            time += 16;
            ctx.clearRect(0, 0, width, height);

            const mx = mousePos.current.x;
            const my = mousePos.current.y;
            const mouseActive = mousePos.current.active;

            if (mouseActive) {
                ringPos.current.x += (mx - ringPos.current.x) * 0.035;
                ringPos.current.y += (my - ringPos.current.y) * 0.035;
            } else {
                ringPos.current.x += (width / 2 - ringPos.current.x) * 0.02;
                ringPos.current.y += (height / 2 - ringPos.current.y) * 0.02;
            }

            // Cycle through verified educational shapes every 4.0 seconds while hovering
            if (mouseActive && Date.now() - lastShapeCycleTime > 4000) {
                currentShapeIndex.current =
                    (currentShapeIndex.current + 1) % VERIFIED_FORMATION_IDS.length;
                lastShapeCycleTime = Date.now();
            }

            const activeShapeId = VERIFIED_FORMATION_IDS[currentShapeIndex.current] || 'open-book';
            const activeShape = EDUCATIONAL_SHAPES_MAP[activeShapeId];
            const rawTargets: ParticleTarget[] = activeShape
                ? activeShape.particleTargets
                : EDUCATIONAL_SHAPES_MAP['open-book']?.particleTargets || [];

            // Scale shape targets to target dimensions
            const scaledTargets = rawTargets.map(pt => ({
                x: pt.x * shapeScale,
                y: pt.y * shapeScale,
                color: pt.color,
                importance: pt.importance || 1,
            }));

            // Sort target points strictly top-to-bottom so assignment is spatially stable and never flips
            const sortedTargets = [...scaledTargets].sort((a, b) => a.y - b.y || a.x - b.x);
            const sortedShapePoints = sortedTargets;

            // Radius around cursor where nearby crystals coalesce
            const influenceRadius = width <= 640 ? 115 : width <= 1024 ? 145 : 185;

            // Calculate candidate particles when shape changes or hover begins
            const candidateIndices: number[] = [];
            const needsReassignment =
                mouseActive &&
                (!wasMouseActive || lastAssignedShapeId !== activeShapeId);

            if (needsReassignment) {
                lastAssignedShapeId = activeShapeId;
                wasMouseActive = true;
                lastShapeCycleTime = Date.now();

                // Find candidate particles nearest to cursor
                for (let i = 0; i < particles.length; i++) {
                    const d = Math.hypot(particles[i].x - mx, particles[i].y - my);
                    if (d < influenceRadius * 1.5) {
                        candidateIndices.push(i);
                    }
                }

                // If not enough candidate particles, gather closest particles
                if (candidateIndices.length < sortedShapePoints.length) {
                    const allIndices = particles.map((_, idx) => idx);
                    allIndices.sort((a, b) => {
                        const da = Math.hypot(particles[a].x - mx, particles[a].y - my);
                        const db = Math.hypot(particles[b].x - mx, particles[b].y - my);
                        return da - db;
                    });
                    candidateIndices.length = 0;
                    candidateIndices.push(
                        ...allIndices.slice(
                            0,
                            Math.min(particles.length, sortedShapePoints.length + 40)
                        )
                    );
                }

                // Sort candidates by vertical position at assignment moment to eliminate criss-crossing
                candidateIndices.sort(
                    (a, b) => (particles[a].y - my) - (particles[b].y - my)
                );

                // Reset existing assignments
                for (let i = 0; i < particles.length; i++) {
                    particles[i].assignedIndex = -1;
                }

                // Lock stable target assignments
                const assignCount = Math.min(candidateIndices.length, sortedShapePoints.length);
                for (let k = 0; k < assignCount; k++) {
                    const pIdx = candidateIndices[k];
                    const targetPt = sortedShapePoints[k];
                    particles[pIdx].assignedIndex = k;
                    particles[pIdx].targetX = targetPt.x;
                    particles[pIdx].targetY = targetPt.y;
                    particles[pIdx].targetColor = targetPt.color;
                    particles[pIdx].importance = targetPt.importance || 1;
                    particles[pIdx].drawOrder = k / assignCount;
                }
            } else if (!mouseActive && wasMouseActive) {
                wasMouseActive = false;
                lastAssignedShapeId = '';
                for (let i = 0; i < particles.length; i++) {
                    particles[i].assignedIndex = -1;
                }
            }

            // Create target assignment map for particles (preserved for compatibility & tracking)
            const assignedTarget = new Map<
                number,
                { tx: number; ty: number; color?: string; importance?: number; order?: number }
            >();

            // Progressive drawing lifecycle (0ms-750ms: drawing stroke; 750ms-3300ms: stable hold; 3300ms-4000ms: dissolve)
            const elapsed = Date.now() - lastShapeCycleTime;
            const drawProgress = mouseActive
                ? Math.min(1.0, elapsed / 750)
                : 0;
            const isDissolving = mouseActive && elapsed > 3300;
            const dissolveFactor = isDissolving ? (elapsed - 3300) / 700 : 0;

            if (mouseActive) {
                for (let i = 0; i < particles.length; i++) {
                    const p = particles[i];
                    if (p.assignedIndex >= 0) {
                        // Gentle living breathing oscillation (subtle 0.8px tremor, rock-stable silhouette)
                        const breathX = Math.sin(time * 0.0025 + p.phase) * 0.8;
                        const breathY = Math.cos(time * 0.0025 + p.phase) * 0.8;
                        const scatterX = isDissolving
                            ? Math.cos(p.phase) * dissolveFactor * 35
                            : 0;
                        const scatterY = isDissolving
                            ? Math.sin(p.phase) * dissolveFactor * 35
                            : 0;

                        assignedTarget.set(i, {
                            tx: mx + p.targetX + breathX + scatterX,
                            ty: my + p.targetY + breathY + scatterY,
                            color: p.targetColor,
                            importance: p.importance,
                            order: p.drawOrder,
                        });
                    }
                }
            }

            // Update and render each miniature crystal
            for (let i = 0; i < particles.length; i++) {
                const p = particles[i];

                // Phase A / Ambient Sinusoidal Wave Motion
                const waveX =
                    p.baseX +
                    Math.sin(time * 0.0011 + p.phase) * 28 +
                    Math.cos(time * 0.0006 + p.baseY * 0.01) * 14;
                const waveY =
                    p.baseY +
                    Math.cos(time * 0.0009 + p.phase) * 20 +
                    Math.sin(time * 0.0007 + p.baseX * 0.01) * 12;

                // Gravitational wave ring displacement matching sample video
                const dx = waveX - (mouseActive ? ringPos.current.x : width / 2);
                const dy = waveY - (mouseActive ? ringPos.current.y : height / 2);
                const dist = Math.hypot(dx, dy);
                const ringRadius = 150 + Math.sin(time * 0.002) * 25;
                const ringWidth = 48;
                let disp = 0;
                if (Math.abs(dist - ringRadius) < ringWidth) {
                    disp = Math.sin(((dist - ringRadius + ringWidth) / (ringWidth * 2)) * Math.PI) * 24;
                }
                const ringAngle = Math.atan2(dy, dx);
                let targetX = waveX + Math.cos(ringAngle) * disp;
                let targetY = waveY + Math.sin(ringAngle) * disp;

                const assigned = assignedTarget.get(i);
                // Active drawing sweep: activate particles as drawing progress sweeps forward
                const isDrawn = assigned && drawProgress >= (assigned.order || 0);

                if (isDrawn && assigned) {
                    targetX = assigned.tx;
                    targetY = assigned.ty;
                }

                // Spring easing physics (Smooth 500ms attraction, 700ms formation, stable hold)
                const spring = isDrawn ? 0.082 : 0.055;
                const friction = isDrawn ? 0.82 : 0.86;

                p.vx = (p.vx + (targetX - p.x) * spring) * friction;
                p.vy = (p.vy + (targetY - p.y) * spring) * friction;

                p.x += p.vx;
                p.y += p.vy;

                // Individual sparkle & brightness modulation
                const sparkle = Math.sin(time * p.sparkleSpeed + p.sparklePhase);
                const brightness = isDrawn
                    ? 0.94 + sparkle * 0.06
                    : 0.35 + Math.max(0, sparkle) * 0.25;

                const particleColor =
                    isDrawn && assigned && assigned.color ? assigned.color : p.color;

                // Render sleek directional rounded capsule aligned with velocity & flow heading (matching sample video)
                ctx.save();
                ctx.translate(p.x, p.y);
                const heading = Math.atan2(p.vy, p.vx);
                ctx.rotate(heading);
                ctx.beginPath();
                const speed = Math.hypot(p.vx, p.vy);
                const r = isDrawn
                    ? p.radius * (assigned?.importance === 2 ? 1.35 : 1.15)
                    : p.radius;
                const length = Math.max(r * 2.2, Math.min(r * 4.4, speed * 2.4 + r * 2.2));
                const capsuleWidth = r * 0.95;

                if (typeof ctx.roundRect === 'function') {
                    ctx.roundRect(-length / 2, -capsuleWidth / 2, length, capsuleWidth, capsuleWidth / 2);
                } else {
                    ctx.rect(-length / 2, -capsuleWidth / 2, length, capsuleWidth);
                }

                ctx.fillStyle = particleColor;
                ctx.globalAlpha = Math.min(1.0, brightness);

                // Dual-contrast shadow:
                // Light particles get subtle dark shadow for contrast on white cards
                // Dark particles get golden glow for contrast on navy intros
                if (
                    particleColor === '#FED65B' ||
                    particleColor === '#FFFFFF' ||
                    particleColor === '#FDE68A' ||
                    particleColor === '#38BDF8' ||
                    particleColor === '#93C5FD'
                ) {
                    ctx.shadowColor = isDrawn
                        ? 'rgba(0, 32, 69, 0.45)'
                        : 'rgba(254, 214, 91, 0.45)';
                    ctx.shadowBlur = isDrawn ? 3.8 : 2.8;
                } else {
                    ctx.shadowColor = 'rgba(254, 214, 91, 0.6)';
                    ctx.shadowBlur = 3.2;
                }

                ctx.fill();

                // Subtle central glint on directional capsules
                if (isDrawn || sparkle > 0.65) {
                    ctx.fillStyle = '#ffffff';
                    ctx.globalAlpha = isDrawn ? 0.75 : 0.35 * Math.max(0, sparkle);
                    ctx.beginPath();
                    ctx.arc(0, 0, Math.max(0.6, r * 0.35), 0, Math.PI * 2);
                    ctx.fill();
                }

                ctx.restore();
            }

            // Draw architectural vector contour lines along sequential authored shape points up to drawProgress
            if (mouseActive && drawProgress > 0) {
                const maxDrawnPoints = Math.floor(scaledTargets.length * drawProgress);
                ctx.save();
                ctx.lineWidth = 1.25 * shapeScale;
                ctx.lineCap = 'round';
                ctx.lineJoin = 'round';

                for (let i = 0; i < maxDrawnPoints - 1; i++) {
                    const pt1 = scaledTargets[i];
                    const pt2 = scaledTargets[i + 1];
                    const dist = Math.hypot(pt1.x - pt2.x, pt1.y - pt2.y);
                    // Only connect points along the same continuous authored stroke segment
                    if (dist < 18 * shapeScale) {
                        ctx.beginPath();
                        ctx.strokeStyle = pt1.color || '#FED65B';
                        ctx.shadowColor = pt1.color || '#FED65B';
                        ctx.shadowBlur = 3.0;
                        ctx.globalAlpha = 0.45 * (1 - dissolveFactor);
                        ctx.moveTo(mx + pt1.x, my + pt1.y);
                        ctx.lineTo(mx + pt2.x, my + pt2.y);
                        ctx.stroke();
                    }
                }

                // Bright leading stylus / spark particle that traces the drawing path
                if (drawProgress < 1.0 && maxDrawnPoints < scaledTargets.length) {
                    const lead = scaledTargets[maxDrawnPoints];
                    ctx.beginPath();
                    ctx.fillStyle = '#FFFFFF';
                    ctx.shadowColor = '#FED65B';
                    ctx.shadowBlur = 8.0;
                    ctx.globalAlpha = 0.95;
                    ctx.arc(mx + lead.x, my + lead.y, 3.2 * shapeScale, 0, Math.PI * 2);
                    ctx.fill();
                }

                ctx.restore();
            }

            animationFrameId = requestAnimationFrame(render);
        };

        render();

        // Passive Window Pointer Tracking (Never blocks form clicks, inputs, or selections)
        const handleWindowPointerMove = (e: PointerEvent) => {
            if (!containerRef.current || !isVisible.current) return;
            const rect = containerRef.current.getBoundingClientRect();

            if (fullPage) {
                mousePos.current.x = e.clientX;
                mousePos.current.y = e.clientY;
                mousePos.current.active = true;
                return;
            }

            if (
                e.clientX >= rect.left - 40 &&
                e.clientX <= rect.right + 40 &&
                e.clientY >= rect.top - 40 &&
                e.clientY <= rect.bottom + 40
            ) {
                mousePos.current.x = e.clientX - rect.left;
                mousePos.current.y = e.clientY - rect.top;
                mousePos.current.active = true;
            } else {
                mousePos.current.active = false;
            }
        };

        const handleWindowPointerLeave = () => {
            mousePos.current.active = false;
        };

        // Advance immediately to next educational shape on click/tap
        const handleWindowPointerDown = () => {
            if (mousePos.current.active) {
                currentShapeIndex.current =
                    (currentShapeIndex.current + 1) % VERIFIED_FORMATION_IDS.length;
                lastAssignedShapeId = '';
                lastShapeCycleTime = Date.now();
            }
        };

        window.addEventListener('pointermove', handleWindowPointerMove, { passive: true });
        window.addEventListener('pointerleave', handleWindowPointerLeave, { passive: true });
        window.addEventListener('pointerdown', handleWindowPointerDown, { passive: true });

        // Pause animation when offscreen
        const observer = new IntersectionObserver(
            ([entry]) => {
                isVisible.current = entry.isIntersecting;
            },
            { threshold: 0.05 }
        );

        if (containerRef.current) {
            observer.observe(containerRef.current);
        }

        return () => {
            window.removeEventListener('resize', handleResize);
            window.removeEventListener('pointermove', handleWindowPointerMove);
            window.removeEventListener('pointerleave', handleWindowPointerLeave);
            window.removeEventListener('pointerdown', handleWindowPointerDown);
            cancelAnimationFrame(animationFrameId);
            observer.disconnect();
        };
    }, [density, fullPage]);

    return (
        <div
            ref={containerRef}
            className={`educational-particle-field ${fullPage ? 'full-page' : ''} ${className}`}
            aria-hidden="true"
        >
            <canvas ref={canvasRef} className="particle-canvas" />
        </div>
    );
}
