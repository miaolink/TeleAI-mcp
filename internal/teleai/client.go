package teleai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"teleai-mcp/internal/config"
)

const (
	// FileProxyPrefix 是星河代理地址：算法返回的 out_image / video_url 均是不含域名的
	// 带签名资源路径，拼接此前缀才是可下载的完整地址，且 X-Amz-* 参数必须原样保留。
	FileProxyPrefix = "https://api-maas.teleai.com.cn/aipaas-file/lm"

	imagePath     = "/aipaas/mllm/v1/aiGeneratedImage/multimodal"
	queryPath     = "/aipaas/lm/v1/asyncResult/query"
	videoPath     = "/aipaas/mllm/v1/xingchenVideoGen/video-synthesis"
	videoTaskPath = "/v1/tasks/"

	imagePollInterval = 4 * time.Second
	videoPollInterval = 6 * time.Second
)

type Client struct {
	cfg  config.Config
	http *http.Client
}

func New(cfg config.Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *Client) do(method, path string, query url.Values, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.cfg.BaseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	if query != nil {
		req.URL.RawQuery = query.Encode()
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, data, nil
}

// CompleteURL 把算法返回的签名资源路径拼成可下载的完整地址。
func (c *Client) CompleteURL(resource string) string {
	resource = strings.TrimSpace(resource)
	if resource == "" {
		return ""
	}
	if strings.HasPrefix(resource, "http://") || strings.HasPrefix(resource, "https://") {
		return resource
	}
	return c.fileProxyBase() + "/" + strings.TrimLeft(resource, "/")
}

func (c *Client) fileProxyBase() string {
	u := strings.TrimRight(c.cfg.BaseURL, "/")
	if u == "" {
		return FileProxyPrefix
	}
	return u + "/aipaas-file/lm"
}

func isProcessing(code string) bool {
	return code == "990003"
}

func isResultMissing(code string) bool {
	return code == "992008"
}

func truncate(s string) string {
	if len(s) > 600 {
		return s[:600] + "..."
	}
	return s
}

// ---- 图片生成（Xing-Image2.0, task_id=10001）----

type extraMessage struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type imageSubmitReq struct {
	SeqID        string         `json:"seq_id"`
	TaskID       int            `json:"task_id"`
	Prompt       string         `json:"prompt"`
	BatchSize    int            `json:"batch_size,omitempty"`
	Resolution   []int          `json:"resolution_ratio,omitempty"`
	AddLogo      bool           `json:"add_logo,omitempty"`
	ExtraMessage []extraMessage `json:"extra_message,omitempty"`
	ReturnMode   int            `json:"return_mode,omitempty"`
}

type imageSubmitResp struct {
	SeqID     string `json:"seq_id"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Flag      int    `json:"flag"`
	RequestID string `json:"requestId"`
}

type imageResultResp struct {
	SeqID   string `json:"seq_id"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Flag    int    `json:"flag"`
	Data    struct {
		Status int `json:"status"`
		TaskResult struct {
			OutImage []string `json:"out_image"`
		} `json:"task_result"`
	} `json:"data"`
}

type ImageOptions struct {
	Prompt    string
	BatchSize int
	Width     int
	Height    int
	Quality   string
	AddLogo   bool
}

// SubmitImage 提交文生图任务，返回回查用的 requestId（即 seq_id 的回显）。
func (c *Client) SubmitImage(opts ImageOptions) (string, error) {
	if opts.Prompt == "" {
		return "", fmt.Errorf("prompt 不能为空")
	}
	if opts.BatchSize == 0 {
		opts.BatchSize = 1
	}
	if opts.BatchSize < 1 || opts.BatchSize > 4 {
		return "", fmt.Errorf("batch_size 仅支持 1~4")
	}

	var extra []extraMessage
	if opts.Quality != "" {
		extra = append(extra, extraMessage{Key: "quality", Value: opts.Quality})
	}
	extra = append(extra, extraMessage{Key: "task", Value: "t2i"})

	ratio := []int{1, 1}
	if opts.Width > 0 && opts.Height > 0 {
		ratio = []int{opts.Width, opts.Height}
	}

	req := imageSubmitReq{
		SeqID:        fmt.Sprintf("xing-mcp-%d", time.Now().UnixNano()),
		TaskID:       10001,
		Prompt:       opts.Prompt,
		BatchSize:    opts.BatchSize,
		Resolution:   ratio,
		AddLogo:      opts.AddLogo,
		ExtraMessage: extra,
		ReturnMode:   1,
	}

	status, body, err := c.do("POST", imagePath, nil, req)
	if err != nil {
		return "", fmt.Errorf("提交图片生成请求失败: %w", err)
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("图片生成提交失败，HTTP %d: %s", status, truncate(string(body)))
	}

	var submit imageSubmitResp
	if err := json.Unmarshal(body, &submit); err != nil {
		return "", fmt.Errorf("解析图片生成提交响应失败: %w（原始响应: %s）", err, truncate(string(body)))
	}
	if submit.Code != "" && submit.Code != "10000" && !isProcessing(submit.Code) {
		return "", fmt.Errorf("图片生成提交被拒绝: code=%s message=%s", submit.Code, submit.Message)
	}
	if submit.RequestID == "" {
		return "", fmt.Errorf("提交响应缺少 requestId，无法回查结果: %s", truncate(string(body)))
	}
	return submit.RequestID, nil
}

// GetImageResult 用 requestId 回查一次图片生成结果。code=990003 表示任务处理中，
// 由调用方决定是否继续轮询。
func (c *Client) GetImageResult(requestID string) (out []string, processing bool, err error) {
	if requestID == "" {
		return nil, false, fmt.Errorf("requestId 不能为空")
	}
	q := url.Values{"requestId": {requestID}}

	status, body, err := c.do("GET", queryPath, q, nil)
	if err != nil {
		return nil, false, fmt.Errorf("回查图片结果失败: %w", err)
	}
	if status != http.StatusOK {
		return nil, false, fmt.Errorf("回查图片结果 HTTP %d: %s", status, truncate(string(body)))
	}

	var result imageResultResp
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, false, fmt.Errorf("解析回查响应失败: %w（原始响应: %s）", err, truncate(string(body)))
	}
	switch {
	case result.Code == "10000" && result.Flag == 1 && result.Data.Status == 2:
		return c.completeURLs(result.Data.TaskResult.OutImage), false, nil
	case isProcessing(result.Code):
		return nil, true, nil
	case isResultMissing(result.Code):
		return nil, false, fmt.Errorf("图片结果未生成或已过期，requestId=%s", requestID)
	default:
		return nil, false, fmt.Errorf("图片生成失败: code=%s message=%s", result.Code, result.Message)
	}
}

