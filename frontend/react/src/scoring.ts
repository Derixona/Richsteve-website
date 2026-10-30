export function gradeFor(total: number): string {
    return total >= 75 ? 'A' : total >= 65 ? 'B' : total >= 55 ? 'C' : total >= 40 ? 'D' : 'E';
}
export function scoresValid(ca: string, exam: string): boolean {
    return ca.trim() !== '' && exam.trim() !== '' && Number.isFinite(Number(ca)) && Number.isFinite(Number(exam)) && Math.abs(Number(ca) * 100 - Math.round(Number(ca) * 100)) < 1e-8 && Math.abs(Number(exam) * 100 - Math.round(Number(exam) * 100)) < 1e-8 && Number(ca) >= 0 && Number(ca) <= 30 && Number(exam) >= 0 && Number(exam) <= 70;
}
export function remarkFor(grade: string): string { return ({ A: "Excellent", B: "Very Good", C: "Good", D: "Pass", E: "Fail" } as Record<string, string>)[grade] || "—"; }
