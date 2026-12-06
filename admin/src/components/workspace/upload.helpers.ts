export const SUPPORTED_UPLOAD_EXTENSIONS = [
  'pdf',
  'txt',
  'md',
  'markdown',
  'docx',
  'html',
  'htm',
] as const;

// 单文件上传上限（50MB），与后端知识库上传接口和解析服务对齐。
export const MAX_UPLOAD_FILE_SIZE_BYTES = 50 * 1024 * 1024;

export const UPLOAD_FILE_ACCEPT = SUPPORTED_UPLOAD_EXTENSIONS.map(
  (extension) => `.${extension}`
).join(',');

export type UploadValidationCode = 'missing_file' | 'unsupported_extension' | 'file_too_large';

export type UploadValidationResult =
  { valid: true; message: string } | { valid: false; code: UploadValidationCode; message: string };

export function getUploadExtension(fileName: string): string {
  const extensionSeparator = fileName.lastIndexOf('.');
  if (extensionSeparator <= 0 || extensionSeparator === fileName.length - 1) {
    return '';
  }

  return fileName.slice(extensionSeparator + 1).toLowerCase();
}

export function validateUploadFile(file?: File | null): UploadValidationResult {
  if (!file) {
    return {
      valid: false,
      code: 'missing_file',
      message: '请先选择一个文件。',
    };
  }

  const extension = getUploadExtension(file.name);
  if (!SUPPORTED_UPLOAD_EXTENSIONS.some((supported) => supported === extension)) {
    return {
      valid: false,
      code: 'unsupported_extension',
      message: `不支持该文件格式，请选择 ${SUPPORTED_UPLOAD_EXTENSIONS.join('、')} 文件。`,
    };
  }

  if (file.size > MAX_UPLOAD_FILE_SIZE_BYTES) {
    return {
      valid: false,
      code: 'file_too_large',
      message: '文件不能超过 50MB。',
    };
  }

  return {
    valid: true,
    message: '文件校验通过，可以提交处理。',
  };
}
