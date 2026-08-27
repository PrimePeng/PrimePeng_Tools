// Package pluginapi defines the shared contract between the host (admin
// backend) and plugins built with HashiCorp go-plugin.
//
// Both the host and every plugin import this package. A plugin implements the
// ToolPlugin interface and serves it via go-plugin's gRPC mode. The wire
// format is defined in pb/pluginapi.proto and generated into the pb
// sub-package; the adapters below convert between the ergonomic
// ToolPlugin/PluginRequest/PluginResponse types and the generated protobuf
// types so plugin authors never touch protobuf directly.
package pluginapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/glebarez/sqlite"
	"github.com/hashicorp/go-plugin"
	"gongju-admin/backend/pkg/pluginapi/pb"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// Handshake is shared by host and plugin. go-plugin automatically sets the
// magic-cookie environment variable on the child process, so a plugin binary
// only needs to call plugin.Serve with this config.
var Handshake = plugin.HandshakeConfig{
	ProtocolVersion:  1,
	MagicCookieKey:   "GONGJU_PLUGIN_MAGIC",
	MagicCookieValue: "gongju-admin",
}

// Route describes a single HTTP endpoint exposed by a plugin.
type Route struct {
	Method  string `json:"method"`  // GET / POST / PUT / DELETE ...
	Path    string `json:"path"`    // plugin-relative, must start with "/", e.g. "/ping"
	Summary string `json:"summary"` // human readable description
	Public  bool   `json:"public"`  // if true, mounted without auth (default: behind JWT)
}

// PluginRequest is the HTTP request handed to a plugin.
type PluginRequest struct {
	Method string              `json:"method"`
	Path   string              `json:"path"`  // full request path seen on the host
	Route  string              `json:"route"` // the plugin's registered route pattern
	Query  map[string][]string `json:"query"`
	Header http.Header         `json:"header"`
	Body   []byte              `json:"body"`
}

// PluginResponse is what a plugin returns for a handled request.
type PluginResponse struct {
	StatusCode int         `json:"status_code"`
	Header     http.Header `json:"header"`
	Body       []byte      `json:"body"`
}

// ToolPlugin is the contract every plugin must implement.
type ToolPlugin interface {
	// Name returns the unique, URL-safe plugin identifier (e.g. "weather").
	Name() (string, error)
	// Version returns the plugin version string.
	Version() (string, error)
	// Routes returns the HTTP routes the plugin wants mounted.
	Routes() ([]Route, error)
	// Handle processes a single request for one of the plugin's routes.
	Handle(req PluginRequest) (*PluginResponse, error)
}

// ---------------------------------------------------------------------------
// go-plugin gRPC wiring (shared by host client and plugin server)
// ---------------------------------------------------------------------------

// ToolPluginGo adapts a ToolPlugin implementation to go-plugin's GRPCPlugin
// interface. On the host side Impl is nil (only the client runs); on the
// plugin side Impl is the concrete implementation.
//
// Embedding NetRPCUnsupportedPlugin disables the legacy net/rpc transport so
// the plugin is served exclusively over gRPC.
type ToolPluginGo struct {
	plugin.NetRPCUnsupportedPlugin
	Impl ToolPlugin
}

// GRPCServer runs inside the plugin process: it registers our service
// implementation on the shared gRPC server go-plugin provides.
func (p *ToolPluginGo) GRPCServer(_ *plugin.GRPCBroker, s *grpc.Server) error {
	pb.RegisterToolPluginServer(s, &grpcServer{impl: p.Impl})
	return nil
}

// GRPCClient runs inside the host process: it returns a ToolPlugin client
// backed by the plugin's gRPC connection.
func (p *ToolPluginGo) GRPCClient(_ context.Context, _ *plugin.GRPCBroker, c *grpc.ClientConn) (interface{}, error) {
	return &grpcClient{client: pb.NewToolPluginClient(c)}, nil
}

// grpcServer adapts a ToolPlugin to the generated pb.ToolPluginServer.
type grpcServer struct {
	pb.UnimplementedToolPluginServer
	impl ToolPlugin
}

func (s *grpcServer) Name(_ context.Context, _ *pb.Empty) (*pb.NameResp, error) {
	v, err := s.impl.Name()
	return &pb.NameResp{Name: v}, err
}

func (s *grpcServer) Version(_ context.Context, _ *pb.Empty) (*pb.VersionResp, error) {
	v, err := s.impl.Version()
	return &pb.VersionResp{Version: v}, err
}

func (s *grpcServer) Routes(_ context.Context, _ *pb.Empty) (*pb.RoutesResp, error) {
	rs, err := s.impl.Routes()
	if err != nil {
		return nil, err
	}
	out := make([]*pb.Route, 0, len(rs))
	for _, r := range rs {
		out = append(out, &pb.Route{
			Method:  r.Method,
			Path:    r.Path,
			Summary: r.Summary,
			Public:  r.Public,
		})
	}
	return &pb.RoutesResp{Routes: out}, nil
}

