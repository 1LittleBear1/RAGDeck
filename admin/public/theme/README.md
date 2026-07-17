# RAGDeck 主题图片

将处理后的 WebP 图片放在本目录，并保持以下固定文件名：

- `login-anime.webp`：登录页动漫插画，建议 2560×1440，文件不超过 2 MB。
- `workspace-dashboard.webp`：知识空间“开始”页 Cos 照片。
- `workspace-knowledge-bases.webp`：知识库及详情页 Cos 照片。
- `workspace-chat.webp`：知识问答页 Cos 照片。
- `workspace-integrations.webp`：Agent 接入页 Cos 照片。

## Cos 照片建议尺寸

- 横版场景照：建议导出为 `2560×1707 px`，比例约 `3:2`。
- 竖版场景照：建议导出为 `1707×2560 px`，比例约 `2:3`。
- 格式统一使用 WebP，建议质量 `82%–88%`，单张不超过 `2 MB`。
- 保持照片原始比例，不需要裁成 `16:9`；页面会完整显示照片，并用同图虚化填充空白区域。
- 导出前删除 EXIF、GPS、相机序列号等元数据。

换图时直接覆盖同名文件，然后强制刷新浏览器即可。

原始高分辨率照片不要放入本目录，也不要提交到 Git。
