package agentpb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/status"
)

func init() {
	encoding.RegisterCodec(jsonCodec{})
}

type jsonCodec struct{}

func (jsonCodec) Marshal(v interface{}) ([]byte, error)      { return json.Marshal(v) }
func (jsonCodec) Unmarshal(data []byte, v interface{}) error { return json.Unmarshal(data, v) }
func (jsonCodec) Name() string                               { return "json" }

// AppSpec describes a deployable container application.
type AppSpec struct {
	AppID string            `json:"app_id"`
	Image string            `json:"image"`
	Args  []string          `json:"args,omitempty"`
	Env   map[string]string `json:"env,omitempty"`
}

type DeployAppRequest struct {
	Spec         *AppSpec `json:"spec"`
	ForceRestart bool     `json:"force_restart"`
}

type DeployAppResponse struct {
	AppID  string `json:"app_id"`
	Status string `json:"status"`
}

type AppState struct {
	AppID       string `json:"app_id"`
	ContainerID string `json:"container_id"`
	Image       string `json:"image"`
	Status      string `json:"status"`
}

type GetAppsRequest struct{}

type GetAppsResponse struct {
	Apps []*AppState `json:"apps"`
}

type ControlAction string

const (
	ActionStop    ControlAction = "STOP"
	ActionRestart ControlAction = "RESTART"
	ActionDelete  ControlAction = "DELETE"
)

var validActions = map[ControlAction]struct{}{
	ActionStop:    {},
	ActionRestart: {},
	ActionDelete:  {},
}

func (a ControlAction) Validate() error {
	if _, ok := validActions[a]; !ok {
		return fmt.Errorf("invalid action %q", a)
	}
	return nil
}

type ControlAppRequest struct {
	AppID  string        `json:"app_id"`
	Action ControlAction `json:"action"`
}

type ControlAppResponse struct {
	AppID  string `json:"app_id"`
	Status string `json:"status"`
}

type UpdateHostnameRequest struct {
	Hostname string `json:"hostname"`
}

type UpdateHostnameResponse struct {
	Hostname string `json:"hostname"`
}

type HealthCheckRequest struct{}

type HealthCheckResponse struct {
	Version  string `json:"version"`
	Hostname string `json:"hostname"`
}

// WendyAgentClient is the client API for the WendyAgent service.
type WendyAgentClient interface {
	DeployApp(ctx context.Context, in *DeployAppRequest, opts ...grpc.CallOption) (*DeployAppResponse, error)
	GetApps(ctx context.Context, in *GetAppsRequest, opts ...grpc.CallOption) (*GetAppsResponse, error)
	ControlApp(ctx context.Context, in *ControlAppRequest, opts ...grpc.CallOption) (*ControlAppResponse, error)
	UpdateHostname(ctx context.Context, in *UpdateHostnameRequest, opts ...grpc.CallOption) (*UpdateHostnameResponse, error)
	HealthCheck(ctx context.Context, in *HealthCheckRequest, opts ...grpc.CallOption) (*HealthCheckResponse, error)
}

type wendyAgentClient struct {
	cc grpc.ClientConnInterface
}

func NewWendyAgentClient(cc grpc.ClientConnInterface) WendyAgentClient {
	return &wendyAgentClient{cc}
}

