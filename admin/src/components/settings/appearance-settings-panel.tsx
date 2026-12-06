'use client';

import { useMemo, useRef, useState } from 'react';
import {
  CheckOutlined,
  DeleteOutlined,
  EyeOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import {
  Button,
  Card,
  Col,
  Row,
  Segmented,
  Select,
  Slider,
  Space,
  Switch,
  Typography,
  message,
} from 'antd';
import { THEME_MODE_OPTIONS, THEME_PAGE_SLOT_LABELS } from '@/config/workspace-theme';
import { getAllThemePhotos, useThemeStore } from '@/services/theme/theme-store';
import type { GlassTonePreference, PhotoScope, ThemePageSlot } from '@/types/theme';

const { Paragraph, Text } = Typography;

const PAGE_SLOTS: readonly ThemePageSlot[] = [
  'auth',
  'chat',
  'library',
  'integrations',
  'settings',
];

const ACCEPTED_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp']);

/**
 * 「外观与背景图库」集中设置面板：
 * 管理全站主题模式、已上传个人写真库、按页背景绑定、玻璃态与三项视觉滑块。
 */
export function AppearanceSettingsPanel() {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [uploading, setUploading] = useState(false);

  const preferences = useThemeStore((state) => state.preferences);
  const customPhotos = useThemeStore((state) => state.customPhotos);
  const analyzedMetrics = useThemeStore((state) => state.analyzedMetrics);

  const setMode = useThemeStore((state) => state.setMode);
  const setGlassTonePreference = useThemeStore((state) => state.setGlassTonePreference);
  const setPhotoScope = useThemeStore((state) => state.setPhotoScope);
  const selectPhoto = useThemeStore((state) => state.selectPhoto);
  const setBlurPx = useThemeStore((state) => state.setBlurPx);
  const setVeilOpacity = useThemeStore((state) => state.setVeilOpacity);
  const setCardOpacity = useThemeStore((state) => state.setCardOpacity);
  const setEnablePhotoInAdvanced = useThemeStore((state) => state.setEnablePhotoInAdvanced);
  const toggleZenPeek = useThemeStore((state) => state.toggleZenPeek);
  const uploadPhoto = useThemeStore((state) => state.uploadPhoto);
  const removeCustomPhoto = useThemeStore((state) => state.removeCustomPhoto);
  const resetPreferences = useThemeStore((state) => state.resetPreferences);

  const allPhotos = useMemo(
    () => getAllThemePhotos(customPhotos, analyzedMetrics),
    [analyzedMetrics, customPhotos]
  );

  const handleUpload = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) {
      return;
    }
    if (file.type && !ACCEPTED_TYPES.has(file.type)) {
      message.warning('仅支持 JPG、PNG 或 WebP 格式的照片');
      return;
    }
    setUploading(true);
    try {
      const saved = await uploadPhoto(file, 'settings');
      message.success(`已将「${saved.name}」加入本地写真库`);
    } catch {
      message.error('上传照片失败，请重试');
    } finally {
      setUploading(false);
      if (fileInputRef.current) {
        fileInputRef.current.value = '';
      }
    }
  };

  return (
    <Space direction="vertical" size={20} className="w-full">
      <Card
        className="workspace-glass workspace-glass--standard rounded-2xl"
        title="默认视觉主题"
        extra={
          <Space>
            {preferences.mode === 'photo' ? (
              <Button icon={<EyeOutlined />} size="small" onClick={toggleZenPeek}>
                赏图预览
              </Button>
            ) : null}
            <Button
              icon={<ReloadOutlined />}
              size="small"
              onClick={() => {
                resetPreferences();
                message.success('已恢复默认外观设置');
              }}
            >
              恢复默认
            </Button>
          </Space>
        }
      >
        <div
          className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4"
          role="radiogroup"
          aria-label="默认视觉主题选择"
        >
          {THEME_MODE_OPTIONS.map((item) => {
            const selected = preferences.mode === item.mode;
            return (
              <button
                key={item.mode}
                type="button"
                role="radio"
                aria-checked={selected}
                className={`theme-mode-card p-3 ${selected ? 'theme-mode-card--selected' : ''}`}
                onClick={() => setMode(item.mode)}
              >
                <span aria-hidden="true" className={`theme-mode-swatch ${item.previewClass}`} />
                <span className="min-w-0 flex-1 text-left">
                  <span className="block text-sm font-semibold">{item.label}</span>
                  <span className="block text-xs opacity-70">{item.shortDesc}</span>
                </span>
                {selected ? <CheckOutlined className="text-blue-500" aria-hidden /> : null}
              </button>
            );
          })}
        </div>
      </Card>

      <Row gutter={[20, 20]}>
        <Col xs={24} lg={14}>
          <Card
            className="workspace-glass workspace-glass--standard h-full rounded-2xl"
            title={`个人写真图库（已上传 ${customPhotos.length} 张 · 内置 ${allPhotos.length - customPhotos.length} 张）`}
            extra={
              <Button
                type="primary"
                size="small"
                icon={<PlusOutlined />}
                loading={uploading}
                onClick={() => fileInputRef.current?.click()}
              >
                上传我的照片
              </Button>
            }
          >
            <input
              ref={fileInputRef}
              aria-label="上传个人写真到图库"
              accept="image/jpeg,image/png,image/webp"
              className="hidden"
              type="file"
              onChange={(event) => void handleUpload(event.target.files)}
            />

            <Paragraph type="secondary" className="mb-4 text-xs">
              上传的照片会在本地浏览器自动压缩为高清 WebP 并移除 EXIF，保存在 IndexedDB
              中，无需重新打包或上传到服务器。
            </Paragraph>

            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              {allPhotos.map((photo) => {
                const isUnifiedSelected =
                  preferences.photoScope === 'unified' && preferences.unifiedPhotoId === photo.id;
                return (
                  <div
                    key={photo.id}
                    className={`theme-photo-tile h-24 ${isUnifiedSelected ? 'theme-photo-tile--selected' : ''}`}
                  >
                    <button
                      type="button"
                      className="h-full w-full text-left"
                      onClick={() => {
                        selectPhoto(photo.id, 'settings');
                        message.success(`已切换背景为「${photo.name}」`);
                      }}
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
                        <span>{photo.metrics.tone === 'dark' ? '暗调' : '亮调'}</span>
                      </div>
                    </button>

                    {photo.source === 'custom' ? (
                      <button
                        type="button"
                        aria-label={`移除写真 ${photo.name}`}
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
          </Card>
        </Col>

        <Col xs={24} lg={10}>
          <Card
            className="workspace-glass workspace-glass--standard h-full rounded-2xl"
            title="玻璃态与背景参数"
          >
            <Space direction="vertical" size={16} className="w-full">
              <div className="flex items-center justify-between gap-2">
                <Text strong className="text-sm">
                  背景作用域
                </Text>
                <Segmented<PhotoScope>
                  size="small"
                  value={preferences.photoScope}
                  options={[
                    { label: '按页绑定', value: 'per-page' },
                    { label: '全站统一', value: 'unified' },
                  ]}
                  onChange={(value) => setPhotoScope(value)}
                />
              </div>

              {preferences.photoScope === 'per-page' ? (
                <div className="space-y-2 rounded-xl border border-slate-300/45 p-3">
                  <Text type="secondary" className="block text-xs">
                    为每个页面单独指定喜欢的写真：
                  </Text>
                  {PAGE_SLOTS.map((slot) => (
                    <div key={slot} className="flex items-center justify-between gap-3">
                      <Text className="shrink-0 text-xs">{THEME_PAGE_SLOT_LABELS[slot]}</Text>
                      <Select
                        aria-label={`${THEME_PAGE_SLOT_LABELS[slot]}背景`}
                        className="w-44"
                        size="small"
                        value={preferences.pagePhotoIds[slot]}
                        options={allPhotos.map((photo) => ({
                          label: photo.name,
                          value: photo.id,
                        }))}
                        onChange={(photoId) => selectPhoto(photoId, slot)}
                      />
                    </div>
                  ))}
                </div>
              ) : null}

              <div>
                <Text strong className="mb-1.5 block text-sm">
                  玻璃态明暗适配
                </Text>
                <Segmented<GlassTonePreference>
                  block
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

              <div>
                <div className="flex justify-between text-xs">
                  <span>背景虚化程度</span>
                  <Text type="secondary">{preferences.blurPx}px</Text>
                </div>
                <Slider min={0} max={24} value={preferences.blurPx} onChange={setBlurPx} />
              </div>

              <div>
                <div className="flex justify-between text-xs">
                  <span>护眼遮罩强度</span>
                  <Text type="secondary">{Math.round(preferences.veilOpacity * 100)}%</Text>
                </div>
                <Slider
                  min={5}
                  max={65}
                  value={Math.round(preferences.veilOpacity * 100)}
                  onChange={(val) => setVeilOpacity(val / 100)}
                />
              </div>

              <div>
                <div className="flex justify-between text-xs">
                  <span>前景卡片不透明度</span>
                  <Text type="secondary">{Math.round(preferences.cardOpacity * 100)}%</Text>
                </div>
                <Slider
                  min={55}
                  max={96}
                  value={Math.round(preferences.cardOpacity * 100)}
                  onChange={(val) => setCardOpacity(val / 100)}
                />
              </div>

              <div className="flex items-center justify-between border-t border-slate-300/40 pt-3">
                <div>
                  <Text strong className="block text-sm">
                    专业控制台延续写真背景
                  </Text>
                  <Text type="secondary" className="text-xs">
                    关闭时，切入专业控制台会自动使用高可读浅色底色
                  </Text>
                </div>
                <Switch
                  checked={preferences.enablePhotoInAdvanced}
                  onChange={setEnablePhotoInAdvanced}
                />
              </div>
            </Space>
          </Card>
        </Col>
      </Row>
    </Space>
  );
}
