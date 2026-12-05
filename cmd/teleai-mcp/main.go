package main

import (
	"flag"
	"log"
	"os"

	"teleai-mcp/internal/config"
	xingserver "teleai-mcp/internal/server"

	mcpserver "github.com/mark3labs/mcp-go/server"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[Xing-mcp]")

	var (
		sseAddr = flag.String("sse", "", "SSE 监听地址（默认 stdio 模式）")
		baseURL  = flag.String("base-url", "", "覆盖天翼 MaaS 网关地址")
		apiKey   = flag.String("api-key", "", "覆盖默认 API Key")
	)
	flag.Parse()

	cfg := config.Load()
	if *baseURL != "" {
		cfg.BaseURL = *baseURL
	}
	if *apiKey != "" {
		cfg.APIKey = *apiKey
	}

	srv := xingserver.New(cfg)

	if *sseAddr != "" {
		log.Printf("Xing-mcp 启动（SSE 模式）: http://%s", *sseAddr)
		sse := mcpserver.NewSSEServer(srv, mcpserver.WithBasePath("/"))
		if err := sse.Start(*sseAddr); err != nil {
			log.Fatalf("SSE 服务退出: %v", err)
		}
		select {}
	}

	log.Printf("Xing-mcp 启动（stdio 模式）")
	if err := mcpserver.ServeStdio(srv); err != nil {
		log.Fatalf("stdio 服务退出: %v", err)
	}
	os.Exit(0)
}
