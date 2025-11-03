package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/wendylabsinc/wendyos/tools/api/agentpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	containerNamePrefix = "wendy-app-"
	agentVersion        = "0.1.0"
)

type Options struct {
	NerdctlPath string
	Namespace   string
}

type Server struct {
	agentpb.UnimplementedWendyAgentServer
	opts     Options
	registry *agentpb.Registry
	mu       sync.Mutex
}

func New(opts Options) *Server {
	if opts.NerdctlPath == "" {
		opts.NerdctlPath = "nerdctl"
	}
	return &Server{
		opts:     opts,
		registry: agentpb.NewRegistry(),
	}
}

func (s *Server) DeployApp(ctx context.Context, req *agentpb.DeployAppRequest) (*agentpb.DeployAppResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	containerName := containerNameForApp(req.Spec.AppID)

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureNerdctl(ctx); err != nil {
		return nil, status.Errorf(codes.Internal, "nerdctl not available: %v", err)
	}

	// pull image first
	if err := s.runNerdctl(ctx, "pull", req.Spec.Image); err != nil {
		return nil, status.Errorf(codes.Internal, "pull image failed: %v", err)
	}

	// tear down existing container (if any)
	if err := s.removeContainer(ctx, containerName); err != nil {
		return nil, err
	}

	baseArgs := []string{
		"run", "-d",
		"--name", containerName,
		"--label", "wendy.app=true",
		"--label", fmt.Sprintf("wendy.app.id=%s", req.Spec.AppID),
		"--restart", "unless-stopped",
		"--privileged",
		"--network", "host",
		"--pid", "host",
	}

	// GPU / hardware access requirements: rely on privileged & host devices
	envArgs := make([]string, 0, len(req.Spec.Env)*2)
	for k, v := range req.Spec.Env {
		envArgs = append(envArgs, "-e", fmt.Sprintf("%s=%s", k, v))
	}
	args := append(baseArgs, envArgs...)
	args = append(args, req.Spec.Image)
	args = append(args, req.Spec.Args...)

	cmd := s.nerdctlCmd(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, status.Errorf(codes.Internal, "run container failed: %v (%s)", err, strings.TrimSpace(stderr.String()))
	}

	s.registry.Set(&agentpb.AppState{
		AppID:  req.Spec.AppID,
		Image:  req.Spec.Image,
		Status: "RUNNING",
	})

	return &agentpb.DeployAppResponse{
		AppID:  req.Spec.AppID,
		Status: "DEPLOYED",
	}, nil
}

func (s *Server) GetApps(ctx context.Context, _ *agentpb.GetAppsRequest) (*agentpb.GetAppsResponse, error) {
	if err := s.ensureNerdctl(ctx); err != nil {
		return nil, status.Errorf(codes.Internal, "nerdctl not available: %v", err)
	}

	apps, err := s.listContainers(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list containers failed: %v", err)
	}
	return &agentpb.GetAppsResponse{Apps: apps}, nil
}

func (s *Server) ControlApp(ctx context.Context, req *agentpb.ControlAppRequest) (*agentpb.ControlAppResponse, error) {
	if req == nil || req.AppID == "" {
		return nil, status.Error(codes.InvalidArgument, "app_id is required")
	}
	if err := req.Action.Validate(); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	containerName := containerNameForApp(req.AppID)

	if err := s.ensureNerdctl(ctx); err != nil {
		return nil, status.Errorf(codes.Internal, "nerdctl not available: %v", err)
	}

	var err error

	switch req.Action {
	case agentpb.ActionStop:
		err = s.runNerdctl(ctx, "stop", containerName)
	case agentpb.ActionRestart:
		err = s.runNerdctl(ctx, "restart", containerName)
	case agentpb.ActionDelete:
		err = s.removeContainer(ctx, containerName)
		s.registry.Delete(req.AppID)
	default:
		err = status.Error(codes.InvalidArgument, "unsupported action")
	}

	if err != nil {
		return nil, err
	}

	return &agentpb.ControlAppResponse{
		AppID:  req.AppID,
		Status: string(req.Action),
	}, nil
}

