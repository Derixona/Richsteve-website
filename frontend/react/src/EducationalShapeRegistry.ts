/**
 * Educational Shape Registry for Richsteve Academy (RCCU)
 * Master Educational Dictionary + Reference-Derived Visual Formations
 * Source: design/Vibrant Education Icon Collection.png
 */

export interface ParticleTarget {
    x: number;
    y: number;
    color: string;
    importance?: number;
}

export type PreferredAnimation =
    | 'float'
    | 'wave'
    | 'assemble'
    | 'sparkle'
    | 'rotate'
    | 'draw'
    | 'pulse';

export type ExtractionStatus = 'verified' | 'needs_review' | 'reference_not_found';

export interface EducationalShape {
    id: string;
    name: string;
    category: string;
    dictionaryNumber: number;

    sourceImage: string;
    sourceBoundingBox?: {
        x: number;
        y: number;
        width: number;
        height: number;
    };

    extractedAssetPath?: string;
    maskPath?: string;
    svgPath?: string;

    defaultWidth: number;
    defaultHeight: number;
    aspectRatio: number;

    orientation: string;

    particleTargets: ParticleTarget[];

    preferredAnimation: PreferredAnimation;
    extractionStatus: ExtractionStatus;
}

export const EDUCATIONAL_SHAPES: EducationalShape[] = [
    {
        "id": "open-book",
        "name": "Open Book",
        "category": "Books and Learning Materials",
        "dictionaryNumber": 1,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 150,
        "defaultHeight": 110,
        "aspectRatio": 1.36,
        "orientation": "upright, fanned pages opening upward with bookmark ribbon",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": 0,
                "y": -22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 30,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -4.5,
                "y": -24.9,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -9,
                "y": -27.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -13.5,
                "y": -30.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -18,
                "y": -32.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -22.5,
                "y": -34.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -27,
                "y": -35.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -31.5,
                "y": -35.9,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -36,
                "y": -36,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -40.5,
                "y": -35.4,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -45,
                "y": -34.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -49.5,
                "y": -32.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -54,
                "y": -30.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -58.5,
                "y": -27.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -63,
                "y": -24.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -67.5,
                "y": -21.4,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": -13,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": -8,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": -3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 2,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 12,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 17,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 27,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 32,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": 34,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -67.5,
                "y": 35.7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -63,
                "y": 37.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -58.5,
                "y": 38.8,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -54,
                "y": 40.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -49.5,
                "y": 41.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -45,
                "y": 41.7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -40.5,
                "y": 42.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -36,
                "y": 42,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -31.5,
                "y": 41.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -27,
                "y": 40.7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -22.5,
                "y": 39.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -18,
                "y": 38.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -13.5,
                "y": 36.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -9,
                "y": 34.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -4.5,
                "y": 32.2,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 0,
                "y": 30,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 0,
                "y": -22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 4.5,
                "y": -24.9,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 9,
                "y": -27.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 13.5,
                "y": -30.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 18,
                "y": -32.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 22.5,
                "y": -34.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 27,
                "y": -35.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 31.5,
                "y": -35.9,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 36,
                "y": -36,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 40.5,
                "y": -35.4,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 45,
                "y": -34.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 49.5,
                "y": -32.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 54,
                "y": -30.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 58.5,
                "y": -27.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 63,
                "y": -24.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 67.5,
                "y": -21.4,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": -13,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": -8,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": -3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 2,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 12,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 17,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 27,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 32,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 72,
                "y": 34,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 67.5,
                "y": 35.7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 63,
                "y": 37.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 58.5,
                "y": 38.8,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 54,
                "y": 40.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 49.5,
                "y": 41.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 45,
                "y": 41.7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 40.5,
                "y": 42.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 36,
                "y": 42,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 31.5,
                "y": 41.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 27,
                "y": 40.7,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 22.5,
                "y": 39.6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 18,
                "y": 38.1,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 13.5,
                "y": 36.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 9,
                "y": 34.3,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 4.5,
                "y": 32.2,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 0,
                "y": 30,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -74,
                "y": 40,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 40,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -68.7,
                "y": 41.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 5.3,
                "y": 41.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -63.4,
                "y": 43.5,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 10.6,
                "y": 43.5,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -58.1,
                "y": 45,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 15.9,
                "y": 45,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -52.9,
                "y": 46.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 21.1,
                "y": 46.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -47.6,
                "y": 47.2,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 26.4,
                "y": 47.2,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -42.3,
                "y": 47.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 31.7,
                "y": 47.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -37,
                "y": 48,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 37,
                "y": 48,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -31.7,
                "y": 47.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 42.3,
                "y": 47.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -26.4,
                "y": 47.2,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 47.6,
                "y": 47.2,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -21.1,
                "y": 46.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 52.9,
                "y": 46.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -15.9,
                "y": 45,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 58.1,
                "y": 45,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -10.6,
                "y": 43.5,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 63.4,
                "y": 43.5,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -5.3,
                "y": 41.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 68.7,
                "y": 41.8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 40,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 74,
                "y": 40,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -60,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -51,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -42,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -33,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -15,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -60,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -51,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -42,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -33,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -15,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -60,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -51,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -42,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -33,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -15,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -60,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -51,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -42,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -33,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -15,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -60,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -51,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -42,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -33,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -15,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 14,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 23,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 41,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 50,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 59,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 14,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 23,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 41,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 50,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 59,
                "y": -2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 14,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 23,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 41,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 50,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 59,
                "y": 8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 14,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 23,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 41,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 50,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 59,
                "y": 18,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 14,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 23,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 41,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 50,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 59,
                "y": 26,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 0,
                "y": -20,
                "color": "#E04838",
                "importance": 2
            },
            {
                "x": -2,
                "y": -20,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 4,
                "y": -8,
                "color": "#E04838",
                "importance": 2
            },
            {
                "x": 2,
                "y": -8,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 8,
                "y": 6,
                "color": "#E04838",
                "importance": 2
            },
            {
                "x": 6,
                "y": 6,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 12,
                "y": 22,
                "color": "#E04838",
                "importance": 2
            },
            {
                "x": 10,
                "y": 22,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 14,
                "y": 38,
                "color": "#E04838",
                "importance": 2
            },
            {
                "x": 12,
                "y": 38,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 15,
                "y": 52,
                "color": "#E04838",
                "importance": 2
            },
            {
                "x": 13,
                "y": 52,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 11,
                "y": 56,
                "color": "#E04838",
                "importance": 1
            },
            {
                "x": 15,
                "y": 52,
                "color": "#E04838",
                "importance": 1
            },
            {
                "x": 19,
                "y": 56,
                "color": "#E04838",
                "importance": 1
            }
        ]
    },
    {
        "id": "grad-cap",
        "name": "Graduation Cap",
        "category": "Academic Attire and Ceremonies",
        "dictionaryNumber": 4,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 152,
        "defaultHeight": 120,
        "aspectRatio": 1.27,
        "orientation": "upright, 3D mortarboard with draped golden tassel",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": 0,
                "y": -45,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 5.3,
                "y": -43.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10.6,
                "y": -41.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 15.9,
                "y": -39.2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 21.1,
                "y": -37.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 26.4,
                "y": -35.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 31.7,
                "y": -33.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 37,
                "y": -31.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 42.3,
                "y": -29.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 47.6,
                "y": -27.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 52.9,
                "y": -25.7,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 58.1,
                "y": -23.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 63.4,
                "y": -21.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 68.7,
                "y": -19.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 74,
                "y": -18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 68.7,
                "y": -16,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 63.4,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 58.1,
                "y": -12,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 52.9,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 47.6,
                "y": -8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 42.3,
                "y": -6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 37,
                "y": -4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 31.7,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 26.4,
                "y": 0,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 21.1,
                "y": 2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 15.9,
                "y": 4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10.6,
                "y": 6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 5.3,
                "y": 8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -5.3,
                "y": 8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10.6,
                "y": 6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -15.9,
                "y": 4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -21.1,
                "y": 2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -26.4,
                "y": 0,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -31.7,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -37,
                "y": -4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -42.3,
                "y": -6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -47.6,
                "y": -8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -52.9,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -58.1,
                "y": -12,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -63.4,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -68.7,
                "y": -16,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -74,
                "y": -18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -68.7,
                "y": -19.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -63.4,
                "y": -21.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -58.1,
                "y": -23.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -52.9,
                "y": -25.7,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -47.6,
                "y": -27.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -42.3,
                "y": -29.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -37,
                "y": -31.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -31.7,
                "y": -33.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -26.4,
                "y": -35.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -21.1,
                "y": -37.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -15.9,
                "y": -39.2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10.6,
                "y": -41.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -5.3,
                "y": -43.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -50,
                "y": -20.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -50,
                "y": -10.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -38,
                "y": -25.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -38,
                "y": -15.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -38,
                "y": -5.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -26,
                "y": -29.5,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -26,
                "y": -19.5,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -26,
                "y": -9.5,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -14,
                "y": -33.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -14,
                "y": -23.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -14,
                "y": -13.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -14,
                "y": -3.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": -38.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": -28.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": -18.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": -8.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": 1.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 10,
                "y": -35.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 10,
                "y": -25.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 10,
                "y": -15.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 10,
                "y": -5.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 10,
                "y": 4.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 22,
                "y": -31,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 22,
                "y": -21,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 22,
                "y": -11,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 22,
                "y": -1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 34,
                "y": -26.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 34,
                "y": -16.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 34,
                "y": -6.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 46,
                "y": -22.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 46,
                "y": -12.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -74,
                "y": -14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -67.8,
                "y": -11.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 6.2,
                "y": 11.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -61.7,
                "y": -9.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 12.3,
                "y": 9.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -55.5,
                "y": -7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 18.5,
                "y": 7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -49.3,
                "y": -4.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 24.7,
                "y": 4.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -43.2,
                "y": -2.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 30.8,
                "y": 2.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -37,
                "y": 0,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 37,
                "y": 0,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -30.8,
                "y": 2.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 43.2,
                "y": -2.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -24.7,
                "y": 4.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 49.3,
                "y": -4.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -18.5,
                "y": 7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 55.5,
                "y": -7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -12.3,
                "y": 9.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 61.7,
                "y": -9.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -6.2,
                "y": 11.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 67.8,
                "y": -11.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 74,
                "y": -14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -44,
                "y": 8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": 14,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -38.5,
                "y": 13.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -38.5,
                "y": 19.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -33,
                "y": 17.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -33,
                "y": 23.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -27.5,
                "y": 22.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -27.5,
                "y": 28.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -22,
                "y": 26.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -22,
                "y": 32.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -16.5,
                "y": 29.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16.5,
                "y": 35.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -11,
                "y": 32,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 38,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -5.5,
                "y": 33.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -5.5,
                "y": 39.5,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 0,
                "y": 34,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 40,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 5.5,
                "y": 33.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 5.5,
                "y": 39.5,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 11,
                "y": 32,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 11,
                "y": 38,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 16.5,
                "y": 29.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16.5,
                "y": 35.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 22,
                "y": 26.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 22,
                "y": 32.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 27.5,
                "y": 22.4,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 27.5,
                "y": 28.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 33,
                "y": 17.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 33,
                "y": 23.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 38.5,
                "y": 13.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 38.5,
                "y": 19.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 44,
                "y": 8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 44,
                "y": 14,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -28,
                "y": 14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -28,
                "y": 20,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -28,
                "y": 26,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -28,
                "y": 32,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -14,
                "y": 14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -14,
                "y": 20,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -14,
                "y": 26,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -14,
                "y": 32,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 20,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 26,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 32,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 14,
                "y": 14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 14,
                "y": 20,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 14,
                "y": 26,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 14,
                "y": 32,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 28,
                "y": 14,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 28,
                "y": 20,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 28,
                "y": 26,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 28,
                "y": 32,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 4,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2.8,
                "y": -15.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -2.8,
                "y": -15.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -2.8,
                "y": -20.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2.8,
                "y": -20.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 0,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4,
                "y": -17.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 8,
                "y": -16.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12,
                "y": -15.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -14.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 20,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24.4,
                "y": -11.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28.8,
                "y": -9.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 33.2,
                "y": -6.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 37.6,
                "y": -4.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 42,
                "y": -2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 45.2,
                "y": 1.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 48.4,
                "y": 4.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 51.6,
                "y": 7.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 54.8,
                "y": 10.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 58,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 59.6,
                "y": 17.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 61.2,
                "y": 21.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 62.8,
                "y": 24.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 64.4,
                "y": 28.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 66,
                "y": 32,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 66.4,
                "y": 34.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 66.8,
                "y": 37.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 67.2,
                "y": 40.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 67.6,
                "y": 43.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 64,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 64,
                "y": 49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 66,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 66,
                "y": 49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 68,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 68,
                "y": 49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 70,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 70,
                "y": 49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 72,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 72,
                "y": 49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 62,
                "y": 49,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 65,
                "y": 49,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 68,
                "y": 49,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 71,
                "y": 49,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 74,
                "y": 49,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 62,
                "y": 53,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 65,
                "y": 53,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 68,
                "y": 53,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 71,
                "y": 53,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 74,
                "y": 53,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 62,
                "y": 57,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 65,
                "y": 57,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 68,
                "y": 57,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 71,
                "y": 57,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 74,
                "y": 57,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 62,
                "y": 61,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 65,
                "y": 61,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 68,
                "y": 61,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 71,
                "y": 61,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 74,
                "y": 61,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 62,
                "y": 65,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 65,
                "y": 65,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 68,
                "y": 65,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 71,
                "y": 65,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 74,
                "y": 65,
                "color": "#FED65B",
                "importance": 1
            }
        ]
    },
    {
        "id": "pencil",
        "name": "Pencil",
        "category": "Writing Instruments",
        "dictionaryNumber": 2,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 44,
        "defaultHeight": 150,
        "aspectRatio": 0.29,
        "orientation": "upright, sharpened graphite tip at top, eraser at bottom",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": 0,
                "y": -74,
                "color": "#0F172A",
                "importance": 3
            },
            {
                "x": -1,
                "y": -71.3,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 1,
                "y": -71.3,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 0,
                "y": -71.3,
                "color": "#0F172A",
                "importance": 1
            },
            {
                "x": -2,
                "y": -68.7,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 2,
                "y": -68.7,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 0,
                "y": -68.7,
                "color": "#0F172A",
                "importance": 1
            },
            {
                "x": -3,
                "y": -66,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 3,
                "y": -66,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 0,
                "y": -66,
                "color": "#0F172A",
                "importance": 1
            },
            {
                "x": -4,
                "y": -63.3,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 4,
                "y": -63.3,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 0,
                "y": -63.3,
                "color": "#0F172A",
                "importance": 1
            },
            {
                "x": -5,
                "y": -60.7,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 5,
                "y": -60.7,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 0,
                "y": -60.7,
                "color": "#0F172A",
                "importance": 1
            },
            {
                "x": -6,
                "y": -58,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 6,
                "y": -58,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 0,
                "y": -58,
                "color": "#0F172A",
                "importance": 1
            },
            {
                "x": -7.7,
                "y": -55,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 7.7,
                "y": -55,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -3.1,
                "y": -55,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": 3.1,
                "y": -55,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": -9.3,
                "y": -52,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 9.3,
                "y": -52,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -3.7,
                "y": -52,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": 3.7,
                "y": -52,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": -11,
                "y": -49,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 11,
                "y": -49,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -4.4,
                "y": -49,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": 4.4,
                "y": -49,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": -12.7,
                "y": -46,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 12.7,
                "y": -46,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -5.1,
                "y": -46,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": 5.1,
                "y": -46,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": -14.3,
                "y": -43,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 14.3,
                "y": -43,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -5.7,
                "y": -43,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": 5.7,
                "y": -43,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": -16,
                "y": -40,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 16,
                "y": -40,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -6.4,
                "y": -40,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": 6.4,
                "y": -40,
                "color": "#FDE68A",
                "importance": 1
            },
            {
                "x": -16,
                "y": -40,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -12,
                "y": -43.7,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -8,
                "y": -42.8,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -4,
                "y": -38.5,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 0,
                "y": -36,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 4,
                "y": -38.5,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 8,
                "y": -42.8,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 12,
                "y": -43.7,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": 16,
                "y": -40,
                "color": "#FDE68A",
                "importance": 2
            },
            {
                "x": -16,
                "y": -38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -38,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": -38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": -32,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -32,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": -32,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -32,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": -26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -26,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": -26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": -20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -20,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": -20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -14,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -8,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": -2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -2,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": -2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": 4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": 10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": 16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": 22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 28,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": 28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 34,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": 34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 40,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 40,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 6,
                "y": 40,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 40,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -16,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -16,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -13,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -13,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -13,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -10,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -10,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -10,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -7,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -7,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -7,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -4,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -4,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -4,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -1,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -1,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -1,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 2,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 2,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 2,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 5,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 5,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 5,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 8,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 8,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 8,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 11,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 11,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 11,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 14,
                "y": 43,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": 14,
                "y": 47,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 14,
                "y": 52,
                "color": "#94A3B8",
                "importance": 2
            },
            {
                "x": -15,
                "y": 52,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": -14.3,
                "y": 57.6,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": -12.1,
                "y": 62.6,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": -8.8,
                "y": 66.6,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": -4.6,
                "y": 69.1,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": 0,
                "y": 70,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": 4.6,
                "y": 69.1,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": 8.8,
                "y": 66.6,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": 12.1,
                "y": 62.6,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": 14.3,
                "y": 57.6,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": 15,
                "y": 52,
                "color": "#F43F5E",
                "importance": 2
            },
            {
                "x": -10,
                "y": 54,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": -5,
                "y": 54,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 0,
                "y": 54,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 5,
                "y": 54,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 10,
                "y": 54,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": -10,
                "y": 58,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": -5,
                "y": 58,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 0,
                "y": 58,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 5,
                "y": 58,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 10,
                "y": 58,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": -10,
                "y": 62,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": -5,
                "y": 62,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 0,
                "y": 62,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 5,
                "y": 62,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 10,
                "y": 62,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": -10,
                "y": 66,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": -5,
                "y": 66,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 0,
                "y": 66,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 5,
                "y": 66,
                "color": "#F43F5E",
                "importance": 1
            },
            {
                "x": 10,
                "y": 66,
                "color": "#F43F5E",
                "importance": 1
            }
        ]
    },
    {
        "id": "microscope",
        "name": "Microscope",
        "category": "Science and Laboratory Equipment",
        "dictionaryNumber": 53,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 98,
        "defaultHeight": 135,
        "aspectRatio": 0.73,
        "orientation": "upright, 3/4 laboratory perspective with lenses and stage",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": -28,
                "y": -68,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -28,
                "y": -64,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -25,
                "y": -68,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -25,
                "y": -64,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -22,
                "y": -68,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -22,
                "y": -64,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -19,
                "y": -68,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -19,
                "y": -64,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -26,
                "y": -64,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": -64,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24.3,
                "y": -61,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -18.3,
                "y": -61,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -22.7,
                "y": -58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16.7,
                "y": -58,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -21,
                "y": -55,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -15,
                "y": -55,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -19.3,
                "y": -52,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -13.3,
                "y": -52,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -17.7,
                "y": -49,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11.7,
                "y": -49,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -16,
                "y": -46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -46,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -4,
                "y": -44,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6.3,
                "y": -40.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -39,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -17.7,
                "y": -40.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": -44,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -17.7,
                "y": -47.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -49,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6.3,
                "y": -47.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -15,
                "y": -39,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9,
                "y": -39,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -15,
                "y": -35,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9,
                "y": -35,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -15,
                "y": -31,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9,
                "y": -31,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -15,
                "y": -27,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9,
                "y": -27,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12,
                "y": -22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -36,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -36,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -32,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -32,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -28,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -28,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -22,
                "y": -16,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -18,
                "y": -16,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -14,
                "y": -16,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -16,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -6,
                "y": -16,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -2,
                "y": -16,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -12,
                "y": -8,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -12,
                "y": -4,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -12,
                "y": 0,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -12,
                "y": 4,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -16,
                "y": 8,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -8,
                "y": 8,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 22,
                "y": -42.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 17,
                "y": -42.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 27.1,
                "y": -38.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 22.1,
                "y": -38.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 31.6,
                "y": -33.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 26.6,
                "y": -33.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 35.3,
                "y": -27.7,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 30.3,
                "y": -27.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 38,
                "y": -20.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 33,
                "y": -20.5,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 39.6,
                "y": -12.7,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 34.6,
                "y": -12.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 40,
                "y": -4.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 35,
                "y": -4.5,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 39.2,
                "y": 3.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 34.2,
                "y": 3.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 37.2,
                "y": 11.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 32.2,
                "y": 11.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 34.1,
                "y": 18.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 29.1,
                "y": 18.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 30.1,
                "y": 23.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 25.1,
                "y": 23.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 25.3,
                "y": 28.2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 20.3,
                "y": 28.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 20.1,
                "y": 31,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 15.1,
                "y": 31,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 14.5,
                "y": 32,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 9.5,
                "y": 32,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 8.9,
                "y": 31.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 3.9,
                "y": 31.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 3.6,
                "y": 28.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -1.4,
                "y": 28.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -1.3,
                "y": 24.7,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6.3,
                "y": 24.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 31,
                "y": -6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28.9,
                "y": -1.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24,
                "y": 1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 19.1,
                "y": -1.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 17,
                "y": -6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 19.1,
                "y": -10.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24,
                "y": -13,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28.9,
                "y": -10.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24,
                "y": -6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -44,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -39,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -39,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -34,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -34,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -29,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -29,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -19,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -19,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -14,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -14,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -9,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -9,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 1,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 1,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 6,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 6,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 11,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 11,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 21,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 21,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 26,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 26,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 31,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 31,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 36,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 36,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 41,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 41,
                "y": 56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 44,
                "y": 46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": 49,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 44,
                "y": 49,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": 52,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 44,
                "y": 52,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": 55,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 44,
                "y": 55,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -38,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -32,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -26,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -20,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -14,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -8,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 4,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 10,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 16,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 22,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 28,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 34,
                "y": 48,
                "color": "#38BDF8",
                "importance": 1
            }
        ]
    },
    {
        "id": "globe",
        "name": "World Globe",
        "category": "Geography and Exploration",
        "dictionaryNumber": 62,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 125,
        "defaultHeight": 140,
        "aspectRatio": 0.89,
        "orientation": "upright, tilted spherical globe with continents and golden stand",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": 44,
                "y": -10,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 43.3,
                "y": -2.4,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 41.3,
                "y": 5,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 38.1,
                "y": 12,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 33.7,
                "y": 18.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 28.3,
                "y": 23.7,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 22,
                "y": 28.1,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 15,
                "y": 31.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 7.6,
                "y": 33.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 0,
                "y": 34,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -7.6,
                "y": 33.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -15,
                "y": 31.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -22,
                "y": 28.1,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -28.3,
                "y": 23.7,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -33.7,
                "y": 18.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -38.1,
                "y": 12,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -41.3,
                "y": 5,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -43.3,
                "y": -2.4,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -44,
                "y": -10,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -43.3,
                "y": -17.6,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -41.3,
                "y": -25,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -38.1,
                "y": -32,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -33.7,
                "y": -38.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -28.3,
                "y": -43.7,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -22,
                "y": -48.1,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -15,
                "y": -51.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -7.6,
                "y": -53.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 0,
                "y": -54,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 7.6,
                "y": -53.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 15,
                "y": -51.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 22,
                "y": -48.1,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 28.3,
                "y": -43.7,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 33.7,
                "y": -38.3,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 38.1,
                "y": -32,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 41.3,
                "y": -25,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 43.3,
                "y": -17.6,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": 44,
                "y": -10,
                "color": "#0284C7",
                "importance": 2
            },
            {
                "x": -44,
                "y": -10,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -38.5,
                "y": -7.1,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -33,
                "y": -6,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -27.5,
                "y": -5.3,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -22,
                "y": -4.8,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -16.5,
                "y": -4.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -11,
                "y": -4.2,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -5.5,
                "y": -4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 0,
                "y": -4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 5.5,
                "y": -4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 11,
                "y": -4.2,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 16.5,
                "y": -4.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 22,
                "y": -4.8,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 27.5,
                "y": -5.3,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 33,
                "y": -6,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 38.5,
                "y": -7.1,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 44,
                "y": -10,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 0,
                "y": -54,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 0,
                "y": -54,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 4.9,
                "y": -52.9,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -4.9,
                "y": -52.9,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 9.5,
                "y": -49.6,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -9.5,
                "y": -49.6,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 13.7,
                "y": -44.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -13.7,
                "y": -44.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 17.2,
                "y": -37.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -17.2,
                "y": -37.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 19.8,
                "y": -29.1,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -19.8,
                "y": -29.1,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 21.4,
                "y": -19.8,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -21.4,
                "y": -19.8,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 22,
                "y": -10,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -22,
                "y": -10,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 21.4,
                "y": -0.2,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -21.4,
                "y": -0.2,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 19.8,
                "y": 9.1,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -19.8,
                "y": 9.1,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 17.2,
                "y": 17.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -17.2,
                "y": 17.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 13.7,
                "y": 24.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -13.7,
                "y": 24.4,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 9.5,
                "y": 29.6,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -9.5,
                "y": 29.6,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 4.9,
                "y": 32.9,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -4.9,
                "y": 32.9,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 0,
                "y": 34,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": 0,
                "y": 34,
                "color": "#0284C7",
                "importance": 1
            },
            {
                "x": -18,
                "y": -26,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -16,
                "y": -27,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -12,
                "y": -28,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -10,
                "y": -29,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -8,
                "y": -22,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -6,
                "y": -23,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -14,
                "y": -14,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -12,
                "y": -15,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -20,
                "y": -16,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -18,
                "y": -17,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -16,
                "y": -6,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -14,
                "y": -7,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -10,
                "y": 0,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -8,
                "y": -1,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -14,
                "y": 12,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -12,
                "y": 11,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -18,
                "y": 6,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -16,
                "y": 5,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 10,
                "y": -28,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 12,
                "y": -29,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 18,
                "y": -24,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 20,
                "y": -25,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 24,
                "y": -18,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 26,
                "y": -19,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 16,
                "y": -14,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 18,
                "y": -15,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 10,
                "y": -18,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 12,
                "y": -19,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 14,
                "y": 2,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 16,
                "y": 1,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 22,
                "y": 6,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 24,
                "y": 5,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 18,
                "y": 18,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 20,
                "y": 17,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 12,
                "y": 14,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 14,
                "y": 13,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 0,
                "y": -58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -62,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -66,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -3,
                "y": -66,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -9.7,
                "y": -65.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12.7,
                "y": -65.1,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -19.2,
                "y": -62.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -22.2,
                "y": -62.6,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -28,
                "y": -58.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -31,
                "y": -58.5,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -36,
                "y": -52.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -39,
                "y": -52.9,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -42.9,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -45.9,
                "y": -46,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -48.5,
                "y": -38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -51.5,
                "y": -38,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -52.6,
                "y": -29.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -55.6,
                "y": -29.2,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -55.1,
                "y": -19.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -58.1,
                "y": -19.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -56,
                "y": -10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -59,
                "y": -10,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -55.1,
                "y": -0.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -58.1,
                "y": -0.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -52.6,
                "y": 9.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -55.6,
                "y": 9.2,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -48.5,
                "y": 18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -51.5,
                "y": 18,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -42.9,
                "y": 26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -45.9,
                "y": 26,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -36,
                "y": 32.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -39,
                "y": 32.9,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -28,
                "y": 38.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -31,
                "y": 38.5,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -19.2,
                "y": 42.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -22.2,
                "y": 42.6,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -9.7,
                "y": 45.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12.7,
                "y": 45.1,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -3,
                "y": 46,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -4,
                "y": 42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 42,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 4,
                "y": 42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 46,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 4,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4,
                "y": 50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 50,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 4,
                "y": 50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -28,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -28,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -24,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -20,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 8,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 20,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 20,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 24,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 28,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28,
                "y": 58,
                "color": "#002045",
                "importance": 2
            }
        ]
    },
    {
        "id": "school-bell",
        "name": "School Bell",
        "category": "School Life and Administration",
        "dictionaryNumber": 27,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 160,
        "defaultHeight": 125,
        "aspectRatio": 1.28,
        "orientation": "upright, flared golden bell with clapper and resonance waves",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": 9,
                "y": -58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 7.8,
                "y": -53.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4.5,
                "y": -50.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4.5,
                "y": -50.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7.8,
                "y": -53.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9,
                "y": -58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7.8,
                "y": -62.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4.5,
                "y": -65.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -67,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4.5,
                "y": -65.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 7.8,
                "y": -62.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -58,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -14,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -14,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -10,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -2,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -2,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 2,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 6,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 6,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 10,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 14,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 14,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -14,
                "y": -42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 14,
                "y": -42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8.4,
                "y": -42,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": -42,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 5.6,
                "y": -42,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -14.1,
                "y": -37.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 14.1,
                "y": -37.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8.5,
                "y": -37.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -14.5,
                "y": -32.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 14.5,
                "y": -32.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8.7,
                "y": -32.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": -32.9,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 5.8,
                "y": -32.9,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -15.3,
                "y": -28.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 15.3,
                "y": -28.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9.2,
                "y": -28.4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -16.4,
                "y": -23.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16.4,
                "y": -23.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9.8,
                "y": -23.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": -23.9,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 6.6,
                "y": -23.9,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -17.9,
                "y": -19.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 17.9,
                "y": -19.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -10.8,
                "y": -19.3,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -19.9,
                "y": -14.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 19.9,
                "y": -14.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -11.9,
                "y": -14.8,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": -14.8,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 7.9,
                "y": -14.8,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -22.2,
                "y": -10.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 22.2,
                "y": -10.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -13.3,
                "y": -10.3,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -25,
                "y": -5.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 25,
                "y": -5.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -15,
                "y": -5.7,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": -5.7,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 10,
                "y": -5.7,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -28.3,
                "y": -1.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28.3,
                "y": -1.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -17,
                "y": -1.2,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -32,
                "y": 3.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 32,
                "y": 3.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -19.2,
                "y": 3.3,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": 3.3,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 12.8,
                "y": 3.3,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -36.2,
                "y": 7.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 36.2,
                "y": 7.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -21.7,
                "y": 7.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -40.9,
                "y": 12.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 40.9,
                "y": 12.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -24.6,
                "y": 12.4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": 12.4,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 16.4,
                "y": 12.4,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -46.1,
                "y": 16.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 46.1,
                "y": 16.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -27.7,
                "y": 16.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -51.8,
                "y": 21.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 51.8,
                "y": 21.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -31.1,
                "y": 21.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": 21.5,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": 20.7,
                "y": 21.5,
                "color": "#FED65B",
                "importance": 1
            },
            {
                "x": -58,
                "y": 26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 58,
                "y": 26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -34.8,
                "y": 26,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -58,
                "y": 26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -58,
                "y": 30,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -51.6,
                "y": 28.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -51.6,
                "y": 32.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -45.1,
                "y": 30,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -45.1,
                "y": 34,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -38.7,
                "y": 31.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -38.7,
                "y": 35.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -32.2,
                "y": 32.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -32.2,
                "y": 36.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -25.8,
                "y": 34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -25.8,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -19.3,
                "y": 34.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -19.3,
                "y": 38.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12.9,
                "y": 35.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12.9,
                "y": 39.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6.4,
                "y": 35.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6.4,
                "y": 39.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 36,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 40,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 6.4,
                "y": 35.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 6.4,
                "y": 39.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12.9,
                "y": 35.5,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12.9,
                "y": 39.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 19.3,
                "y": 34.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 19.3,
                "y": 38.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 25.8,
                "y": 34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 25.8,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 32.2,
                "y": 32.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 32.2,
                "y": 36.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 38.7,
                "y": 31.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 38.7,
                "y": 35.6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 45.1,
                "y": 30,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 45.1,
                "y": 34,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 51.6,
                "y": 28.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 51.6,
                "y": 32.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 58,
                "y": 26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 58,
                "y": 30,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 26,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 30,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 34,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 38,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 42,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 0,
                "y": 46,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 7,
                "y": 48,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4.9,
                "y": 52.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 55,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4.9,
                "y": 52.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 48,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4.9,
                "y": 43.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 41,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4.9,
                "y": 43.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 48,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -72,
                "y": -6,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 72,
                "y": -6,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -77,
                "y": -3.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 77,
                "y": -3.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -80.7,
                "y": 4,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 80.7,
                "y": 4,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -82,
                "y": 14,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 82,
                "y": 14,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -80.7,
                "y": 24,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 80.7,
                "y": 24,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -77,
                "y": 31.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 77,
                "y": 31.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -72,
                "y": 34,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 72,
                "y": 34,
                "color": "#38BDF8",
                "importance": 2
            }
        ]
    },
    {
        "id": "trophy",
        "name": "Golden Trophy",
        "category": "Awards and Recognition",
        "dictionaryNumber": 41,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 140,
        "defaultHeight": 125,
        "aspectRatio": 1.12,
        "orientation": "upright, flared golden cup with twin handles and star pedestal",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": -42,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -42,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -36.7,
                "y": -47.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -36.7,
                "y": -52.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -31.5,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -31.5,
                "y": -54,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -26.2,
                "y": -45.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -26.2,
                "y": -54.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -21,
                "y": -44.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -21,
                "y": -55.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -15.7,
                "y": -44.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -15.7,
                "y": -55.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -10.5,
                "y": -44.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -10.5,
                "y": -55.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -5.2,
                "y": -44,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -5.2,
                "y": -56,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -44,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -56,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 5.3,
                "y": -44,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 5.3,
                "y": -56,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 10.5,
                "y": -44.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 10.5,
                "y": -55.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 15.8,
                "y": -44.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 15.8,
                "y": -55.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 21,
                "y": -44.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 21,
                "y": -55.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 26.3,
                "y": -45.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 26.3,
                "y": -54.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 31.5,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 31.5,
                "y": -54,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 36.8,
                "y": -47.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 36.8,
                "y": -52.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 42,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 42,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -42,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 42,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -21,
                "y": -50,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 12.6,
                "y": -50,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -41.2,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 41.2,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -20.6,
                "y": -46,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 12.4,
                "y": -46,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -39.9,
                "y": -42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 39.9,
                "y": -42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -20,
                "y": -42,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 12,
                "y": -42,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -38.3,
                "y": -38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 38.3,
                "y": -38,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -19.1,
                "y": -38,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11.5,
                "y": -38,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -36.5,
                "y": -34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 36.5,
                "y": -34,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -18.2,
                "y": -34,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 10.9,
                "y": -34,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -34.4,
                "y": -30,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 34.4,
                "y": -30,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -17.2,
                "y": -30,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 10.3,
                "y": -30,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -32.2,
                "y": -26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 32.2,
                "y": -26,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16.1,
                "y": -26,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 9.7,
                "y": -26,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -29.9,
                "y": -22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 29.9,
                "y": -22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -14.9,
                "y": -22,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 9,
                "y": -22,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -27.4,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 27.4,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -13.7,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 8.2,
                "y": -18,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -24.8,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24.8,
                "y": -14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12.4,
                "y": -14,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 7.4,
                "y": -14,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -22,
                "y": -10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 22,
                "y": -10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -11,
                "y": -10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 6.6,
                "y": -10,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -19.2,
                "y": -6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 19.2,
                "y": -6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9.6,
                "y": -6,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 5.8,
                "y": -6,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -16.2,
                "y": -2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16.2,
                "y": -2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8.1,
                "y": -2,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 4.9,
                "y": -2,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -13.2,
                "y": 2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 13.2,
                "y": 2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6.6,
                "y": 2,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 3.9,
                "y": 2,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -10,
                "y": 6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 10,
                "y": 6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -5,
                "y": 6,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 3,
                "y": 6,
                "color": "#D97706",
                "importance": 1
            },
            {
                "x": -28,
                "y": -49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28,
                "y": -49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -35.3,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 35.3,
                "y": -50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -42.7,
                "y": -49.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 42.7,
                "y": -49.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -49.6,
                "y": -47.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 49.6,
                "y": -47.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -55.3,
                "y": -43.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 55.3,
                "y": -43.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -59.5,
                "y": -38.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 59.5,
                "y": -38.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -61.7,
                "y": -33.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 61.7,
                "y": -33.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -61.8,
                "y": -27.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 61.8,
                "y": -27.4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -59.8,
                "y": -21.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 59.8,
                "y": -21.9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -55.8,
                "y": -17,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 55.8,
                "y": -17,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -50.2,
                "y": -13.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 50.2,
                "y": -13.2,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -43.4,
                "y": -10.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 43.4,
                "y": -10.8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -36,
                "y": -10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 36,
                "y": -10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 6,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 7,
                "y": 6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 7,
                "y": 10,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 14,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 7,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 7,
                "y": 18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 7,
                "y": 22,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -14,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": -10,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": -6,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": -2,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": 2,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": 6,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": 10,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": 14,
                "y": 24,
                "color": "#D97706",
                "importance": 2
            },
            {
                "x": -26,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -26,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -22,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -22,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -18,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -18,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -14,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -14,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -2,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -2,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 2,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 2,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 6,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 6,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 14,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 14,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 18,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 18,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 22,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 22,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 26,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 26,
                "y": 38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -36,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -36,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -32,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -32,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -28,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -28,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 20,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 20,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 24,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 24,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 28,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 28,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 32,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 32,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 36,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 36,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 42,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 3,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 7,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4,
                "y": 49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 5,
                "y": 53,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 50,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -5,
                "y": 53,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4,
                "y": 49,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -3,
                "y": 46,
                "color": "#FED65B",
                "importance": 2
            }
        ]
    },
    {
        "id": "atom",
        "name": "Atom",
        "category": "Science and Laboratory Equipment",
        "dictionaryNumber": 59,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 140,
        "defaultHeight": 140,
        "aspectRatio": 1,
        "orientation": "upright, 3 intersecting elliptical electron orbits and nucleus",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": 7,
                "y": 0,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": 3,
                "y": 0,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4.9,
                "y": 4.9,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": 2.1,
                "y": 2.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 7,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": 0,
                "y": 3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4.9,
                "y": 4.9,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": -2.1,
                "y": 2.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -7,
                "y": 0,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": -3,
                "y": 0,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4.9,
                "y": -4.9,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": -2.1,
                "y": -2.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -7,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": 0,
                "y": -3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4.9,
                "y": -4.9,
                "color": "#EF4444",
                "importance": 2
            },
            {
                "x": 2.1,
                "y": -2.1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 0,
                "color": "#FFFFFF",
                "importance": 3
            },
            {
                "x": 64,
                "y": 0,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 61.8,
                "y": 6.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 55.4,
                "y": 12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 45.3,
                "y": 17,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": 20.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 16.6,
                "y": 23.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 0,
                "y": 24,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -16.6,
                "y": 23.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -32,
                "y": 20.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -45.3,
                "y": 17,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -55.4,
                "y": 12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -61.8,
                "y": 6.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -64,
                "y": 0,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -61.8,
                "y": -6.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -55.4,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -45.3,
                "y": -17,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -32,
                "y": -20.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -16.6,
                "y": -23.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 0,
                "y": -24,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 16.6,
                "y": -23.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": -20.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 45.3,
                "y": -17,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 55.4,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 61.8,
                "y": -6.2,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 64,
                "y": 0,
                "color": "#FFFFFF",
                "importance": 3
            },
            {
                "x": 66,
                "y": 0,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 32,
                "y": 55.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 25.5,
                "y": 56.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 17.3,
                "y": 54,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 7.9,
                "y": 47.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": 38.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -11.8,
                "y": 25.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -20.8,
                "y": 12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -28.4,
                "y": -2.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -34,
                "y": -17.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -37.3,
                "y": -30.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -38.1,
                "y": -42,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -36.3,
                "y": -50.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -32,
                "y": -55.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -25.5,
                "y": -56.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -17.3,
                "y": -54,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -7.9,
                "y": -47.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 2,
                "y": -38.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 11.8,
                "y": -25.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 20.8,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 28.4,
                "y": 2.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 34,
                "y": 17.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 37.3,
                "y": 30.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 38.1,
                "y": 42,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 36.3,
                "y": 50.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -34.1,
                "y": -17.6,
                "color": "#FFFFFF",
                "importance": 3
            },
            {
                "x": -32.1,
                "y": -17.6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -32,
                "y": 55.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -36.3,
                "y": 50.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -38.1,
                "y": 42,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -37.3,
                "y": 30.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -34,
                "y": 17.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -28.4,
                "y": 2.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -20.8,
                "y": -12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -11.8,
                "y": -25.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -2,
                "y": -38.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 7.9,
                "y": -47.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 17.3,
                "y": -54,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 25.5,
                "y": -56.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 32,
                "y": -55.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 36.3,
                "y": -50.4,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 38.1,
                "y": -42,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 37.3,
                "y": -30.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 34,
                "y": -17.3,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 28.4,
                "y": -2.8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 20.8,
                "y": 12,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 11.8,
                "y": 25.9,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 2,
                "y": 38.1,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -7.9,
                "y": 47.7,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -17.3,
                "y": 54,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -25.5,
                "y": 56.6,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 33.8,
                "y": -16.7,
                "color": "#FFFFFF",
                "importance": 3
            },
            {
                "x": 35.8,
                "y": -16.7,
                "color": "#FED65B",
                "importance": 2
            }
        ]
    },
    {
        "id": "chemistry-flask",
        "name": "Chemistry Flask",
        "category": "Science and Laboratory Equipment",
        "dictionaryNumber": 55,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 125,
        "defaultHeight": 125,
        "aspectRatio": 1,
        "orientation": "upright, Erlenmeyer conical flask with glowing bubbling fluid",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": -14,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -14,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -11,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -11,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -8,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -8,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -5,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -5,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -2,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -2,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 1,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 1,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 4,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 4,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 7,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 7,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 10,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 13,
                "y": -64,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 13,
                "y": -60,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -10,
                "y": -60,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -60,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -56,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -56,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -52,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -52,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -48,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -48,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -40,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -40,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -36,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -36,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -32,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -32,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -10,
                "y": -32,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 10,
                "y": -32,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -6,
                "y": -32,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -13,
                "y": -27.2,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 13,
                "y": -27.2,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -9,
                "y": -27.2,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -16,
                "y": -22.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 16,
                "y": -22.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -12,
                "y": -22.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -19,
                "y": -17.7,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 19,
                "y": -17.7,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -15,
                "y": -17.7,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -22,
                "y": -13,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 22,
                "y": -13,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -18,
                "y": -13,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -25,
                "y": -8.2,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 25,
                "y": -8.2,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -21,
                "y": -8.2,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -28,
                "y": -3.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 28,
                "y": -3.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -24,
                "y": -3.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -31,
                "y": 1.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 31,
                "y": 1.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -27,
                "y": 1.3,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -34,
                "y": 6,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 34,
                "y": 6,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -30,
                "y": 6,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -37,
                "y": 10.8,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 37,
                "y": 10.8,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -33,
                "y": 10.8,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -40,
                "y": 15.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 40,
                "y": 15.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -36,
                "y": 15.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -43,
                "y": 20.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 43,
                "y": 20.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -39,
                "y": 20.3,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -46,
                "y": 25,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 46,
                "y": 25,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -42,
                "y": 25,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -49,
                "y": 29.8,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 49,
                "y": 29.8,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -45,
                "y": 29.8,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -52,
                "y": 34.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 52,
                "y": 34.5,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -48,
                "y": 34.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -55,
                "y": 39.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 55,
                "y": 39.3,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -51,
                "y": 39.3,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -58,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 58,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -54,
                "y": 44,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -58,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -53,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -48,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -43,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -38,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -33,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -28,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -23,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -18,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -13,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -8,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -3,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 2,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 7,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 12,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 17,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 22,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 27,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 32,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 37,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 42,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 47,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 52,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 57,
                "y": 44,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -32,
                "y": 2,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -28,
                "y": 0.9,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -24,
                "y": -0.1,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -20,
                "y": -0.8,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -16,
                "y": -1,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -12,
                "y": -0.8,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -8,
                "y": -0.1,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -4,
                "y": 0.9,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 0,
                "y": 2,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 4,
                "y": 3.1,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 8,
                "y": 4.1,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 12,
                "y": 4.8,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 16,
                "y": 5,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 20,
                "y": 4.8,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 24,
                "y": 4.1,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 28,
                "y": 3.1,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": 32,
                "y": 2,
                "color": "#10B981",
                "importance": 2
            },
            {
                "x": -29.3,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -20.3,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -11.3,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -2.3,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 6.7,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 15.7,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 24.7,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -33.1,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -24.1,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -15.1,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -6.1,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 2.9,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 11.9,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 20.9,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 29.9,
                "y": 14,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -36.8,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -27.8,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -18.8,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -9.8,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -0.8,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 8.2,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 17.2,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 26.2,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 35.2,
                "y": 20,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -40.6,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -31.6,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -22.6,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -13.6,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -4.6,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 4.4,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 13.4,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 22.4,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 31.4,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 40.4,
                "y": 26,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -44.4,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -35.4,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -26.4,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -17.4,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -8.4,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 0.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 9.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 18.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 27.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 36.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -48.2,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -39.2,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -30.2,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -21.2,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -12.2,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -3.2,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 5.8,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 14.8,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 23.8,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 32.8,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 41.8,
                "y": 38,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 0,
                "y": 18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 1,
                "y": 19,
                "color": "#F59E0B",
                "importance": 1
            },
            {
                "x": -12,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -11,
                "y": 11,
                "color": "#F59E0B",
                "importance": 1
            },
            {
                "x": 14,
                "y": 24,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 15,
                "y": 25,
                "color": "#F59E0B",
                "importance": 1
            },
            {
                "x": 6,
                "y": -4,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 7,
                "y": -3,
                "color": "#F59E0B",
                "importance": 1
            },
            {
                "x": -4,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -3,
                "y": -17,
                "color": "#F59E0B",
                "importance": 1
            },
            {
                "x": 2,
                "y": -44,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 3,
                "y": -43,
                "color": "#F59E0B",
                "importance": 1
            },
            {
                "x": -24,
                "y": -14,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -18,
                "y": -14,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -24,
                "y": 0,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -18,
                "y": 0,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -24,
                "y": 14,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -18,
                "y": 14,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -24,
                "y": 28,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": -18,
                "y": 28,
                "color": "#FFFFFF",
                "importance": 2
            }
        ]
    },
    {
        "id": "school-bus",
        "name": "School Bus",
        "category": "School Transportation",
        "dictionaryNumber": 29,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 165,
        "defaultHeight": 90,
        "aspectRatio": 1.83,
        "orientation": "side profile, American yellow school bus with windows and wheels",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": -68,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -64,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -60,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -56,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -52,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -48,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -44,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -40,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -36,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -32,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -28,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -24,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -20,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -16,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 8,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 20,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 32,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 36,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 40,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 44,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 46,
                "y": -28,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 48.3,
                "y": -24.7,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 50.7,
                "y": -21.3,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 53,
                "y": -18,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 55.3,
                "y": -14.7,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 57.7,
                "y": -11.3,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 60,
                "y": -8,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 60,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 64,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 68,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 72,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 76,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 80,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 80,
                "y": -8,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 80,
                "y": -4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 80,
                "y": 0,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 80,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 80,
                "y": 8,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 80,
                "y": 12,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 80,
                "y": 16,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 78,
                "y": 6,
                "color": "#FFFFFF",
                "importance": 3
            },
            {
                "x": 78,
                "y": 12,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": -24,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": -20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": -16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": -12,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 0,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 12,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -58,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -58,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -54,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -54,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -50,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -50,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -46,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -46,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -42,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -42,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -58,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -40,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -58,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -40,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -58,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -40,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -58,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -40,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -58,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -40,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -32,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -32,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -28,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -28,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -24,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -24,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -20,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -20,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -16,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -16,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -32,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -14,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -32,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -14,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -32,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -14,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -32,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -14,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -32,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -14,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -6,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -6,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -2,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -2,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 2,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 2,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 6,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 6,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 10,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 10,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": -6,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 12,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -6,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 12,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -6,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 12,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -6,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 12,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -6,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 12,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 20,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 20,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 24,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 24,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 28,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 28,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 32,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 32,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 36,
                "y": -22,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 36,
                "y": -6,
                "color": "#93C5FD",
                "importance": 2
            },
            {
                "x": 20,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 38,
                "y": -22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 20,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 38,
                "y": -18,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 20,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 38,
                "y": -14,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 20,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 38,
                "y": -10,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 20,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 38,
                "y": -6,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -68,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -68,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -68,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -63,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -63,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -63,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -63,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -58,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -58,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -58,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -58,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -53,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -53,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -53,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -53,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -48,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -48,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -48,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -48,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -43,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -43,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -43,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -43,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -38,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -38,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -38,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -38,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -33,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -33,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -33,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -33,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -28,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -28,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -28,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -28,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -23,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -23,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -23,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -23,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -18,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -18,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -18,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -18,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -13,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -13,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -13,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -13,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -8,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -8,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -3,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -3,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -3,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -3,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 2,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 2,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 7,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 7,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 7,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 7,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 12,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 12,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 17,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 17,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 17,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 17,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 22,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 22,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 22,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 22,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 27,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 27,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 27,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 27,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 32,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 32,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 32,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 32,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 37,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 37,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 37,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 37,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 42,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 42,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 42,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 42,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 47,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 47,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 47,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 47,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 52,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 52,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 52,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 52,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 57,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 57,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 57,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 57,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 62,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 62,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 62,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 62,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 67,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 67,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 67,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 67,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 72,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 72,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 72,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 72,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 77,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 77,
                "y": 4,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 77,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 77,
                "y": 20,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -28,
                "y": 22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -35,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -29.9,
                "y": 29,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -35.9,
                "y": 25.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -35,
                "y": 34.1,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -38.5,
                "y": 28.1,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -42,
                "y": 36,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -42,
                "y": 29,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -49,
                "y": 34.1,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -45.5,
                "y": 28.1,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -54.1,
                "y": 29,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -48.1,
                "y": 25.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -56,
                "y": 22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -49,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -54.1,
                "y": 15,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -48.1,
                "y": 18.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -49,
                "y": 9.9,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -45.5,
                "y": 15.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -42,
                "y": 8,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -42,
                "y": 15,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -35,
                "y": 9.9,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -38.5,
                "y": 15.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -29.9,
                "y": 15,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": -35.9,
                "y": 18.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -42,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 2
            },
            {
                "x": 64,
                "y": 22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 57,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 62.1,
                "y": 29,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 56.1,
                "y": 25.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 57,
                "y": 34.1,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 53.5,
                "y": 28.1,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 50,
                "y": 36,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 50,
                "y": 29,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 43,
                "y": 34.1,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 46.5,
                "y": 28.1,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 37.9,
                "y": 29,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 43.9,
                "y": 25.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 36,
                "y": 22,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 43,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 37.9,
                "y": 15,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 43.9,
                "y": 18.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 43,
                "y": 9.9,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 46.5,
                "y": 15.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 50,
                "y": 8,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 50,
                "y": 15,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 57,
                "y": 9.9,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 53.5,
                "y": 15.9,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 62.1,
                "y": 15,
                "color": "#0F172A",
                "importance": 2
            },
            {
                "x": 56.1,
                "y": 18.5,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 50,
                "y": 22,
                "color": "#FFFFFF",
                "importance": 2
            }
        ]
    },
    {
        "id": "laptop",
        "name": "Laptop Computer",
        "category": "Educational Technology",
        "dictionaryNumber": 45,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 140,
        "defaultHeight": 110,
        "aspectRatio": 1.27,
        "orientation": "upright, open laptop with code display and keyboard deck",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": -48,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -44,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -40,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -40,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -36,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -36,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -32,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -32,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -28,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -28,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -20,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 20,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 20,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 24,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 24,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 28,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 28,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 32,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 32,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 36,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 36,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 40,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 40,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 44,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 44,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -50,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -50,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -46,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -38,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -34,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -34,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -30,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -30,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -26,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -26,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -22,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -22,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -14,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -10,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -42,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -42,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -36,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -36,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -30,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -30,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -18,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -18,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -12,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -12,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -6,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -6,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 0,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 0,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 6,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 6,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 12,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 12,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 18,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 18,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 24,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 24,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 30,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 30,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 36,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 36,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 42,
                "y": -48,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": 42,
                "y": -8,
                "color": "#38BDF8",
                "importance": 1
            },
            {
                "x": -24,
                "y": -30,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -18,
                "y": -36,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -18,
                "y": -24,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -8,
                "y": -20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 8,
                "y": -36,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 18,
                "y": -36,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 24,
                "y": -30,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 18,
                "y": -24,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -66,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -42,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -57.7,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -36,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -49.5,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -30,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -41.2,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -33,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -18,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -24.7,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -16.5,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -6,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -8.2,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 6,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 8.3,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 12,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16.5,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 18,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 24.8,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 24,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 33,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 30,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 41.3,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 36,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 49.5,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 42,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 57.8,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 66,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 48,
                "y": -2,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -50.2,
                "y": 1.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 50.3,
                "y": 1.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -52.5,
                "y": 5.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 52.5,
                "y": 5.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -54.7,
                "y": 9.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 54.8,
                "y": 9.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -57,
                "y": 13,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 57,
                "y": 13,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -59.2,
                "y": 16.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 59.3,
                "y": 16.8,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -61.5,
                "y": 20.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 61.5,
                "y": 20.5,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -63.7,
                "y": 24.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 63.8,
                "y": 24.3,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -66,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 66,
                "y": 28,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -42,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -35,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -28,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -21,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -14,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -7,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 7,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 14,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 21,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 28,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 35,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 42,
                "y": 4,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -42,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -35,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -28,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -21,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -14,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -7,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 7,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 14,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 21,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 28,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 35,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 42,
                "y": 10,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -42,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -35,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -28,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -21,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -14,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -7,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 0,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 7,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 14,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 21,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 28,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 35,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 42,
                "y": 16,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": -16,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -16,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -12,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -12,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -8,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -8,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -4,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": -4,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 0,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 0,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 4,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 4,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 8,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 8,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 12,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 12,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 16,
                "y": 20,
                "color": "#38BDF8",
                "importance": 2
            },
            {
                "x": 16,
                "y": 26,
                "color": "#38BDF8",
                "importance": 2
            }
        ]
    },
    {
        "id": "dna-helix",
        "name": "DNA Helix",
        "category": "Science and Laboratory Equipment",
        "dictionaryNumber": 58,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 80,
        "defaultHeight": 145,
        "aspectRatio": 0.55,
        "orientation": "upright, double twisting helix with base pairs",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": -18.8,
                "y": -64,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 18.8,
                "y": -64,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -14.8,
                "y": -64,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -8.8,
                "y": -64,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -2.8,
                "y": -64,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 3.2,
                "y": -64,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 9.2,
                "y": -64,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -29.6,
                "y": -60,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 29.6,
                "y": -60,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -31.6,
                "y": -56,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 31.6,
                "y": -56,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -27.6,
                "y": -56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -21.6,
                "y": -56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -15.6,
                "y": -56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -9.6,
                "y": -56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -3.6,
                "y": -56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 2.4,
                "y": -56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 8.4,
                "y": -56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 14.4,
                "y": -56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 20.4,
                "y": -56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 26.4,
                "y": -56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -24.3,
                "y": -52,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 24.3,
                "y": -52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -9.9,
                "y": -48,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 9.9,
                "y": -48,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 7.5,
                "y": -44,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -7.5,
                "y": -44,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 22.6,
                "y": -40,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -22.6,
                "y": -40,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -18.6,
                "y": -40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -12.6,
                "y": -40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -6.6,
                "y": -40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -0.6,
                "y": -40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 5.4,
                "y": -40,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 11.4,
                "y": -40,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 17.4,
                "y": -40,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 31.1,
                "y": -36,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -31.1,
                "y": -36,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 30.4,
                "y": -32,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -30.4,
                "y": -32,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -26.4,
                "y": -32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -20.4,
                "y": -32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -14.4,
                "y": -32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -8.4,
                "y": -32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -2.4,
                "y": -32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 3.6,
                "y": -32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 9.6,
                "y": -32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 15.6,
                "y": -32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 21.6,
                "y": -32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 20.8,
                "y": -28,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -20.8,
                "y": -28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 5,
                "y": -24,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -5,
                "y": -24,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -12.2,
                "y": -20,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 12.2,
                "y": -20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -25.9,
                "y": -16,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 25.9,
                "y": -16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -21.9,
                "y": -16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -15.9,
                "y": -16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -9.9,
                "y": -16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -3.9,
                "y": -16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 2.1,
                "y": -16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 8.1,
                "y": -16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 14.1,
                "y": -16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 20.1,
                "y": -16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -31.9,
                "y": -12,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 31.9,
                "y": -12,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -28.5,
                "y": -8,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 28.5,
                "y": -8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -24.5,
                "y": -8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -18.5,
                "y": -8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -12.5,
                "y": -8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -6.5,
                "y": -8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -0.5,
                "y": -8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 5.5,
                "y": -8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 11.5,
                "y": -8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 17.5,
                "y": -8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 23.5,
                "y": -8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -16.7,
                "y": -4,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 16.7,
                "y": -4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": 0,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 0,
                "y": 0,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16.7,
                "y": 4,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -16.7,
                "y": 4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 28.5,
                "y": 8,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -28.5,
                "y": 8,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -24.5,
                "y": 8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -18.5,
                "y": 8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -12.5,
                "y": 8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -6.5,
                "y": 8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -0.5,
                "y": 8,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 5.5,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 11.5,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 17.5,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 23.5,
                "y": 8,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 31.9,
                "y": 12,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -31.9,
                "y": 12,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 25.9,
                "y": 16,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -25.9,
                "y": 16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -21.9,
                "y": 16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -15.9,
                "y": 16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -9.9,
                "y": 16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -3.9,
                "y": 16,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 2.1,
                "y": 16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 8.1,
                "y": 16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 14.1,
                "y": 16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 20.1,
                "y": 16,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 12.2,
                "y": 20,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -12.2,
                "y": 20,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -5,
                "y": 24,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 5,
                "y": 24,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -20.8,
                "y": 28,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 20.8,
                "y": 28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -30.4,
                "y": 32,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 30.4,
                "y": 32,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -26.4,
                "y": 32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -20.4,
                "y": 32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -14.4,
                "y": 32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -8.4,
                "y": 32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -2.4,
                "y": 32,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 3.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 9.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 15.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 21.6,
                "y": 32,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -31.1,
                "y": 36,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 31.1,
                "y": 36,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -22.6,
                "y": 40,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 22.6,
                "y": 40,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -18.6,
                "y": 40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -12.6,
                "y": 40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -6.6,
                "y": 40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -0.6,
                "y": 40,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 5.4,
                "y": 40,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 11.4,
                "y": 40,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 17.4,
                "y": 40,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": -7.5,
                "y": 44,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": 7.5,
                "y": 44,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 9.9,
                "y": 48,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -9.9,
                "y": 48,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 24.3,
                "y": 52,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -24.3,
                "y": 52,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 31.6,
                "y": 56,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -31.6,
                "y": 56,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -27.6,
                "y": 56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -21.6,
                "y": 56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -15.6,
                "y": 56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -9.6,
                "y": 56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -3.6,
                "y": 56,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 2.4,
                "y": 56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 8.4,
                "y": 56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 14.4,
                "y": 56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 20.4,
                "y": 56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 26.4,
                "y": 56,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 29.6,
                "y": 60,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -29.6,
                "y": 60,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 18.8,
                "y": 64,
                "color": "#2563EB",
                "importance": 2
            },
            {
                "x": -18.8,
                "y": 64,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -14.8,
                "y": 64,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -8.8,
                "y": 64,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": -2.8,
                "y": 64,
                "color": "#EF4444",
                "importance": 1
            },
            {
                "x": 3.2,
                "y": 64,
                "color": "#10B981",
                "importance": 1
            },
            {
                "x": 9.2,
                "y": 64,
                "color": "#10B981",
                "importance": 1
            }
        ]
    },
    {
        "id": "fountain-pen",
        "name": "Fountain Pen",
        "category": "Writing Instruments",
        "dictionaryNumber": 3,
        "sourceImage": "design/Vibrant Education Icon Collection.png",
        "defaultWidth": 40,
        "defaultHeight": 145,
        "aspectRatio": 0.28,
        "orientation": "upright, fountain nib at top, grip, barrel, clip and end cap",
        "preferredAnimation": "draw",
        "extractionStatus": "verified",
        "particleTargets": [
            {
                "x": 0,
                "y": -72,
                "color": "#FED65B",
                "importance": 3
            },
            {
                "x": -2,
                "y": -67.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2,
                "y": -67.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -67.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -4,
                "y": -63.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4,
                "y": -63.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -63.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -6,
                "y": -59,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 6,
                "y": -59,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -59,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -8,
                "y": -54.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 8,
                "y": -54.7,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -54.7,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -10,
                "y": -50.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 10,
                "y": -50.3,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -50.3,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": -12,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -46,
                "color": "#002045",
                "importance": 1
            },
            {
                "x": 3,
                "y": -56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 2.1,
                "y": -53.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -53,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -2.1,
                "y": -53.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -3,
                "y": -56,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -2.1,
                "y": -58.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -59,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 2.1,
                "y": -58.1,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -12,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -8,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -4,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 0,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 4,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 8,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 12,
                "y": -46,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -10,
                "y": -44,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": -44,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -39,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": -39,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -34,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": -34,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -29,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": -29,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -24,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": -24,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -19,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 10,
                "y": -19,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -10,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -2,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 6,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 10,
                "y": -18,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -11,
                "y": -18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -18,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": -18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": -12,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -12,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": -12,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": -6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": -6,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": -6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 0,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 0,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 0,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 6,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 6,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 12,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 12,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 12,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 18,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 18,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 24,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 24,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 24,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 30,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 30,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 30,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 36,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 36,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 36,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 42,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 42,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 48,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 48,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 48,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -11,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 54,
                "color": "#FFFFFF",
                "importance": 1
            },
            {
                "x": 11,
                "y": 54,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 16,
                "y": -16,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -11,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -6,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": -1,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 4,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 9,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 14,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 19,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 16,
                "y": 24,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 14,
                "y": 28,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -10,
                "y": 58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -6,
                "y": 58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": -2,
                "y": 58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 2,
                "y": 58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 6,
                "y": 58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 10,
                "y": 58,
                "color": "#FED65B",
                "importance": 2
            },
            {
                "x": 9,
                "y": 58,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 7.8,
                "y": 62,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 4.5,
                "y": 64.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": 0,
                "y": 66,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -4.5,
                "y": 64.9,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -7.8,
                "y": 62,
                "color": "#002045",
                "importance": 2
            },
            {
                "x": -9,
                "y": 58,
                "color": "#002045",
                "importance": 2
            }
        ]
    }
];

/**
 * Shape Lookup Map by ID
 */
export const EDUCATIONAL_SHAPES_MAP: Record<string, EducationalShape> = Object.fromEntries(
    EDUCATIONAL_SHAPES.map(s => [s.id, s])
);

/**
 * Active formation cycle shape IDs
 */
export const VERIFIED_FORMATION_IDS = EDUCATIONAL_SHAPES
    .filter(s => s.extractionStatus === 'verified')
    .map(s => s.id);