func (c *wendyAgentClient) DeployApp(ctx context.Context, in *DeployAppRequest, opts ...grpc.CallOption) (*DeployAppResponse, error) {
	out := new(DeployAppResponse)
	err := c.cc.Invoke(ctx, "/agent.WendyAgent/DeployApp", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *wendyAgentClient) GetApps(ctx context.Context, in *GetAppsRequest, opts ...grpc.CallOption) (*GetAppsResponse, error) {
	out := new(GetAppsResponse)
	err := c.cc.Invoke(ctx, "/agent.WendyAgent/GetApps", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *wendyAgentClient) ControlApp(ctx context.Context, in *ControlAppRequest, opts ...grpc.CallOption) (*ControlAppResponse, error) {
	out := new(ControlAppResponse)
	err := c.cc.Invoke(ctx, "/agent.WendyAgent/ControlApp", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *wendyAgentClient) UpdateHostname(ctx context.Context, in *UpdateHostnameRequest, opts ...grpc.CallOption) (*UpdateHostnameResponse, error) {
	out := new(UpdateHostnameResponse)
	err := c.cc.Invoke(ctx, "/agent.WendyAgent/UpdateHostname", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *wendyAgentClient) HealthCheck(ctx context.Context, in *HealthCheckRequest, opts ...grpc.CallOption) (*HealthCheckResponse, error) {
	out := new(HealthCheckResponse)
	err := c.cc.Invoke(ctx, "/agent.WendyAgent/HealthCheck", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// WendyAgentServer defines the server API.
type WendyAgentServer interface {
	DeployApp(context.Context, *DeployAppRequest) (*DeployAppResponse, error)
	GetApps(context.Context, *GetAppsRequest) (*GetAppsResponse, error)
	ControlApp(context.Context, *ControlAppRequest) (*ControlAppResponse, error)
	UpdateHostname(context.Context, *UpdateHostnameRequest) (*UpdateHostnameResponse, error)
	HealthCheck(context.Context, *HealthCheckRequest) (*HealthCheckResponse, error)
}

type UnimplementedWendyAgentServer struct{}

func (UnimplementedWendyAgentServer) DeployApp(context.Context, *DeployAppRequest) (*DeployAppResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method DeployApp not implemented")
}
func (UnimplementedWendyAgentServer) GetApps(context.Context, *GetAppsRequest) (*GetAppsResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method GetApps not implemented")
}
func (UnimplementedWendyAgentServer) ControlApp(context.Context, *ControlAppRequest) (*ControlAppResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ControlApp not implemented")
}
func (UnimplementedWendyAgentServer) UpdateHostname(context.Context, *UpdateHostnameRequest) (*UpdateHostnameResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method UpdateHostname not implemented")
}
func (UnimplementedWendyAgentServer) HealthCheck(context.Context, *HealthCheckRequest) (*HealthCheckResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method HealthCheck not implemented")
}

func RegisterWendyAgentServer(s *grpc.Server, srv WendyAgentServer) {
	s.RegisterService(&_WendyAgent_serviceDesc, srv)
}

var _WendyAgent_serviceDesc = grpc.ServiceDesc{
	ServiceName: "agent.WendyAgent",
	HandlerType: (*WendyAgentServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "DeployApp",
			Handler:    _WendyAgent_DeployApp_Handler,
		},
		{
			MethodName: "GetApps",
			Handler:    _WendyAgent_GetApps_Handler,
		},
		{
			MethodName: "ControlApp",
			Handler:    _WendyAgent_ControlApp_Handler,
		},
		{
			MethodName: "UpdateHostname",
			Handler:    _WendyAgent_UpdateHostname_Handler,
		},
		{
			MethodName: "HealthCheck",
			Handler:    _WendyAgent_HealthCheck_Handler,
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "agent.proto",
}

func _WendyAgent_DeployApp_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(DeployAppRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(WendyAgentServer).DeployApp(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/agent.WendyAgent/DeployApp",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(WendyAgentServer).DeployApp(ctx, req.(*DeployAppRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _WendyAgent_GetApps_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(GetAppsRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(WendyAgentServer).GetApps(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/agent.WendyAgent/GetApps",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(WendyAgentServer).GetApps(ctx, req.(*GetAppsRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _WendyAgent_ControlApp_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ControlAppRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if err := in.Action.Validate(); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	if interceptor == nil {
		return srv.(WendyAgentServer).ControlApp(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/agent.WendyAgent/ControlApp",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(WendyAgentServer).ControlApp(ctx, req.(*ControlAppRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _WendyAgent_UpdateHostname_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(UpdateHostnameRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(WendyAgentServer).UpdateHostname(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/agent.WendyAgent/UpdateHostname",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(WendyAgentServer).UpdateHostname(ctx, req.(*UpdateHostnameRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _WendyAgent_HealthCheck_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(HealthCheckRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(WendyAgentServer).HealthCheck(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/agent.WendyAgent/HealthCheck",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(WendyAgentServer).HealthCheck(ctx, req.(*HealthCheckRequest))
	}
	return interceptor(ctx, in, info, handler)
}

// Client dial helper -------------------------------------------------------

// DialOptions returns the minimum client call options that force usage of the JSON codec.
func DialOptions() []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithInsecure(),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(jsonCodec{})),
	}
}

// ServerOptions returns recommended server options to ensure JSON codec usage.
func ServerOptions() []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.ForceServerCodec(jsonCodec{}),
	}
}

// In-memory registry -------------------------------------------------------

// Registry provides a threadsafe store of app state; useful for tests.
type Registry struct {
	mu   sync.RWMutex
	data map[string]*AppState
}

func NewRegistry() *Registry {
	return &Registry{data: make(map[string]*AppState)}
}

func (r *Registry) Set(state *AppState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if state == nil || state.AppID == "" {
		return
	}
	r.data[state.AppID] = state
}

func (r *Registry) Delete(appID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.data, appID)
}

func (r *Registry) Snapshot() []*AppState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	results := make([]*AppState, 0, len(r.data))
	for _, v := range r.data {
		cp := *v
		results = append(results, &cp)
	}
	return results
}

// Validation helpers -------------------------------------------------------

func (r *DeployAppRequest) Validate() error {
	if r == nil {
		return errors.New("request cannot be nil")
	}
	if r.Spec == nil {
		return errors.New("spec is required")
	}
	if r.Spec.AppID == "" {
		return errors.New("spec.app_id is required")
	}
	if r.Spec.Image == "" {
		return errors.New("spec.image is required")
	}
	return nil
}
