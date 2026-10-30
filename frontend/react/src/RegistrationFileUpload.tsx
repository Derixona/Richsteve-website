import { useState, useRef, type DragEvent, type ChangeEvent } from 'react';

export interface RegistrationFileUploadProps {
    id: string;
    name: string;
    heading: string;
    subtext: string;
    dropText: string;
    maxSizeNotice?: string;
    browseText?: string;
    accept: string;
    maxSizeBytes: number;
    file: File | null;
    previewUrl: string;
    fileType: 'image' | 'pdf' | '';
    onFileChange: (file: File | null) => void;
    onError: (msg: string) => void;
    replaceText?: string;
    removeText?: string;
    required?: boolean;
    inputRef?: React.RefObject<HTMLInputElement | null>;
}

/**
 * RegistrationFileUpload implements Phase 24.4 Modern File Upload UI:
 * - Reference image matching: compact, rounded light-blue outer card (#EEF4FF)
 * - White inner card with centered heading and format subtext
 * - Dashed drop zone with centered upload icon, instructions, and Browse Files button
 * - Native HTML5 drag-and-drop with highlight on dragover
 * - Strict type and file size validation
 * - Square 1:1 preview container visible ONLY after successful upload
 * - Image contain fitting and PDF document cards with replace/remove controls
 */
