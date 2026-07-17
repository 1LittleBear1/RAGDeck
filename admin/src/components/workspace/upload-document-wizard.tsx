'use client';

import { useEffect, useState } from 'react';
import { CheckCircleOutlined, FileTextOutlined, UploadOutlined } from '@ant-design/icons';
import { Alert, Button, Modal, Space, Typography, Upload } from 'antd';

import {
  MAX_UPLOAD_FILE_SIZE_BYTES,
  SUPPORTED_UPLOAD_EXTENSIONS,
  UPLOAD_FILE_ACCEPT,
  validateUploadFile,
  type UploadValidationResult,
} from './upload.helpers';

const { Paragraph, Text } = Typography;

export interface UploadDocumentResult {
  document_id: number;
  job_id: number;
  status: string;
  reused?: boolean;
}

export interface UploadDocumentWizardProps {
  open: boolean;
  loading: boolean;
  result?: UploadDocumentResult | null;
  error?: unknown;
  onClose: () => void;
  onSubmit: (file: File) => void;
  onRetry: (file: File) => void;
}

export function UploadDocumentWizard({
  open,
  loading,
  result,
  error,
  onClose,
  onSubmit,
  onRetry,
}: UploadDocumentWizardProps) {
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [validation, setValidation] = useState<UploadValidationResult>(() => validateUploadFile());
  const [validationVisible, setValidationVisible] = useState(false);

  useEffect(() => {
    if (!open) {
      setSelectedFile(null);
      setValidation(validateUploadFile());
      setValidationVisible(false);
    }
  }, [open]);

  const selectFile = (file: File) => {
    setSelectedFile(file);
    setValidation(validateUploadFile(file));
    setValidationVisible(true);
    return false;
  };

  const submit = () => {
    const nextValidation = validateUploadFile(selectedFile);
    setValidation(nextValidation);
    setValidationVisible(true);
    if (!nextValidation.valid || !selectedFile) {
      return;
    }

    if (error) {
      onRetry(selectedFile);
      return;
    }

    onSubmit(selectedFile);
  };

  const close = () => {
    setSelectedFile(null);
    setValidation(validateUploadFile());
    setValidationVisible(false);
    onClose();
  };

  const hasError = Boolean(error);
  const supportedFormats = SUPPORTED_UPLOAD_EXTENSIONS.map((extension) =>
    extension.toUpperCase()
  ).join('、');

  return (
    <Modal
      destroyOnHidden
      footer={
        result ? (
          <Button onClick={close} type="primary">
            完成
          </Button>
        ) : (
          <Space>
            <Button disabled={loading} onClick={close}>
              取消
            </Button>
            <Button loading={loading} onClick={submit} type="primary">
              {hasError ? '重试上传' : '提交处理'}
            </Button>
          </Space>
        )
      }
      maskClosable={!loading}
      onCancel={close}
      open={open}
      title="上传资料"
    >
      {result ? (
        <Alert
          description="文件正在处理。处理完成后可前往检索证据预览确认入库结果；知识问答开放后再开始提问。"
          icon={<CheckCircleOutlined />}
          message="已提交处理"
          showIcon
          type="success"
        />
      ) : (
        <Space className="w-full" direction="vertical" size="middle">
          <div>
            <Paragraph className="mb-1">仅支持单个文件，格式：{supportedFormats}</Paragraph>
            <Text type="secondary">
              文件大小上限 {MAX_UPLOAD_FILE_SIZE_BYTES / 1024 / 1024}
              MB。提交成功仅代表已进入处理队列。
            </Text>
          </div>

          <Upload
            accept={UPLOAD_FILE_ACCEPT}
            beforeUpload={selectFile}
            disabled={loading}
            maxCount={1}
            multiple={false}
            showUploadList={false}
          >
            <Button disabled={loading} icon={<UploadOutlined />}>
              {selectedFile ? '重新选择文件' : '选择文件'}
            </Button>
          </Upload>

          {selectedFile ? (
            <div aria-label="待上传文件" className="rounded-lg border border-slate-200 p-3">
              <Space align="start">
                <FileTextOutlined className="mt-1 text-slate-500" />
                <div className="min-w-0">
                  <Text className="block break-all">{selectedFile.name}</Text>
                  <Text type={validation.valid ? 'success' : 'danger'}>{validation.message}</Text>
                </div>
              </Space>
            </div>
          ) : (
            <Text type={validationVisible ? 'danger' : 'secondary'}>
              {validationVisible ? validation.message : '尚未选择文件'}
            </Text>
          )}

          {hasError ? (
            <Alert
              description="所选文件已保留，请确认后重试。若问题持续，请联系管理员检查权限、配额或解析服务。"
              message="上传未完成"
              showIcon
              type="error"
            />
          ) : null}
        </Space>
      )}
    </Modal>
  );
}
