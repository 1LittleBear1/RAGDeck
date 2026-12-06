import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { UploadDocumentWizard } from '@/components/workspace/upload-document-wizard';
import {
  MAX_UPLOAD_FILE_SIZE_BYTES,
  SUPPORTED_UPLOAD_EXTENSIONS,
} from '@/components/workspace/upload.helpers';

function renderWizard(overrides: Partial<React.ComponentProps<typeof UploadDocumentWizard>> = {}) {
  const props: React.ComponentProps<typeof UploadDocumentWizard> = {
    open: true,
    loading: false,
    onClose: vi.fn(),
    onRetry: vi.fn(),
    onSubmit: vi.fn(),
    ...overrides,
  };
  const view = render(<UploadDocumentWizard {...props} />);

  return { ...view, props };
}

function getFileInput() {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]');
  if (!input) {
    throw new Error('未找到文件选择控件');
  }

  return input;
}

describe('UploadDocumentWizard', () => {
  it.each(SUPPORTED_UPLOAD_EXTENSIONS)('支持真实格式 .%s', async (extension) => {
    const user = userEvent.setup();
    renderWizard();
    const input = getFileInput();
    const file = new File(['document'], `知识资料.${extension}`);

    await user.upload(input, file);

    expect(screen.getByText(`知识资料.${extension}`)).toBeInTheDocument();
    expect(screen.getByText('文件校验通过，可以提交处理。')).toBeInTheDocument();
  });

  it('不支持格式在选择和提交时均被阻止', async () => {
    const user = userEvent.setup({ applyAccept: false });
    const onSubmit = vi.fn();
    renderWizard({ onSubmit });
    const input = getFileInput();

    await user.upload(input, new File(['malware'], '危险脚本.exe'));
    expect(screen.getByText('危险脚本.exe')).toBeInTheDocument();
    expect(screen.getByText(/不支持该文件格式/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: '提交处理' }));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('未选择文件时阻止提交并展示校验结果', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    renderWizard({ onSubmit });

    await user.click(screen.getByRole('button', { name: '提交处理' }));

    expect(screen.getByText('请先选择一个文件。')).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('允许上传 28MB 的大 PDF 文档', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    renderWizard({ onSubmit });
    const input = getFileInput();
    const file = new File(['large-manual'], 'DJI_Mini_4_Pro_User_Manual.pdf');
    Object.defineProperty(file, 'size', { value: 28 * 1024 * 1024 });

    await user.upload(input, file);
    expect(screen.getByText('文件校验通过，可以提交处理。')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '提交处理' }));
    expect(onSubmit).toHaveBeenCalledWith(file);
  });

  it('超过 50MB 的文件不能提交', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    renderWizard({ onSubmit });
    const input = getFileInput();
    const file = new File(['large'], 'large.pdf');
    Object.defineProperty(file, 'size', { value: MAX_UPLOAD_FILE_SIZE_BYTES + 1 });

    await user.upload(input, file);
    expect(screen.getByText('文件不能超过 50MB。')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '提交处理' }));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('上传成功只说明已提交且正在处理', () => {
    renderWizard({
      result: { document_id: 1, job_id: 2, status: 'pending' },
    });

    expect(screen.getByText('已提交处理')).toBeInTheDocument();
    expect(screen.getByText(/文件正在处理/)).toBeInTheDocument();
    expect(screen.getByText(/检索证据预览/)).toBeInTheDocument();
    expect(screen.queryByText(/已可提问/)).not.toBeInTheDocument();
  });

  it('API 失败后保留所选文件并允许重试', async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    const { rerender, props } = renderWizard({ onRetry });
    const input = getFileInput();
    const file = new File(['safe content'], 'guide.md');

    await user.upload(input, file);
    rerender(<UploadDocumentWizard {...props} error={new Error('request failed')} />);

    expect(screen.getByText('guide.md')).toBeInTheDocument();
    expect(screen.getByText('上传未完成')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '重试上传' }));
    expect(onRetry).toHaveBeenCalledWith(file);
  });

  it('错误区不泄露文件内容、堆栈或原始错误', async () => {
    const user = userEvent.setup();
    const { rerender, props } = renderWizard();
    const input = getFileInput();
    const secretContent = 'secret-token-value';

    await user.upload(input, new File([secretContent], 'private.txt'));
    rerender(
      <UploadDocumentWizard
        {...props}
        error={new Error('Error: secret-token-value at /srv/parser.go:88')}
      />
    );

    expect(
      screen.queryByText(/secret-token-value|parser\.go|request failed/)
    ).not.toBeInTheDocument();
    expect(screen.getByText('private.txt')).toBeInTheDocument();
  });

  it('单文件约束会用后选文件替换先选文件', async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    renderWizard({ onSubmit });
    const input = getFileInput();
    const firstFile = new File(['first'], 'first.pdf');
    const secondFile = new File(['second'], 'second.docx');

    await user.upload(input, firstFile);
    await user.upload(getFileInput(), secondFile);

    expect(screen.queryByText('first.pdf')).not.toBeInTheDocument();
    expect(screen.getByText('second.docx')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '提交处理' }));
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onSubmit).toHaveBeenCalledWith(secondFile);
  });
});
