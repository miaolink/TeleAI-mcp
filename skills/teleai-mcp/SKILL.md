---
name: teleai-mcp
description: TeleAI（天翼星辰 MaaS）生成与解析 MCP 服务器（teleai-mcp / Xing-mcp）的使用指南。何时激活：用户要求生成图片（文生图）、生成视频（文生/图生/首尾帧）、解析文档/图片（OCR 版面分析、表格提取）、按字段抽取结构化信息（发票/证照/表单），或提到 xing-mcp、TeleAI、天翼星辰生图生视频时。
name_zh: TeleAI 生成与解析
version: "1.0"
---

# TeleAI-mcp 使用指南

Xing-mcp（仓库 TeleAI-mcp）封装天翼星辰 MaaS 的 4 项能力，共 7 个 MCP 工具。异步任务采用「提交 + 查询」模式：**提交工具立即返回任务 ID，查询工具单独调用直到完成**。API Key 由 MCP 客户端配置的 `env.TELEAI_API_KEY` 传入，代码内不内置。Codex 配置中该 MCP 服务器名为 `teleai-mcp`（见 config.toml 的 `[mcp_servers.teleai-mcp]`），工具前缀为 `mcp__teleai-mcp__*`。

## 工具总览

| 能力 | 提交工具（立即返回） | 查询工具（轮询） |
| --- | --- | --- |
| 文生图 Xing-Image2.0 | `generate_images` → `request_id` | `get_image_result` → `image_urls` / `processing=true` |
| 视频生成 Xing-Video2.0 | `generate_video` → `task_id` | `get_video_result` → `video_url` / `status=PENDING/RUNNING` |
| 文档解析 TeleOCR-Parse | `parse_document` → `request_id` | `get_parse_result` → `markdown` / `processing=true` |
| 字段抽取 TeleOCR-KIE | `extract_fields`（同步，直接返回结果） | — |

## 调用纪律（必读）

1. **先提交再查询**：异步任务调用提交工具后，必须用返回的 `request_id` / `task_id` 调用对应查询工具。
2. **轮询循环**：查询返回 `processing=true` 或 `status=PENDING/RUNNING` 时，等 10~30 秒后**再次调用同一查询工具**，直到拿到结果或报错。不要因为第一次查询未就绪就宣布失败。
3. **同步接口**：`extract_fields` 一次调用即出结果，无需轮询。
4. **签名链接**：返回的 URL 是临时签名地址（有效期 7200 秒），应尽快下载转存，不要直接写进长期文档。
5. **不要编造结果**：查询未返回 URL 时，如实告知用户「仍在生成中」，给出已拿到的任务 ID。

## 图片生成 generate_images

参数：
- `prompt`（必填）：中英文均可，越具体越好
- `batch_size`：1~4，默认 1
- `width` / `height`：宽高比两维，组合取值：`1,1` / `9,16` / `16,9` / `4,3` / `3,4` / `2,3` / `3,2`，默认 `1,1`
- `quality`：`normal`（默认）/ `highres` / `midres`（最快）/ `lowres`（最慢，不建议）
- `add_logo`：是否加显式 AI 标识，默认 false

流程：`generate_images` → 拿 `request_id` → `get_image_result(request_id=...)` → 循环查询直到 `image_urls` 出现（通常数十秒）。

## 视频生成 generate_video

参数：
- `prompt`（必填）：描述动态画面，≤5000 非中文字符或 2500 中文字符
- `first_frame`：首帧图像 URL（传了即图生视频，长宽比自动适配）
- `last_frame`：尾帧图像 URL（与 first_frame 同传 = 首尾帧生视频）
- `resolution`：`720P`（默认）/ `480P`
- `ratio`：`16:9`（默认）/ `4:3` / `1:1` / `3:4` / `9:16` / `21:9`，**仅文生视频生效**
- `duration`：5.0~15.0 秒，默认 5
- `seed`：随机种子（-1 或 0~2147483647）
- `prompt_extend`：提示词智能改写，默认 true
- `watermark`：显式水印，默认 false（服务端默认带隐式水印）

流程：`generate_video` → 拿 `task_id` → `get_video_result(task_id=...)` → 循环查询直到 `video_url` 出现（视频通常需数分钟，耐心轮询，间隔可放宽到 30~60 秒）。

## 文档解析 parse_document

参数：
- `image`（必填）：图像/PDF 的 URL（http/https 开头），或 base64 编码内容
- `is_base64`：image 是否为 base64，默认 false（URL）
- `html_escape`：是否 HTML 转义，默认 true

输出：Markdown 全文（含版面结构、表格 HTML、图片位置），适合把扫描件/截图/PDF 转成可编辑文本。

流程：`parse_document` → 拿 `request_id` → `get_parse_result(request_id=...)` → 循环查询直到 `markdown` 出现（数十秒至数分钟）。

## 字段抽取 extract_fields

参数：
- `image`（必填）：图片/PDF 的 URL 或 base64（`is_base64` 控制）
- `fields`（必填）：逗号分隔的字段名，如 `"姓名,编号,地址,金额"`
- `html_escape`：默认 true

同步返回 `{"fields": {"字段名": "值", ...}}`，未提取到的字段值为空字符串。支持 jpg/jpeg/png/webp；**PDF 仅处理首页**。适合发票、证照、表单等结构化抽取。

## 常见错误处理

| 返回 | 含义 | 应对 |
| --- | --- | --- |
| `processing: true` / `status: PENDING/RUNNING` | 任务处理中 | 等 10~60 秒后重试查询 |
| `code=10903` / 401 / 403 | 入参错误 / Key 无效 / 未开通算法 | 检查参数；确认 Key 有效且应用已开通对应算法 |
| `code=10304/10305` / 「文件下载失败」 | OCR 服务拉取输入图失败 | 换公网可达的图片 URL 重试；服务端异常时稍后再试 |
| 超时 | 任务超过 10~15 分钟 | 用原 request_id/task_id 再查一次，或重新提交 |

## 与其他生成能力的分工

- 需要**稳定免费**的配图：用本地工具或用户已有素材，不动 TeleAI
- TeleAI 适合：中文场景精准生图（中英文文字渲染准）、720P 视频、文档结构化解析、证照字段抽取
- 视频很长且要求画质时先跟用户确认时长/分辨率档位（生成慢且计费）
