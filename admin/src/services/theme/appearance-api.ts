import apiClient from '@/services/api/client';
import type { ThemePreferences, UserAppearanceContract } from '@/types/theme';

/** 后端多端外观偏好同步契约端点（后端未实现时前端自动降级为纯本地存储）。 */
export const USER_APPEARANCE_ENDPOINT = '/v1/user/appearance';

export function toAppearanceContract(preferences: ThemePreferences): UserAppearanceContract {
  return {
    mode: preferences.mode,
    glass_tone_preference: preferences.glassTonePreference,
    photo_scope: preferences.photoScope,
    unified_photo_id: preferences.unifiedPhotoId,
    page_photo_ids: { ...preferences.pagePhotoIds },
    blur_px: preferences.blurPx,
    veil_opacity: preferences.veilOpacity,
    card_opacity: preferences.cardOpacity,
    focal_point: { ...preferences.focalPoint },
    enable_photo_in_advanced: preferences.enablePhotoInAdvanced,
  };
}

export function fromAppearanceContract(
  contract: Partial<UserAppearanceContract>
): Partial<ThemePreferences> {
  const result: Partial<ThemePreferences> = {};
  if (contract.mode) result.mode = contract.mode;
  if (contract.glass_tone_preference) result.glassTonePreference = contract.glass_tone_preference;
  if (contract.photo_scope) result.photoScope = contract.photo_scope;
  if (contract.unified_photo_id) result.unifiedPhotoId = contract.unified_photo_id;
  if (contract.page_photo_ids) result.pagePhotoIds = contract.page_photo_ids;
  if (typeof contract.blur_px === 'number') result.blurPx = contract.blur_px;
  if (typeof contract.veil_opacity === 'number') result.veilOpacity = contract.veil_opacity;
  if (typeof contract.card_opacity === 'number') result.cardOpacity = contract.card_opacity;
  if (contract.focal_point) result.focalPoint = contract.focal_point;
  if (typeof contract.enable_photo_in_advanced === 'boolean') {
    result.enablePhotoInAdvanced = contract.enable_photo_in_advanced;
  }
  return result;
}

/** 拉取云端外观偏好；若后端接口尚未开放（404/501）则静默返回 null。 */
export async function fetchRemoteAppearance(): Promise<Partial<ThemePreferences> | null> {
  try {
    const data = (await apiClient.get(USER_APPEARANCE_ENDPOINT)) as UserAppearanceContract;
    return fromAppearanceContract(data);
  } catch {
    return null;
  }
}

/** 推送外观偏好到云端；若接口尚未实现则返回 false，不阻断本地使用。 */
export async function syncRemoteAppearance(preferences: ThemePreferences): Promise<boolean> {
  try {
    await apiClient.put(USER_APPEARANCE_ENDPOINT, toAppearanceContract(preferences));
    return true;
  } catch {
    return false;
  }
}
