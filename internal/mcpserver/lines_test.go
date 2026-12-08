package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.xchunk.org/vela-mcp/internal/access"
	"go.xchunk.org/vela-mcp/internal/app"
	"go.xchunk.org/vela-mcp/internal/catalog"
	"go.xchunk.org/vela/api"
)

type lineGateway struct {
	app.Gateway
	data string
}

func (g *lineGateway) Open(context.Context, access.Credential) (app.Gateway, error) { return g, nil }
func (g *lineGateway) Stat(_ context.Context, p string) (*api.Object, error) {
	h := sha256.Sum256([]byte(g.data))
	return &api.Object{Path: p, Size: int64(len(g.data)), SHA256: hex.EncodeToString(h[:]), Revision: 5, ContentType: "text/plain; charset=utf-8"}, nil
}
func (g *lineGateway) Download(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(g.data)), nil
}

func lineSession(t *testing.T, data string, budget int64) *mcp.ClientSession {
	t.Helper()
	svc := &app.Service{
		Resolver: access.Static{Identity: access.Identity{Subject: "lines", Scope: api.ScopeRO, Credential: access.NewCredential("fixture-only")}},
		Gateways: &lineGateway{data: data},
		Limits:   app.Limits{MaxReadBytes: 32 << 10},
	}
	return connect(t, NewWithTransfers(svc, catalog.Defaults(), time.Second, nil, budget))
}

func TestReadFileLineWindow(t *testing.T) {
	session := lineSession(t, "one\ntwo\nthree\n", 0)
	data := retrievalData(t, retrievalCall(t, session, "read_file", map[string]any{"path": "a.txt", "start_line": 2, "line_count": 1}))
	if data["content"] != "two\n" || data["start_line"] != float64(2) || data["end_line"] != float64(2) ||
		data["next_line"] != float64(3) || data["truncated"] != true || data["revision"] != float64(5) {
		t.Fatalf("window = %v", data)
	}
	if _, ok := data["total_lines"]; ok {
		t.Fatal("total_lines reported before the end was read")
	}
	data = retrievalData(t, retrievalCall(t, session, "read_file", map[string]any{"path": "a.txt", "start_line": 3}))
	if next, ok := data["next_line"]; !ok || next != nil || data["total_lines"] != float64(3) || data["truncated"] != false {
		t.Fatalf("final window = %v; want next_line null and total_lines 3", data)
	}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_file", Arguments: map[string]any{"path": "a.txt", "start_line": 1, "encoding": "base64"}})
	if err != nil || !res.IsError {
		t.Fatalf("base64 line window = %+v, %v; want a tool error", res, err)
	}
}

func TestReadFileLineWindowFitsTheBudget(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 400; i++ {
		fmt.Fprintf(&b, "line %03d with some padding text\n", i)
	}
	session := lineSession(t, b.String(), 4096)
	data := retrievalData(t, retrievalCall(t, session, "read_file", map[string]any{"path": "a.txt", "start_line": 10, "line_count": 400}))
	end := int(data["end_line"].(float64))
	content := data["content"].(string)
	if end <= 10 || end >= 400 || data["next_line"] != float64(end+1) || strings.Count(content, "\n") != end-9 ||
		!strings.HasPrefix(content, "line 010 ") || !strings.HasSuffix(content, fmt.Sprintf("line %03d with some padding text\n", end)) {
		t.Fatalf("budgeted window ends at %d: %v", end, data)
	}
}
