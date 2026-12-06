'use client';

import { useMemo, useRef, useState, type DragEvent, type MouseEvent } from 'react';
import {
  BgColorsOutlined,
  CheckOutlined,
  DeleteOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import { Button, Popover, Segmented, Slider, Switch, Tooltip, Typography, message } from 'antd';
import { THEME_MODE_OPTIONS, THEME_PAGE_SLOT_LABELS } from '@/config/workspace-theme';
import { getAllThemePhotos, resolveActivePhoto, useThemeStore } from '@/services/theme/theme-store';
import type { GlassTonePreference, PhotoScope, ThemePageSlot } from '@/types/theme';

const { Text } = Typography;

export interface ThemeStudioPopoverProps {
  pageSlot: ThemePageSlot;
  showAdvancedToggle?: boolean;
  compactTrigger?: boolean;
  triggerClassName?: string;
}

const ACCEPTED_IMAGE_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp']);
const MAX_UPLOAD_BYTES = 20 * 1024 * 1024;

/**
 * 全站通用的「主题与背景」一键切换浮层，支持：
 * - 四套主题一键切换（个人写真 / 纯净白 / 极客暗夜 / 柔光渐变）
 * - 内置预设图 + IndexedDB 本地上传写真管理 + 全站/按页绑定作用域
 * - 自动明暗玻璃态切换 + 虚化/遮罩/通透度三滑块 + 可点击/拖拽焦点锚点
 */
export function ThemeStudioPopover({
  pageSlot,
  showAdvancedToggle = true,
  compactTrigger = false,
  triggerClassName,
}: ThemeStudioPopoverProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [open, setOpen] = useState(false);
  const [draggingFile, setDraggingFile] = useState(false);
  const [draggingFocal, setDraggingFocal] = useState(false);

  const preferences = useThemeStore((state) => state.preferences);
  const customPhotos = useThemeStore((state) => state.customPhotos);
  const analyzedMetrics = useThemeStore((state) => state.analyzedMetrics);
  const uploadingPhoto = useThemeStore((state) => state.uploadingPhoto);

  const setMode = useThemeStore((state) => state.setMode);
  const setGlassTonePreference = useThemeStore((state) => state.setGlassTonePreference);
  const setPhotoScope = useThemeStore((state) => state.setPhotoScope);
  const selectPhoto = useThemeStore((state) => state.selectPhoto);
  const setBlurPx = useThemeStore((state) => state.setBlurPx);
  const setVeilOpacity = useThemeStore((state) => state.setVeilOpacity);
  const setCardOpacity = useThemeStore((state) => state.setCardOpacity);
  const setFocalPoint = useThemeStore((state) => state.setFocalPoint);
  const setEnablePhotoInAdvanced = useThemeStore((state) => state.setEnablePhotoInAdvanced);
  const uploadPhoto = useThemeStore((state) => state.uploadPhoto);
  const removeCustomPhoto = useThemeStore((state) => state.removeCustomPhoto);
  const resetPreferences = useThemeStore((state) => state.resetPreferences);

  const allPhotos = useMemo(
    () => getAllThemePhotos(customPhotos, analyzedMetrics),
    [analyzedMetrics, customPhotos]
  );

  const activePhoto = useMemo(
    () => resolveActivePhoto(preferences, customPhotos, analyzedMetrics, pageSlot),
    [analyzedMetrics, customPhotos, pageSlot, preferences]
  );

  const handleUploadFiles = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) {
      return;
    }

    if (file.type && !ACCEPTED_IMAGE_TYPES.has(file.type)) {
      message.warning('仅支持 JPG、PNG 或 WebP 格式的照片');
      return;
    }

    if (file.size > MAX_UPLOAD_BYTES) {
      message.warning('单张照片请控制在 20MB 以内');
      return;
    }

    try {
      const saved = await uploadPhoto(file, pageSlot);
      message.success(`已添加「${saved.name}」并设为当前背景`);
    } catch {
      message.error('上传照片失败，请更换图片后重试');
    } finally {
      if (fileInputRef.current) {
        fileInputRef.current.value = '';
      }
    }
  };

  const handleDrop = (event: DragEvent<HTMLButtonElement>) => {
    event.preventDefault();
    setDraggingFile(false);
    void handleUploadFiles(event.dataTransfer.files);
  };

  const updateFocalFromPointer = (event: MouseEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) {
      return;
    }
    const x = Math.round(
      Math.max(0, Math.min(100, ((event.clientX - rect.left) / rect.width) * 100))
    );
    const y = Math.round(
      Math.max(0, Math.min(100, ((event.clientY - rect.top) / rect.height) * 100))
    );
    setFocalPoint({ x, y });
  };

  const studioContent = (
    <div className="theme-studio-panel max-h-[calc(100vh-104px)] w-[328px] space-y-3 overflow-y-auto pr-1 sm:w-[376px]">
      <div className="flex items-center justify-between">
        <div>
          <div className="text-sm font-semibold">主题与背景</div>
          <Text type="secondary" className="text-xs">
            随时切换清爽学习态或个人写真氛围
          </Text>
        </div>
        <Tooltip title="恢复默认设置">
          <Button
            aria-label="恢复默认主题设置"
            icon={<ReloadOutlined />}
            size="small"
            type="text"
            onClick={() => {
              resetPreferences();
              message.success('已恢复默认视觉配置');
            }}
          >
            重置
          </Button>
        </Tooltip>
      </div>

      {/* 四套主题模式 */}
      <div aria-label="主题模式选择" className="grid grid-cols-2 gap-2" role="radiogroup">
        {THEME_MODE_OPTIONS.map((item) => {
          const selected = preferences.mode === item.mode;
          return (
            <button
              key={item.mode}
              type="button"
              role="radio"
              aria-checked={selected}
              className={`theme-mode-card ${selected ? 'theme-mode-card--selected' : ''}`}
              onClick={() => setMode(item.mode)}
            >
              <span aria-hidden="true" className={`theme-mode-swatch ${item.previewClass}`} />
              <span className="min-w-0 flex-1 text-left">
                <span className="block truncate text-xs font-semibold">{item.label}</span>
                <span className="block truncate text-[11px] opacity-70">{item.shortDesc}</span>
              </span>
              {selected ? <CheckOutlined className="text-xs text-blue-500" aria-hidden /> : null}
            </button>
          );
        })}
      </div>

      {preferences.mode === 'photo' ? (
        <div className="space-y-3.5 border-t border-slate-200/60 pt-3">
          {/* 作用域切换 */}
          <div className="flex items-center justify-between gap-2">
            <div>
              <div className="text-xs font-medium">写真图库</div>
              <Text type="secondary" className="text-[11px]">
                {preferences.photoScope === 'unified'
                  ? '当前：全站统一背景'
                  : `当前页：${THEME_PAGE_SLOT_LABELS[pageSlot]}`}
              </Text>
            </div>
            <Segmented<PhotoScope>
              aria-label="写真作用域"
              size="small"
              value={preferences.photoScope}
              options={[
                { label: '按页绑定', value: 'per-page' },
                { label: '全站统一', value: 'unified' },
              ]}
              onChange={(value) => setPhotoScope(value)}
            />
          </div>

          {/* 隐藏文件选择框 */}
          <input
            ref={fileInputRef}
            aria-label="上传我的照片"
            accept="image/jpeg,image/png,image/webp"
            className="hidden"
            type="file"
            onChange={(event) => void handleUploadFiles(event.target.files)}
          />

          {/* 缩略图网格 + 本地上传入口 */}
          <div className="grid grid-cols-3 gap-2">
            <button
              type="button"
              disabled={uploadingPhoto}
              className={`theme-photo-upload-tile ${draggingFile ? 'theme-photo-upload-tile--drag' : ''}`}
              onClick={() => fileInputRef.current?.click()}
              onDragLeave={() => setDraggingFile(false)}
              onDragOver={(event) => {
                event.preventDefault();
                setDraggingFile(true);
              }}
              onDrop={handleDrop}
            >
              <PlusOutlined className="text-base" aria-hidden />
              <span className="text-[11px] font-medium">
                {uploadingPhoto ? '处理中…' : '上传照片'}
              </span>
            </button>

            {allPhotos.map((photo) => {
              const isSelected = activePhoto.id === photo.id;
              return (
                <div
                  key={photo.id}
                  className={`theme-photo-tile ${isSelected ? 'theme-photo-tile--selected' : ''}`}
                >
                  <button
                    type="button"
                    aria-label={`选择背景 ${photo.name}`}
                    aria-pressed={isSelected}
                    className="h-full w-full text-left"
                    onClick={() => selectPhoto(photo.id, pageSlot)}
                  >
                    <div
                      className="h-full w-full bg-cover bg-center"
                      style={{
                        backgroundImage: photo.url
                          ? `url("${photo.url}")`
                          : photo.metrics.baseGradient,
                      }}
                    />
                    <div className="theme-photo-tile__label">
                      <span className="truncate">{photo.name}</span>
                      <span className="shrink-0 opacity-80">
                        {photo.metrics.tone === 'dark' ? '暗' : '亮'}
                      </span>
                    </div>
                  </button>

                  {photo.source === 'custom' ? (
                    <button
                      type="button"
                      aria-label={`删除照片 ${photo.name}`}
                      className="theme-photo-tile__delete"
                      onClick={(event) => {
                        event.stopPropagation();
                        void removeCustomPhoto(photo.id).then(() => {
                          message.success(`已移除「${photo.name}」`);
                        });
                      }}
                    >
                      <DeleteOutlined aria-hidden />
                    </button>
                  ) : null}
                </div>
              );
            })}
          </div>

          {/* 玻璃态明暗适配 */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium">玻璃态适配</span>
              <Text type="secondary" className="text-[11px]">
                当前图片识别为{activePhoto.metrics.tone === 'dark' ? '暗色调' : '浅色调'}
              </Text>
            </div>
            <Segmented<GlassTonePreference>
              block
              aria-label="玻璃态明暗适配"
              size="small"
              value={preferences.glassTonePreference}
              options={[
                { label: '自动感知', value: 'auto' },
                { label: '浅色玻璃', value: 'light' },
                { label: '深色玻璃', value: 'dark' },
              ]}
              onChange={(value) => setGlassTonePreference(value)}
            />
          </div>

          {/* 三个直观滑块 */}
          <div className="space-y-2">
            <div>
              <div className="flex items-center justify-between text-xs">
                <span>虚化程度</span>
                <Text type="secondary">{preferences.blurPx}px</Text>
              </div>
              <Slider
                aria-label="虚化程度"
                min={0}
                max={24}
                step={1}
                tooltip={{ formatter: (val) => `${val ?? 0}px` }}
                value={preferences.blurPx}
                onChange={(val) => setBlurPx(val)}
              />
            </div>

            <div>
              <div className="flex items-center justify-between text-xs">
                <span>护眼遮罩</span>
                <Text type="secondary">{Math.round(preferences.veilOpacity * 100)}%</Text>
              </div>
              <Slider
                aria-label="护眼遮罩"
                min={5}
                max={65}
                step={1}
                tooltip={{ formatter: (val) => `${val ?? 0}%` }}
                value={Math.round(preferences.veilOpacity * 100)}
                onChange={(val) => setVeilOpacity(val / 100)}
              />
            </div>

            <div>
              <div className="flex items-center justify-between text-xs">
                <span>卡片通透度</span>
                <Text type="secondary">{Math.round(preferences.cardOpacity * 100)}%</Text>
              </div>
              <Slider
                aria-label="卡片通透度"
                min={55}
                max={96}
                step={1}
                tooltip={{ formatter: (val) => `${val ?? 0}%` }}
                value={Math.round(preferences.cardOpacity * 100)}
                onChange={(val) => setCardOpacity(val / 100)}
              />
            </div>
          </div>

          {/* 构图焦点锚点 */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium">
                画面焦点（{preferences.focalPoint.x}% · {preferences.focalPoint.y}%）
              </span>
              <button
                type="button"
                className="text-[11px] text-blue-500 hover:underline"
                onClick={() => setFocalPoint({ x: 50, y: 25 })}
              >
                居中偏上
              </button>
            </div>
            <div
              aria-label="拖拽调节画面焦点"
              className="theme-focal-pad"
              role="presentation"
              style={{
                backgroundImage: activePhoto.url
                  ? `url("${activePhoto.url}")`
                  : activePhoto.metrics.baseGradient,
              }}
              onClick={updateFocalFromPointer}
              onMouseDown={(event) => {
                setDraggingFocal(true);
                updateFocalFromPointer(event);
              }}
              onMouseLeave={() => setDraggingFocal(false)}
              onMouseMove={(event) => {
                if (draggingFocal) {
                  updateFocalFromPointer(event);
                }
              }}
              onMouseUp={() => setDraggingFocal(false)}
            >
              <span
                className="theme-focal-dot"
                style={{
                  left: `${preferences.focalPoint.x}%`,
                  top: `${preferences.focalPoint.y}%`,
                }}
              />
            </div>
          </div>

          {/* 专业模式延续背景开关 */}
          {showAdvancedToggle ? (
            <div className="flex items-center justify-between border-t border-slate-200/60 pt-2.5 text-xs">
              <span>专业控制台延续写真背景</span>
              <Switch
                aria-label="专业控制台延续写真背景"
                checked={preferences.enablePhotoInAdvanced}
                size="small"
                onChange={(checked) => setEnablePhotoInAdvanced(checked)}
              />
            </div>
          ) : null}
        </div>
      ) : null}

      <div className="flex items-center justify-between border-t border-slate-200/60 pt-2 text-[11px] opacity-70">
        <span>设置自动保存在当前浏览器</span>
        <span>快捷键 Alt+H 赏图</span>
      </div>
    </div>
  );

  return (
    <Popover
      content={studioContent}
      open={open}
      placement="bottomRight"
      trigger="click"
      overlayClassName="theme-studio-popover"
      onOpenChange={setOpen}
    >
      <Button
        aria-label="主题与背景"
        className={triggerClassName}
        icon={<BgColorsOutlined />}
        size="middle"
      >
        {compactTrigger ? null : '主题'}
      </Button>
    </Popover>
  );
}
