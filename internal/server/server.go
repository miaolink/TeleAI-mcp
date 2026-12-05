package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"teleai-mcp/internal/config"
	"teleai-mcp/internal/teleai"

	mcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// New 构建 Xing-mcp 服务器。生图/生视频均为异步任务：
// generate_images / generate_video 提交后立即返回 request_id / task_id，
// get_image_result / get_video_result 查询结果（可反复调用直到完成）。
func New(cfg config.Config) *server.MCPServer {
	srv := server.NewMCPServer("TeleAI-mcp", "1.0.0",
		server.WithToolCapabilities(true),
	)
	client := teleai.New(cfg)

	srv.AddTool(
		mcp.NewTool("generate_images",
			mcp.WithDescription("提交文生图任务（天翼星辰 Xing-Image2.0）。立即返回 request_id，随后调用 get_image_result 查询结果。支持一次生成 1~4 张、7 种宽高比、多种质量档位。"),
			mcp.WithString("prompt", mcp.Required(), mcp.Description("图片提示词，描述期望生成的画面，中英文均可")),
			mcp.WithNumber("batch_size", mcp.Description("生成图片数量，1~4，默认 1")),
			mcp.WithNumber("width", mcp.Description("输出宽高比第一维，可选 1/2/3/4/9/16（与 height 组合取值），默认 1")),
			mcp.WithNumber("height", mcp.Description("输出宽高比第二维，可选 1/2/3/4/9/16（与 width 组合取值），默认 1")),
			mcp.WithString("quality", mcp.Description("质量档位：normal（默认）/ highres / midres（耗时最短）/ lowres（耗时最长，不建议）")),
			mcp.WithBoolean("add_logo", mcp.Description("是否添加显式 AI 标识，默认 false")),
		),
		handleGenerateImages(client),
	)

	srv.AddTool(
		mcp.NewTool("get_image_result",
			mcp.WithDescription("查询文生图结果（用 generate_images 返回的 request_id）。返回 image_urls 表示完成；返回 processing=true 表示仍在生成，请稍候后再次调用本工具。"),
			mcp.WithString("request_id", mcp.Required(), mcp.Description("generate_images 返回的 request_id")),
		),
		handleGetImageResult(client),
	)

	srv.AddTool(
		mcp.NewTool("generate_video",
			mcp.WithDescription("提交视频生成任务（天翼星辰 Xing-Video2.0）。支持文生视频、图生视频（首帧生视频）、首尾帧生视频。立即返回 task_id，随后调用 get_video_result 查询结果。视频生成较慢，通常需要数分钟。"),
			mcp.WithString("prompt", mcp.Required(), mcp.Description("视频提示词，描述期望生成的动态画面，中英文均可，不超过 5000 个非中文字符或 2500 个中文字符")),
			mcp.WithString("first_frame", mcp.Description("首帧图像 URL，仅作视频第一帧使用；传入后即图生视频，长宽比自动适配")),
			mcp.WithString("last_frame", mcp.Description("尾帧图像 URL，仅作视频最后一帧使用；与 first_frame 同时传入即为首尾帧生视频")),
			mcp.WithString("resolution", mcp.Description("分辨率档位：720P（默认）/ 480P")),
			mcp.WithString("ratio", mcp.Description("长宽比：16:9（默认）/ 4:3 / 1:1 / 3:4 / 9:16 / 21:9；仅文生视频生效，有图输入时自动适配")),
			mcp.WithNumber("duration", mcp.Description("时长（秒），5.0~15.0，默认 5")),
			mcp.WithString("seed", mcp.Description("随机种子，-1 或 0~2147483647；相同 seed 也不保证结果完全一致")),
			mcp.WithBoolean("prompt_extend", mcp.Description("是否开启提示词智能改写，默认 true")),
			mcp.WithBoolean("watermark", mcp.Description("是否添加显式水印，默认 false（服务端默认带隐式水印）")),
		),
		handleGenerateVideo(client),
	)

	srv.AddTool(
		mcp.NewTool("get_video_result",
			mcp.WithDescription("查询视频生成结果（用 generate_video 返回的 task_id）。返回 video_url 表示完成；返回 status 为 PENDING/RUNNING 表示仍在生成，请稍候后再次调用本工具。"),
			mcp.WithString("task_id", mcp.Required(), mcp.Description("generate_video 返回的 task_id")),
		),
		handleGetVideoResult(client),
	)

	srv.AddTool(
		mcp.NewTool("parse_document",
			mcp.WithDescription("提交文档解析任务（天翼星辰 TeleOCR-Parse）。支持 JPG/JPEG/PNG/BMP/WebP/PDF 的版面分析、文字识别、表格提取、公式识别，输出 Markdown。立即返回 request_id，随后调用 get_parse_result 查询结果。图片/PDF 可以用 URL 或 base64 传入。"),
			mcp.WithString("image", mcp.Required(), mcp.Description("图像/PDF 的 URL（http/https 开头）或 base64 编码内容")),
			mcp.WithBoolean("is_base64", mcp.Description("image 是否为 base64 编码内容，默认 false（URL）")),
			mcp.WithBoolean("html_escape", mcp.Description("是否对输出做 HTML 转义，默认 true")),
		),
		handleParseDocument(client),
	)

	srv.AddTool(
		mcp.NewTool("get_parse_result",
			mcp.WithDescription("查询文档解析结果（用 parse_document 返回的 request_id）。返回 markdown 表示完成；返回 processing=true 表示仍在解析，请稍候后再次调用本工具。"),
			mcp.WithString("request_id", mcp.Required(), mcp.Description("parse_document 返回的 request_id")),
		),
		handleGetParseResult(client),
	)

	srv.AddTool(
		mcp.NewTool("extract_fields",
			mcp.WithDescription("自定义字段抽取（天翼星辰 TeleOCR-KIE）。按 schema 定义的字段（仅支持 string 类型），从图片/PDF 中提取结构化信息，同步返回字段值。支持 jpg/jpeg/png/webp，PDF 仅处理首页。"),
			mcp.WithString("image", mcp.Required(), mcp.Description("图片/PDF 的 URL（http/https 开头）或 base64 编码内容")),
			mcp.WithBoolean("is_base64", mcp.Description("image 是否为 base64 编码内容，默认 false（URL）")),
			mcp.WithBoolean("html_escape", mcp.Description("是否对识别文本做 HTML 转义，默认 true")),
			mcp.WithString("fields", mcp.Required(), mcp.Description("逗号分隔的抽取字段名，如 \"姓名,编号,地址\"")),
		),
		handleExtractFields(client),
	)

	return srv
}