func (s *grpcServer) Handle(_ context.Context, req *pb.PluginRequest) (*pb.PluginResponse, error) {
	in := PluginRequest{
		Method: req.GetMethod(),
		Path:   req.GetPath(),
		Route:  req.GetRoute(),
		Query:  toStringMap(req.GetQuery()),
		Header: toHeader(req.GetHeader()),
		Body:   req.GetBody(),
	}
	resp, err := s.impl.Handle(in)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		resp = &PluginResponse{}
	}
	return &pb.PluginResponse{
		StatusCode: int32(resp.StatusCode),
		Header:     fromHeader(resp.Header),
		Body:       resp.Body,
	}, nil
}

// grpcClient adapts the generated pb.ToolPluginClient to the ToolPlugin
// interface used on the host side.
type grpcClient struct {
	client pb.ToolPluginClient
}

func (c *grpcClient) Name() (string, error) {
	r, err := c.client.Name(context.Background(), &pb.Empty{})
	if err != nil {
		return "", err
	}
	return r.GetName(), nil
}

func (c *grpcClient) Version() (string, error) {
	r, err := c.client.Version(context.Background(), &pb.Empty{})
	if err != nil {
		return "", err
	}
	return r.GetVersion(), nil
}

func (c *grpcClient) Routes() ([]Route, error) {
	r, err := c.client.Routes(context.Background(), &pb.Empty{})
	if err != nil {
		return nil, err
	}
	out := make([]Route, 0, len(r.GetRoutes()))
	for _, x := range r.GetRoutes() {
		out = append(out, Route{
			Method:  x.GetMethod(),
			Path:    x.GetPath(),
			Summary: x.GetSummary(),
			Public:  x.GetPublic(),
		})
	}
	return out, nil
}

func (c *grpcClient) Handle(req PluginRequest) (*PluginResponse, error) {
	in := &pb.PluginRequest{
		Method: req.Method,
		Path:   req.Path,
		Route:  req.Route,
		Query:  fromStringMap(req.Query),
		Header: fromHeader(req.Header),
		Body:   req.Body,
	}
	out, err := c.client.Handle(context.Background(), in)
	if err != nil {
		return nil, err
	}
	return &PluginResponse{
		StatusCode: int(out.GetStatusCode()),
		Header:     toHeader(out.GetHeader()),
		Body:       out.GetBody(),
	}, nil
}

// ---------------------------------------------------------------------------
// Conversions between ergonomic types and generated protobuf types
// ---------------------------------------------------------------------------

func toStringMap(m map[string]*pb.StringList) map[string][]string {
	if m == nil {
		return nil
	}
	out := make(map[string][]string, len(m))
	for k, v := range m {
		if v == nil {
			out[k] = nil
			continue
		}
		out[k] = v.GetValues()
	}
	return out
}

func fromStringMap(m map[string][]string) map[string]*pb.StringList {
	if m == nil {
		return nil
	}
	out := make(map[string]*pb.StringList, len(m))
	for k, v := range m {
		out[k] = &pb.StringList{Values: v}
	}
	return out
}

// toHeader turns protobuf string-list map into an http.Header (preserving
// repeated values per key via Add).
func toHeader(m map[string]*pb.StringList) http.Header {
	h := make(http.Header)
	for k, v := range m {
		if v == nil {
			continue
		}
		for _, s := range v.GetValues() {
			h.Add(k, s)
		}
	}
	return h
}

// fromHeader turns an http.Header into the protobuf string-list map.
func fromHeader(h http.Header) map[string]*pb.StringList {
	if h == nil {
		return nil
	}
	out := make(map[string]*pb.StringList, len(h))
	for k, vs := range h {
		out[k] = &pb.StringList{Values: vs}
	}
	return out
}

// ---------------------------------------------------------------------------
// Response helpers for plugin authors
// ---------------------------------------------------------------------------

// JSON builds a PluginResponse with a JSON-encoded body.
func JSON(status int, v interface{}) (*PluginResponse, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &PluginResponse{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json; charset=utf-8"}},
		Body:       b,
	}, nil
}

// Text builds a PluginResponse with a plain-text body.
func Text(status int, s string) (*PluginResponse, error) {
	return &PluginResponse{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"text/plain; charset=utf-8"}},
		Body:       []byte(s),
	}, nil
}

// OpenPluginDB opens the plugin's own dedicated SQLite database. The host
// injects the file path via the GONGJU_PLUGIN_DB_PATH environment variable
// when it starts the plugin subprocess, so every plugin gets an isolated
// data file (plugins/data/<name>.db) with its own tables.
//
// When models are supplied, AutoMigrate runs on them so the plugin's tables
// are created/updated automatically on first use. The returned *gorm.DB is
// safe to keep at package scope and reuse across requests.
func OpenPluginDB(dest ...interface{}) (*gorm.DB, error) {
	path := os.Getenv("GONGJU_PLUGIN_DB_PATH")
	if path == "" {
		return nil, fmt.Errorf("GONGJU_PLUGIN_DB_PATH 未设置：宿主未注入插件数据库路径")
	}
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("打开插件数据库 %s 失败: %w", path, err)
	}
	if len(dest) > 0 {
		if err := db.AutoMigrate(dest...); err != nil {
			return nil, fmt.Errorf("插件表迁移失败: %w", err)
		}
	}
	return db, nil
}