export function RegistrationFileUpload({
    id,
    name,
    heading,
    subtext,
    dropText,
    maxSizeNotice,
    browseText = 'Browse Files',
    accept,
    maxSizeBytes,
    file,
    previewUrl,
    fileType,
    onFileChange,
    onError,
    replaceText = 'Replace File',
    removeText = 'Remove File',
    required = false,
    inputRef: externalRef,
}: RegistrationFileUploadProps) {
    const [isDragOver, setIsDragOver] = useState(false);
    const internalRef = useRef<HTMLInputElement>(null);
    const fileInput = externalRef || internalRef;

    const validateAndProcessFile = (selected: File) => {
        // Validate file size
        if (selected.size > maxSizeBytes) {
            const maxMB = (maxSizeBytes / (1024 * 1024)).toFixed(0);
            onError(`File exceeds the maximum allowed size of ${maxMB} MB.`);
            return false;
        }

        // Validate file type
        const acceptedTypes = accept.split(',').map(s => s.trim().toLowerCase());
        const fileExt = '.' + selected.name.split('.').pop()?.toLowerCase();
        const fileMime = selected.type.toLowerCase();

        const isMatch = acceptedTypes.some(type => {
            if (type.startsWith('.')) {
                return fileExt === type;
            }
            if (type.endsWith('/*')) {
                const prefix = type.replace('/*', '');
                return fileMime.startsWith(prefix);
            }
            return fileMime === type;
        });

        if (!isMatch) {
            onError(`Invalid file format. Please upload a file matching: ${accept}`);
            return false;
        }

        onError('');
        onFileChange(selected);
        return true;
    };

    const handleDragOver = (e: DragEvent<HTMLDivElement>) => {
        e.preventDefault();
        e.stopPropagation();
        if (!isDragOver) setIsDragOver(true);
    };

    const handleDragLeave = (e: DragEvent<HTMLDivElement>) => {
        e.preventDefault();
        e.stopPropagation();
        setIsDragOver(false);
    };

    const handleDrop = (e: DragEvent<HTMLDivElement>) => {
        e.preventDefault();
        e.stopPropagation();
        setIsDragOver(false);

        if (e.dataTransfer.files && e.dataTransfer.files.length > 0) {
            const droppedFile = e.dataTransfer.files[0];
            const ok = validateAndProcessFile(droppedFile);
            if (ok && fileInput.current) {
                try {
                    const dt = new DataTransfer();
                    dt.items.add(droppedFile);
                    fileInput.current.files = dt.files;
                } catch {
                    // Safe fallback
                }
            }
        }
    };

    const handleInputChange = (e: ChangeEvent<HTMLInputElement>) => {
        const chosen = e.target.files?.[0];
        if (chosen) {
            const ok = validateAndProcessFile(chosen);
            if (!ok) {
                e.target.value = '';
                onFileChange(null);
            }
        }
    };

    const handleRemove = () => {
        onFileChange(null);
        if (fileInput.current) {
            fileInput.current.value = '';
        }
        onError('');
    };

    return (
        <div className="upload-component-wrap">
            {/* Hidden native input */}
            <input
                id={id}
                ref={fileInput as React.RefObject<HTMLInputElement>}
                name={name}
                type="file"
                accept={accept}
                required={required && !file}
                style={{ display: 'none' }}
                onChange={handleInputChange}
            />

            {/* Upload Card: Rendered before upload */}
            {!file && (
                <div className="upload-card-outer">
                    <div className="upload-card-inner">
                        <div className="upload-card-header">
                            <h4 className="upload-heading">{heading}</h4>
                            <p className="upload-subtext">{subtext}</p>
                        </div>

                        <div
                            className={`upload-dropzone ${isDragOver ? 'is-drag-over' : ''}`}
                            onDragOver={handleDragOver}
                            onDragLeave={handleDragLeave}
                            onDrop={handleDrop}
                            onClick={() => fileInput.current?.click()}
                            role="button"
                            tabIndex={0}
                            onKeyDown={e => {
                                if (e.key === 'Enter' || e.key === ' ') {
                                    e.preventDefault();
                                    fileInput.current?.click();
                                }
                            }}
                            aria-label={`${heading}. Drag and drop files here, or press enter to browse files.`}
                        >
                            {/* Stylized Tray with Upward Arrow Icon matching Reference */}
                            <div className="upload-icon-circle" aria-hidden="true">
                                <svg
                                    width="36"
                                    height="36"
                                    viewBox="0 0 24 24"
                                    fill="none"
                                    stroke="currentColor"
                                    strokeWidth="2"
                                    strokeLinecap="round"
                                    strokeLinejoin="round"
                                >
                                    <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
                                    <polyline points="7 9 12 4 17 9" />
                                    <line x1="12" y1="4" x2="12" y2="16" />
                                </svg>
                            </div>

                            <p className="upload-instruction">
                                {dropText}
                                {maxSizeNotice && <span className="upload-max-size">{maxSizeNotice}</span>}
                            </p>

                            <button
                                type="button"
                                className="upload-browse-btn"
                                onClick={e => {
                                    e.stopPropagation();
                                    fileInput.current?.click();
                                }}
                            >
                                {browseText}
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {/* PREVIEW: ONLY visible AFTER file is uploaded (aspect-ratio 1:1) */}
            {file && previewUrl && (
                <div className="upload-preview-container">
                    <div className={name === 'avatar' ? 'passport-preview' : 'result-preview'}>
                        {fileType === 'image' ? (
                            <img src={previewUrl} alt={`${heading} preview`} />
                        ) : (
                            <div className="pdf-card-preview">
                                <span className="pdf-badge">PDF Document</span>
                                <span className="pdf-filename" title={file.name}>{file.name}</span>
                                <span className="status-success" style={{ fontSize: '0.78rem' }}>✓ Uploaded successfully</span>
                                <a
                                    className="button secondary"
                                    href={previewUrl}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    style={{ padding: '6px 12px', minHeight: '32px', fontSize: '0.8rem' }}
                                >
                                    View Document
                                </a>
                            </div>
                        )}
                    </div>

                    <div className="upload-meta-row">
                        <span className="status-success">✓ Uploaded successfully</span>
                        <small>{file.name} ({(file.size / 1024).toFixed(0)} KB)</small>
                        <div className="actions" style={{ marginTop: '8px' }}>
                            <button
                                type="button"
                                className="secondary"
                                onClick={() => fileInput.current?.click()}
                            >
                                {replaceText}
                            </button>
                            <button
                                type="button"
                                className="secondary"
                                onClick={handleRemove}
                            >
                                {removeText}
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