// PollImageResult 持续回查直到拿到结果或超时（10 分钟）。
func (c *Client) PollImageResult(requestID string) ([]string, error) {
	deadline := time.Now().Add(10 * time.Minute)
	for {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("图片生成超时（10 分钟），requestId=%s", requestID)
		}
		time.Sleep(imagePollInterval)

		out, processing, err := c.GetImageResult(requestID)
		if err != nil {
			return nil, err
		}
		if !processing {
			return out, nil
		}
	}
}

func (c *Client) completeURLs(resources []string) []string {
	out := make([]string, 0, len(resources))
	for _, r := range resources {
		if u := c.CompleteURL(r); u != "" {
			out = append(out, u)
		}
	}
	return out
}

// ---- 视频生成（Xing-Video2.0 / Xing-Video2.1）----

type videoMedia struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type videoSubmitReq struct {
	Model string `json:"model"`
	Input struct {
		Prompt string       `json:"prompt"`
		Media  []videoMedia `json:"media,omitempty"`
	} `json:"input"`
	Parameters *struct {
		Resolution   string  `json:"resolution,omitempty"`
		Ratio        string  `json:"ratio,omitempty"`
		Duration     float64 `json:"duration,omitempty"`
		Seed         *int    `json:"seed,omitempty"`
		PromptExtend *bool   `json:"prompt_extend,omitempty"`
		Watermark    *bool   `json:"watermark,omitempty"`
	} `json:"parameters,omitempty"`
}