func handleGenerateImages(client *teleai.Client) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		prompt := request.GetString("prompt", "")
		if prompt == "" {
			return mcp.NewToolResultError("prompt 参数为必填且不能为空"), nil
		}

		opts := teleai.ImageOptions{Prompt: prompt}
		opts.BatchSize = int(request.GetInt("batch_size", 1))
		opts.Width = int(request.GetInt("width", 1))
		opts.Height = int(request.GetInt("height", 1))
		opts.Quality = request.GetString("quality", "")
		opts.AddLogo = request.GetBool("add_logo", false)

		id, err := client.SubmitImage(opts)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("图片生成提交失败: %v", err)), nil
		}
		out, _ := json.Marshal(map[string]any{
			"request_id": id,
			"hint":       "文生图为异步任务，请调用 get_image_result 并传入 request_id 查询结果",
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleGetImageResult(client *teleai.Client) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		requestID := request.GetString("request_id", "")
		if requestID == "" {
			return mcp.NewToolResultError("request_id 参数为必填且不能为空"), nil
		}

		urls, processing, err := client.GetImageResult(requestID)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("查询图片结果失败: %v", err)), nil
		}
		if processing {
			out, _ := json.Marshal(map[string]any{
				"processing": true,
				"hint":       "图片仍在生成中，请稍候后再次调用 get_image_result",
			})
			return mcp.NewToolResultText(string(out)), nil
		}
		out, _ := json.Marshal(map[string]any{
			"image_urls": urls,
			"count":      len(urls),
			"note":       "临时签名链接，请尽快下载并转存",
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleGenerateVideo(client *teleai.Client) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		prompt := request.GetString("prompt", "")
		if prompt == "" {
			return mcp.NewToolResultError("prompt 参数为必填且不能为空"), nil
		}

		opts := teleai.VideoOptions{Prompt: prompt}
		opts.FirstFrame = request.GetString("first_frame", "")
		opts.LastFrame = request.GetString("last_frame", "")
		opts.Resolution = request.GetString("resolution", "")
		opts.Ratio = request.GetString("ratio", "")
		opts.Duration = request.GetFloat("duration", 5)
		if seed := request.GetString("seed", ""); seed != "" {
			var s int
			if _, err := fmt.Sscanf(seed, "%d", &s); err == nil {
				opts.Seed = &s
			}
		}
		if v := request.GetBool("prompt_extend", true); !v {
			opts.PromptExtend = &v
		}
		if v := request.GetBool("watermark", false); v {
			opts.Watermark = &v
		}

		taskID, err := client.SubmitVideo(opts)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("视频生成提交失败: %v", err)), nil
		}
		out, _ := json.Marshal(map[string]any{
			"task_id": taskID,
			"hint":    "视频生成为异步任务，请调用 get_video_result 并传入 task_id 查询结果",
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleGetVideoResult(client *teleai.Client) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID := request.GetString("task_id", "")
		if taskID == "" {
			return mcp.NewToolResultError("task_id 参数为必填且不能为空"), nil
		}

		url, status, err := client.GetVideoResult(taskID)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("查询视频结果失败: %v", err)), nil
		}
		if status == "SUCCEEDED" {
			out, _ := json.Marshal(map[string]any{
				"video_url": url,
				"note":      "临时签名链接，请尽快下载并转存",
			})
			return mcp.NewToolResultText(string(out)), nil
		}
		out, _ := json.Marshal(map[string]any{
			"status": status,
			"hint":   "视频仍在生成中，请稍候后再次调用 get_video_result",
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleParseDocument(client *teleai.Client) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		image := request.GetString("image", "")
		if image == "" {
			return mcp.NewToolResultError("image 参数为必填且不能为空"), nil
		}

		id, err := client.SubmitParse(image, request.GetBool("is_base64", false), request.GetBool("html_escape", true))
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("文档解析提交失败: %v", err)), nil
		}
		out, _ := json.Marshal(map[string]any{
			"request_id": id,
			"hint":       "文档解析为异步任务，请调用 get_parse_result 并传入 request_id 查询结果",
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleGetParseResult(client *teleai.Client) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		requestID := request.GetString("request_id", "")
		if requestID == "" {
			return mcp.NewToolResultError("request_id 参数为必填且不能为空"), nil
		}

		markdown, pages, processing, err := client.GetParseResult(requestID)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("查询解析结果失败: %v", err)), nil
		}
		if processing {
			out, _ := json.Marshal(map[string]any{
				"processing": true,
				"hint":      "文档仍在解析中，请稍候后再次调用 get_parse_result",
			})
			return mcp.NewToolResultText(string(out)), nil
		}
		out, _ := json.Marshal(map[string]any{
			"markdown":       markdown,
			"total_pages":    pages,
			"note":           "输出为 Markdown 格式，签名链接请尽快下载转存",
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleExtractFields(client *teleai.Client) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		image := request.GetString("image", "")
		if image == "" {
			return mcp.NewToolResultError("image 参数为必填且不能为空"), nil
		}
		fields := request.GetString("fields", "")
		if fields == "" {
			return mcp.NewToolResultError("fields 参数为必填且不能为空"), nil
		}

		schema := map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		}
		properties := schema["properties"].(map[string]any)
		for _, f := range strings.Split(fields, ",") {
			f = strings.TrimSpace(f)
			if f == "" {
				continue
			}
			properties[f] = map[string]any{"type": "string"}
		}

		result, err := client.ExtractFields(image, request.GetBool("is_base64", false), request.GetBool("html_escape", true), schema)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("字段抽取失败: %v", err)), nil
		}
		out, _ := json.Marshal(map[string]any{
			"fields": result,
		})
		return mcp.NewToolResultText(string(out)), nil
	}
}
