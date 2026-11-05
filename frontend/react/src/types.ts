export interface PageData {
    ContactEmail?: string;
    Role?: "admin" | "staff" | "teacher" | "student" | "parent";
    ProfileName?: string;
    ProfileRoleLabel?: string;
    ProfileAvatar?: string;
    NeedsSetup?: boolean;
    NeedsPassword?: boolean;
    NeedsPhoto?: boolean;
    PassportExists?: boolean;
    SetupScenario?: 'A' | 'B';
    NewFeedbackCount?: number;
    Class?: string;
    Student?: {
        id: number;
        full_name: string;
        phone_number: string;
        email: string;
        reg_number: string;
        class: string;
    };
    OfficeSettingsAvailable?: boolean;
    Teacher?: {
        is_present: boolean;
        full_name: string;
        employee_number: string;
        subject: string;
        employee_role: string;
    };
    Children?: {
        ID: number;
        FullName: string;
        RegNumber: string;
        Class: string;
        AvatarPath: string;
    }[];
    SelectedChildID?: number;
    StudentName?: string;
    RegNumber?: string;
    Path: string;
    Title?: string;
    Classes?: string[];
    ActiveSession?: string;
    RegistrationOpen?: boolean;
    RegistrationUnavailable?: boolean;
    ClosedMessage?: string;
    TotalStudents?: number;
    TotalTeachers?: number;
    TotalParents?: number;
    StatisticsAvailable?: boolean;
    Categories?: {
        Value: string;
        Label: string;
    }[];
    FormStarted?: number;
    NoticeMessage?: string;
    NoticeKind?: string;
    Submitted?: boolean;
}
export const page: PageData = JSON.parse(document.getElementById('rccu-page')?.textContent || '{}');
/** General enquiries address, from the server (SCHOOL_CONTACT_EMAIL). Account recovery never uses it. */
export const contactEmail = () => page.ContactEmail || 'richsteve503@gmail.com';
export const asset = (name: string) => `/static/assets/img/${name}`;
export const href = (path: string) => {
    const [base, hash] = path.split('#');
    const [pathname, query] = (base || '/').split('?');
    const params = new URLSearchParams(query);
    params.delete('ui');
    const q = params.toString();
    return `${pathname}${q ? `?${q}` : ''}${hash ? `#${hash}` : ''}`;
};
