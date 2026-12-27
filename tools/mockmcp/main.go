package main

import (
	"context"
	"flag"
	"log"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	listenAddr = "localhost:8001"
	mode       = "stdio"
)

func init() {
	flag.StringVar(&listenAddr, "http", listenAddr, "Listen address (For http / sse mode only)")
	flag.StringVar(&mode, "mode", mode, "Transport mode (One of 'stdio', 'http', 'sse')")
	flag.Parse()
}

func main() {
	server := mcp.NewServer(&mcp.Implementation{Name: "example", Version: "v0.1.0"}, nil)
	mcp.AddTool(
		server,
		&mcp.Tool{Name: "Echo", Description: "Return the input content as is"},
		Echo,
	)

	var httpHandler http.Handler
	switch mode {
	case "stdio":
		log.Print("Serving on stdio ...")
		if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
			log.Fatal(err)
		}
		return
	case "http":
		httpHandler = mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
			return server
		}, nil)
	case "sse":
		httpHandler = mcp.NewSSEHandler(func(_ *http.Request) *mcp.Server {
			return server
		}, nil)
	default:
		log.Fatalf("unsupported mode: %s (must be one of 'stdio', 'http', 'sse'", mode)
	}

	// http / sse
	log.Printf("Serving %s on %s ...", mode, listenAddr)
	if err := http.ListenAndServe(listenAddr, httpHandler); err != nil {
		log.Fatal(err)
	}
}

// EchoInput Echo 工具输入
type EchoInput struct {
	Content string `json:"content,omitempty"`
}

// EchoOutput Echo 工具输出
type EchoOutput struct {
	Content string `json:"content,omitempty"`
}

// Echo 原样返回输入内容
func Echo(_ context.Context, _ *mcp.CallToolRequest, in EchoInput) (*mcp.CallToolResult, EchoOutput, error) {
	return nil, EchoOutput{Content: in.Content}, nil
}