type videoSubmitResp struct {
	Output struct {
		TaskID     string `json:"task_id"`
		TaskStatus string `json:"task_status"`
	} `json:"output"`
	RequestID string `json:"request_id"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

type videoTaskResp struct {
	Output struct {
		TaskID     string `json:"task_id"`
		TaskStatus string `json:"task_status"`
		VideoURL   string `json:"video_url"`
		Code       string `json:"code"`
		Message    string `json:"message"`
	} `json:"output"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type VideoOptions struct {
	Prompt       string
	FirstFrame   string
	LastFrame    string
	Resolution   string
	Ratio        string
	Duration     float64
	Seed         *int
	PromptExtend *bool
	Watermark    *bool
}

// SubmitVideo 提交视频生成任务，返回任务查询用的 task_id。
func (c *Client) SubmitVideo(opts VideoOptions) (string, error) {
	if opts.Prompt == "" {
		return "", fmt.Errorf("prompt 不能为空")
	}

	var media []videoMedia
	if t := strings.TrimSpace(opts.FirstFrame); t != "" {
		media = append(media, videoMedia{Type: "first_frame", URL: t})
	}
	if t := strings.TrimSpace(opts.LastFrame); t != "" {
		media = append(media, videoMedia{Type: "last_frame", URL: t})
	}

	req := videoSubmitReq{Model: "Xing-Video2.1"}
	req.Input.Prompt = opts.Prompt
	req.Input.Media = media

	params := &struct {
		Resolution   string  `json:"resolution,omitempty"`
		Ratio        string  `json:"ratio,omitempty"`
		Duration     float64 `json:"duration,omitempty"`
		Seed         *int    `json:"seed,omitempty"`
		PromptExtend *bool   `json:"prompt_extend,omitempty"`
		Watermark    *bool   `json:"watermark,omitempty"`
	}{}
	if opts.Resolution != "" {
		params.Resolution = opts.Resolution
	}
	if opts.Ratio != "" && len(media) == 0 {
		params.Ratio = opts.Ratio
	}
	if opts.Duration > 0 {
		params.Duration = opts.Duration
	}
	params.Seed = opts.Seed
	params.PromptExtend = opts.PromptExtend
	params.Watermark = opts.Watermark
	req.Parameters = params

	status, body, err := c.do("POST", videoPath, nil, req)
	if err != nil {
		return "", fmt.Errorf("提交视频生成请求失败: %w", err)
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("视频生成提交失败，HTTP %d: %s", status, truncate(string(body)))
	}

	var submit videoSubmitResp
	if err := json.Unmarshal(body, &submit); err != nil {
		return "", fmt.Errorf("解析视频生成提交响应失败: %w（原始响应: %s）", err, truncate(string(body)))
	}
	if submit.Output.TaskID == "" {
		return "", fmt.Errorf("视频生成提交未返回 task_id: %s", truncate(string(body)))
	}
	return submit.Output.TaskID, nil
}

// GetVideoResult 查询一次视频任务。SUCCEEDED 返回完整视频地址；
// PENDING / RUNNING 由调用方决定是否继续轮询。
func (c *Client) GetVideoResult(taskID string) (url string, status string, err error) {
	if taskID == "" {
		return "", "", fmt.Errorf("task_id 不能为空")
	}

	statusCode, body, err := c.do("GET", videoTaskPath+taskID, nil, nil)
	if err != nil {
		return "", "", fmt.Errorf("查询视频任务失败: %w", err)
	}
	if statusCode != http.StatusOK {
		return "", "", fmt.Errorf("查询视频任务 HTTP %d: %s", statusCode, truncate(string(body)))
	}

	var task videoTaskResp
	if err := json.Unmarshal(body, &task); err != nil {
		return "", "", fmt.Errorf("解析任务查询响应失败: %w（原始响应: %s）", err, truncate(string(body)))
	}
	switch task.Output.TaskStatus {
	case "SUCCEEDED":
		u := c.CompleteURL(task.Output.VideoURL)
		if u == "" {
			return "", "", fmt.Errorf("任务成功但未返回 video_url: %s", truncate(string(body)))
		}
		return u, "SUCCEEDED", nil
	case "FAILED":
		return "", "FAILED", fmt.Errorf("视频生成失败: %s", task.Output.Message)
	case "UNKNOWN":
		return "", "UNKNOWN", fmt.Errorf("视频任务不存在或已过期，task_id=%s", taskID)
	default:
		return "", task.Output.TaskStatus, nil
	}
}

// PollVideoResult 持续查询直到拿到视频地址或超时（15 分钟）。
func (c *Client) PollVideoResult(taskID string) (string, error) {
	deadline := time.Now().Add(15 * time.Minute)
	for {
		if time.Now().After(deadline) {
			return "", fmt.Errorf("视频生成超时（15 分钟），task_id=%s", taskID)
		}
		time.Sleep(videoPollInterval)

		u, status, err := c.GetVideoResult(taskID)
		if err != nil {
			return "", err
		}
		if status == "SUCCEEDED" {
			return u, nil
		}
	}
}

// ---- TeleOCR-Parse（星辰文档解析，8000400022）----

type parseSubmitReq struct {
	SeqID      string `json:"seqid"`
	Image      string `json:"image"`
	ImageType  int    `json:"image_type,omitempty"`
	ReturnMode int    `json:"return_mode,omitempty"`
	HTMLEscape bool   `json:"html_escape,omitempty"`
}

type parseSubmitResp struct {
	SeqID     string `json:"seqid"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Flag      int    `json:"flag"`
	RequestID string `json:"requestId"`
}

type parseResultResp struct {
	SeqID   string `json:"seqid"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Flag    int    `json:"flag"`
	Data    struct {
		TimeSecond float64 `json:"timeSecond"`
		WordsResult []struct {
			TotalPageNumber int    `json:"total_page_number"`
			Markdown        string `json:"markdown"`
		} `json:"words_result"`
	} `json:"data"`
}

// SubmitParse 提交文档解析任务（return_mode=1 拉模式），返回 requestId。
func (c *Client) SubmitParse(image string, base64Input, htmlEscape bool) (string, error) {
	if image == "" {
		return "", fmt.Errorf("image 不能为空")
	}
	imageType := 0
	if base64Input {
		imageType = 1
	}
	req := parseSubmitReq{
		SeqID:      shortSeqID(),
		Image:      image,
		ImageType:  imageType,
		ReturnMode: 1,
		HTMLEscape: htmlEscape,
	}

	status, body, err := c.do("POST", "/aipaas/ocr/v1/xingchenOcr/multimodal", nil, req)
	if err != nil {
		return "", fmt.Errorf("提交文档解析请求失败: %w", err)
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("文档解析提交失败，HTTP %d: %s", status, truncate(string(body)))
	}

	var submit parseSubmitResp
	if err := json.Unmarshal(body, &submit); err != nil {
		return "", fmt.Errorf("解析文档解析提交响应失败: %w（原始响应: %s）", err, truncate(string(body)))
	}
	if submit.Code != "" && submit.Code != "10000" && !isProcessing(submit.Code) {
		return "", fmt.Errorf("文档解析提交被拒绝: code=%s message=%s", submit.Code, submit.Message)
	}
	if submit.RequestID == "" {
		return "", fmt.Errorf("提交响应缺少 requestId: %s", truncate(string(body)))
	}
	return submit.RequestID, nil
}

// GetParseResult 查询一次文档解析结果。code=990003 表示处理中。
func (c *Client) GetParseResult(requestID string) (markdown string, totalPages int, processing bool, err error) {
	if requestID == "" {
		return "", 0, false, fmt.Errorf("requestId 不能为空")
	}
	q := url.Values{"requestId": {requestID}}

	status, body, err := c.do("GET", queryPath, q, nil)
	if err != nil {
		return "", 0, false, fmt.Errorf("查询文档解析结果失败: %w", err)
	}
	if status != http.StatusOK {
		return "", 0, false, fmt.Errorf("查询文档解析结果 HTTP %d: %s", status, truncate(string(body)))
	}

	var result parseResultResp
	if err := json.Unmarshal(body, &result); err != nil {
		return "", 0, false, fmt.Errorf("解析查询响应失败: %w（原始响应: %s）", err, truncate(string(body)))
	}
	switch {
	case result.Code == "10000" && result.Flag == 1:
		if len(result.Data.WordsResult) > 0 {
			return result.Data.WordsResult[0].Markdown, result.Data.WordsResult[0].TotalPageNumber, false, nil
		}
		return "", 0, false, fmt.Errorf("解析结果为空: %s", truncate(string(body)))
	case isProcessing(result.Code):
		return "", 0, true, nil
	case isResultMissing(result.Code):
		return "", 0, false, fmt.Errorf("解析结果未生成或已过期，requestId=%s", requestID)
	default:
		return "", 0, false, fmt.Errorf("文档解析失败: code=%s message=%s", result.Code, result.Message)
	}
}

func shortSeqID() string {
	return fmt.Sprintf("x%d", time.Now().UnixNano()%1000000000)
}

// ---- TeleOCR-KIE（自定义字段抽取，8000400029，同步接口）----

type kieSubmitReq struct {
	SeqID      string         `json:"seqid"`
	Image      string         `json:"image"`
	ImageType  int            `json:"image_type"`
	HTMLEscape bool           `json:"html_escape,omitempty"`
	Schema     map[string]any `json:"schema"`
}

type kieResultResp struct {
	SeqID   string `json:"seqid"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Flag    int    `json:"flag"`
	Data    struct {
		TimeSecond     float64       `json:"time_second"`
		TotalPageNumber int          `json:"total_page_number"`
		WordsResult    map[string]string `json:"words_result"`
	} `json:"data"`
}

// ExtractFields 同步调用 KIE 接口，按 schema 从图片/PDF 中抽取字段。
func (c *Client) ExtractFields(image string, base64Input bool, htmlEscape bool, schema map[string]any) (map[string]string, error) {
	if image == "" {
		return nil, fmt.Errorf("image 不能为空")
	}
	if schema == nil {
		return nil, fmt.Errorf("schema 不能为空")
	}
	imageType := 0
	if base64Input {
		imageType = 1
	}
	req := kieSubmitReq{
		SeqID:      shortSeqID(),
		Image:      image,
		ImageType:  imageType,
		HTMLEscape: htmlEscape,
		Schema:     schema,
	}

	status, body, err := c.do("POST", "/aipaas/ocr/v1/kie/ocr", nil, req)
	if err != nil {
		return nil, fmt.Errorf("提交字段抽取请求失败: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("字段抽取失败，HTTP %d: %s", status, truncate(string(body)))
	}

	var result kieResultResp
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析字段抽取响应失败: %w（原始响应: %s）", err, truncate(string(body)))
	}
	if result.Code != "10000" || result.Flag != 1 {
		return nil, fmt.Errorf("字段抽取失败: code=%s message=%s", result.Code, result.Message)
	}
	return result.Data.WordsResult, nil
}
