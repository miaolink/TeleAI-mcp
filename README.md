# TeleAI-mcp

TeleAI MCP server（亦作 Xing-mcp）——封装天翼星辰 MaaS 的 MCP 服务器，供 Cursor / Codex 等 MCP 客户端直接调用：文生图（Xing-Image2.0）、视频生成（Xing-Video2.0）、文档解析（TeleOCR-Parse）、字段抽取（TeleOCR-KIE）。异步任务（生图/生视频/文档解析）采用「提交 + 查询」两个工具的模式：提交立即返回任务 ID，查询单独调用，长任务不会被单次工具调用卡死。

- `generate_images`：提交文生图（Xing-Image2.0，task_id=10001）→ 返回 `request_id`
- `get_image_result`：用 `request_id` 查询图片结果 → 返回 `image_urls` 或 `processing=true`
- `generate_video`：提交视频生成（Xing-Video2.0 / Xing-Video2.1）→ 返回 `task_id`
- `get_video_result`：用 `task_id` 查询视频结果 → 返回 `video_url` 或 `status=PENDING/RUNNING`
- `parse_document`：提交文档解析（TeleOCR-Parse）→ 返回 `request_id`
- `get_parse_result`：用 `request_id` 查询文档解析结果 → 返回 `markdown` 或 `processing=true`
- `extract_fields`：自定义字段抽取（TeleOCR-KIE，同步）→ 直接返回字段值

算法返回的是不带域名的带签名资源路径，查询工具会自动拼接星河代理地址 `https://api-maas.teleai.com.cn/aipaas-file/lm` 组成完整下载地址（签名参数原样保留）。

## 配置

API Key **不内置在代码中**，必须通过 MCP 客户端配置的 `env` 传入：

| 变量 | 必填 | 说明 |
| --- | --- | --- |
| `TELEAI_API_KEY` | 是 | 天翼 API Key，`Bearer` 鉴权 |
| `TELEAI_BASE_URL` | 否 | 网关地址，默认 `https://api-maas.teleai.com.cn`，可指向内网/代理 |

命令行参数 `-api-key`、`-base-url` 可覆盖环境变量；`-sse 127.0.0.1:8080` 可切换为 SSE 模式（默认 stdio）。未设置 `TELEAI_API_KEY` 时服务可启动，但调用接口会返回 401。

## 构建

```bash
go build -o bin/teleai-mcp.exe ./cmd/teleai-mcp
```

## 下载

免安装单文件可执行程序见 [Releases](https://github.com/miaolink/TeleAI-mcp/releases)（`teleai-mcp.exe`，Windows）。下载后按下方接入示例配置即可，API Key 通过 `env` 传入。

## 接入 Cursor

`~/.cursor/mcp.json`（Windows：`%USERPROFILE%\.cursor\mcp.json`）：

```json
{
  "mcpServers": {
    "teleai-mcp": {
      "command": "d:\\allinpol\\TeleAI-mcp\\bin\\teleai-mcp.exe",
      "disabled": false,
      "env": {
        "TELEAI_API_KEY": "<你的天翼 API Key>"
      }
    }
  }
}
```

## 接入 Codex

Codex 读取 `~/.codex/config.toml`（Windows：`%USERPROFILE%\.codex\config.toml`），stdio 方式注册：

```toml
[mcp_servers.teleai-mcp]
command = "d:\\allinpol\\TeleAI-mcp\\bin\\teleai-mcp.exe"

[mcp_servers.teleai-mcp.env]
TELEAI_API_KEY = "<你的天翼 API Key>"
```

## 工具说明

### generate_images

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `prompt` | string | 必填，图片提示词 |
| `batch_size` | number | 1~4，默认 1 |
| `width` / `height` | number | 宽高比两维，如 16/9、9/16、1/1、4/3、3/4、2/3、3/2，默认 1/1 |
| `quality` | string | `normal` / `highres` / `midres` / `lowres`，默认 `normal` |
| `add_logo` | boolean | 显式 AI 标识，默认 false |

返回：`{"request_id": "...", "hint": "..."}`

### get_image_result

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `request_id` | string | 必填，generate_images 返回的 ID |

返回：`{"image_urls": [...], "count": N}` 或 `{"processing": true, "hint": "..."}`

### generate_video

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `prompt` | string | 必填，视频提示词 |
| `first_frame` | string | 首帧图像 URL，图生视频 |
| `last_frame` | string | 尾帧图像 URL，与首帧同传即首尾帧生视频 |
| `resolution` | string | `720P` / `480P`，默认 `720P` |
| `ratio` | string | `16:9` 等，仅文生视频生效 |
| `duration` | number | 5.0~15.0 秒，默认 5 |
| `seed` | string | 随机种子 |
| `prompt_extend` | boolean | 提示词智能改写，默认 true |
| `watermark` | boolean | 显式水印，默认 false（服务端默认带隐式水印） |

返回：`{"task_id": "...", "hint": "..."}`

### get_video_result

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `task_id` | string | 必填，generate_video 返回的 ID |

返回：`{"video_url": "..."}` 或 `{"status": "PENDING/RUNNING", "hint": "..."}`

### parse_document

支持 JPG/JPEG/PNG/BMP/WebP/PDF 的版面分析、文字识别、表格提取、公式识别，输出 Markdown。

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `image` | string | 必填，图像/PDF 的 URL 或 base64 编码 |
| `is_base64` | boolean | image 是否为 base64，默认 false（URL） |
| `html_escape` | boolean | 是否 HTML 转义，默认 true |

返回：`{"request_id": "...", "hint": "..."}`

### get_parse_result

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `request_id` | string | 必填，parse_document 返回的 ID |

返回：`{"markdown": "...", "total_pages": N}` 或 `{"processing": true, "hint": "..."}`

### extract_fields

按 schema 定义的字段（仅 string 类型）从图片/PDF 抽取结构化信息，同步返回。支持 jpg/jpeg/png/webp，PDF 仅处理首页。

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `image` | string | 必填，图片/PDF 的 URL 或 base64 编码 |
| `is_base64` | boolean | image 是否为 base64，默认 false（URL） |
| `html_escape` | boolean | 是否 HTML 转义，默认 true |
| `fields` | string | 必填，逗号分隔的字段名，如 `"姓名,编号,地址"` |

返回：`{"fields": {"姓名": "张三", ...}}`

## 轮询建议

图片生成通常数十秒，文档解析数十秒至数分钟，视频需要数分钟。调用方应循环调用查询工具，直到拿到结果或返回错误。签名链接有效期 7200 秒，拿到后请尽快下载转存。

## AI 使用指南（Skill）

随仓库附带技能 [`skills/teleai-mcp/SKILL.md`](skills/teleai-mcp/SKILL.md)：告诉 AI 何时调用哪个工具、如何轮询、错误如何处理。可直接复制到 `~/.agents/skills/` 使用。