func (s *Server) UpdateHostname(ctx context.Context, req *agentpb.UpdateHostnameRequest) (*agentpb.UpdateHostnameResponse, error) {
	if req == nil || strings.TrimSpace(req.Hostname) == "" {
		return nil, status.Error(codes.InvalidArgument, "hostname is required")
	}
	hostname := strings.TrimSpace(req.Hostname)
	if err := s.execHost(ctx, "hostnamectl", "set-hostname", hostname); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to set hostname: %v", err)
	}
	// Restart avahi to pick up new hostname
	if err := s.execHost(ctx, "systemctl", "restart", "avahi-daemon"); err != nil {
		log.Printf("warning: failed to restart avahi-daemon: %v", err)
	}
	return &agentpb.UpdateHostnameResponse{Hostname: hostname}, nil
}

func (s *Server) HealthCheck(ctx context.Context, _ *agentpb.HealthCheckRequest) (*agentpb.HealthCheckResponse, error) {
	name, _ := s.execHostOutput(ctx, "hostname")
	return &agentpb.HealthCheckResponse{
		Version:  agentVersion,
		Hostname: strings.TrimSpace(name),
	}, nil
}

func (s *Server) ensureNerdctl(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, s.opts.NerdctlPath, "--version")
	if s.opts.Namespace != "" {
		cmd.Args = append([]string{s.opts.NerdctlPath, "--namespace", s.opts.Namespace}, cmd.Args[1:]...)
	}
	return cmd.Run()
}

func (s *Server) nerdctlCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmdArgs := []string{s.opts.NerdctlPath}
	if s.opts.Namespace != "" {
		cmdArgs = append(cmdArgs, "--namespace", s.opts.Namespace)
	}
	cmdArgs = append(cmdArgs, args...)
	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	cmd.Env = append(os.Environ(), "NERDCTL_ENABLE_HOST_NIC=1")
	return cmd
}

func (s *Server) runNerdctl(ctx context.Context, args ...string) error {
	cmd := s.nerdctlCmd(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return status.Errorf(codes.Internal, msg)
	}
	return nil
}

func (s *Server) removeContainer(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("container name required")
	}
	// stop if running
	_ = s.runNerdctl(ctx, "stop", name)
	// remove
	err := s.runNerdctl(ctx, "rm", name)
	if err != nil {
		// ignore if does not exist
		if status.Code(err) == codes.Internal && strings.Contains(err.Error(), "No such container") {
			return nil
		}
		return err
	}
	return nil
}

func (s *Server) listContainers(ctx context.Context) ([]*agentpb.AppState, error) {
	args := []string{
		"ps", "-a",
		"--format", "{{json .}}",
		"--filter", "label=wendy.app=true",
	}
	cmd := s.nerdctlCmd(ctx, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	var apps []*agentpb.AppState
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Bytes()
		var entry nerdctlContainer
		if err := json.Unmarshal(line, &entry); err != nil {
			log.Printf("failed to parse nerdctl output: %v (line=%s)", err, line)
			continue
		}
		appID := entry.Labels["wendy.app.id"]
		if appID == "" {
			appID = strings.TrimPrefix(entry.Name, containerNamePrefix)
		}
		apps = append(apps, &agentpb.AppState{
			AppID:       appID,
			ContainerID: entry.ID,
			Image:       entry.Image,
			Status:      entry.State,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return apps, nil
}

func containerNameForApp(appID string) string {
	sanitized := strings.ToLower(appID)
	sanitized = strings.ReplaceAll(sanitized, " ", "-")
	return containerNamePrefix + sanitized
}

func (s *Server) execHost(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Run()
}

func (s *Server) execHostOutput(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	return string(out), err
}

// LoggingInterceptor logs incoming requests.
func LoggingInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()
	resp, err := handler(ctx, req)
	if err != nil {
		log.Printf("rpc=%s duration=%s err=%v", info.FullMethod, time.Since(start), err)
	} else {
		log.Printf("rpc=%s duration=%s", info.FullMethod, time.Since(start))
	}
	return resp, err
}

type nerdctlContainer struct {
	ID     string            `json:"ID"`
	Name   string            `json:"Names"`
	Image  string            `json:"Image"`
	State  string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}
