package reims

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Nwflower/reims-go/internal/config"
	rt "github.com/Nwflower/reims-go/internal/runtime"
)

// Client wraps reims-ctl invocations using an isolated portable runtime.
type Client struct {
	Binary string
	Env    []string
}

func NewClient(cfg *config.Config, installed rt.Installed) *Client {
	return &Client{
		Binary: installed.ReimsCtlPath(),
		Env:    rt.BuildChildEnv(cfg, installed),
	}
}

type CreateOpts struct {
	Name       string `json:"name"`
	Dir        string `json:"dir,omitempty"`
	MacOS      string `json:"macos,omitempty"`
	CPUs       int    `json:"cpus,omitempty"`
	Memory     string `json:"memory,omitempty"`
	DiskSize   string `json:"disk_size,omitempty"`
	Disk       string `json:"disk,omitempty"`
	DiskMode   string `json:"disk_mode,omitempty"`
	Graphics   string `json:"graphics,omitempty"`
	GPU        string `json:"gpu,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	Displays   int    `json:"displays,omitempty"`
	Borderless *bool  `json:"borderless,omitempty"`
	Audio      *bool  `json:"audio,omitempty"`
	Network    *bool  `json:"network,omitempty"`
	SSHPort    int    `json:"ssh_port,omitempty"`
	Logs       *bool  `json:"logs,omitempty"`
	Start      bool   `json:"start,omitempty"`
}

type SetOpts struct {
	Name       string `json:"name"`
	CPUs       int    `json:"cpus,omitempty"`
	Memory     string `json:"memory,omitempty"`
	Graphics   string `json:"graphics,omitempty"`
	GPU        string `json:"gpu,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	Displays   int    `json:"displays,omitempty"`
	Borderless *bool  `json:"borderless,omitempty"`
	Audio      *bool  `json:"audio,omitempty"`
	Network    *bool  `json:"network,omitempty"`
	SSHPort    *int   `json:"ssh_port,omitempty"`
	Logs       *bool  `json:"logs,omitempty"`
	ExtraArgs  string `json:"extra_args,omitempty"`
}

// BuildCreateArgs converts CreateOpts into deterministic reims-ctl CLI arguments.
func BuildCreateArgs(o CreateOpts) ([]string, error) {
	if strings.TrimSpace(o.Name) == "" {
		return nil, fmt.Errorf("vm name is required")
	}
	args := []string{"create", o.Name}
	if o.Dir != "" {
		args = append(args, "--dir", o.Dir)
	}
	if o.MacOS != "" {
		args = append(args, "--macos", o.MacOS)
	}
	if o.CPUs > 0 {
		args = append(args, "--cpus", strconv.Itoa(o.CPUs))
	}
	if o.Memory != "" {
		args = append(args, "--memory", o.Memory)
	}
	if o.DiskSize != "" {
		args = append(args, "--disk-size", o.DiskSize)
	}
	if o.Disk != "" {
		args = append(args, "--disk", o.Disk)
	}
	if o.DiskMode != "" {
		args = append(args, "--disk-mode", o.DiskMode)
	}
	if o.Graphics != "" {
		args = append(args, "--graphics", o.Graphics)
	}
	if o.GPU != "" {
		args = append(args, "--gpu", o.GPU)
	}
	if o.Resolution != "" {
		args = append(args, "--resolution", o.Resolution)
	}
	if o.Displays > 0 {
		args = append(args, "--displays", strconv.Itoa(o.Displays))
	}
	if o.Borderless != nil {
		args = append(args, "--borderless", strconv.FormatBool(*o.Borderless))
	}
	if o.Audio != nil {
		args = append(args, "--audio", strconv.FormatBool(*o.Audio))
	}
	if o.Network != nil {
		args = append(args, "--network", strconv.FormatBool(*o.Network))
	}
	if o.SSHPort > 0 {
		args = append(args, "--ssh-port", strconv.Itoa(o.SSHPort))
	}
	if o.Logs != nil {
		args = append(args, "--logs", strconv.FormatBool(*o.Logs))
	}
	if o.Start {
		args = append(args, "--start")
	}
	return args, nil
}

// BuildSetArgs converts SetOpts into reims-ctl set CLI arguments.
func BuildSetArgs(o SetOpts) ([]string, error) {
	if strings.TrimSpace(o.Name) == "" {
		return nil, fmt.Errorf("vm name is required")
	}
	args := []string{"set", o.Name}
	if o.CPUs > 0 {
		args = append(args, "--cpus", strconv.Itoa(o.CPUs))
	}
	if o.Memory != "" {
		args = append(args, "--memory", o.Memory)
	}
	if o.Graphics != "" {
		args = append(args, "--graphics", o.Graphics)
	}
	if o.GPU != "" {
		args = append(args, "--gpu", o.GPU)
	}
	if o.Resolution != "" {
		args = append(args, "--resolution", o.Resolution)
	}
	if o.Displays > 0 {
		args = append(args, "--displays", strconv.Itoa(o.Displays))
	}
	if o.Borderless != nil {
		args = append(args, "--borderless", strconv.FormatBool(*o.Borderless))
	}
	if o.Audio != nil {
		args = append(args, "--audio", strconv.FormatBool(*o.Audio))
	}
	if o.Network != nil {
		args = append(args, "--network", strconv.FormatBool(*o.Network))
	}
	if o.SSHPort != nil {
		args = append(args, "--ssh-port", strconv.Itoa(*o.SSHPort))
	}
	if o.Logs != nil {
		args = append(args, "--logs", strconv.FormatBool(*o.Logs))
	}
	if o.ExtraArgs != "" {
		args = append(args, "--extra-args", o.ExtraArgs)
	}
	return args, nil
}

func (c *Client) run(ctx context.Context, stdout, stderr io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, c.Binary, args...)
	cmd.Env = c.Env
	if stdout != nil {
		cmd.Stdout = stdout
	}
	if stderr != nil {
		cmd.Stderr = stderr
	}
	return cmd.Run()
}

func (c *Client) ListRaw(ctx context.Context) ([]map[string]any, error) {
	var out, errBuf bytes.Buffer
	if err := c.run(ctx, &out, &errBuf, "list", "--json"); err != nil {
		return nil, fmt.Errorf("reims-ctl list: %w (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	var list []map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &list); err != nil {
		return nil, fmt.Errorf("parse list --json: %w", err)
	}
	return list, nil
}

func (c *Client) Create(ctx context.Context, o CreateOpts, stdout, stderr io.Writer) error {
	args, err := BuildCreateArgs(o)
	if err != nil {
		return err
	}
	return c.run(ctx, stdout, stderr, args...)
}

func (c *Client) Set(ctx context.Context, o SetOpts, stdout, stderr io.Writer) error {
	args, err := BuildSetArgs(o)
	if err != nil {
		return err
	}
	return c.run(ctx, stdout, stderr, args...)
}

func (c *Client) Start(ctx context.Context, name string, stdout, stderr io.Writer) error {
	return c.run(ctx, stdout, stderr, "start", name)
}

func (c *Client) Stop(ctx context.Context, name string, stdout, stderr io.Writer) error {
	return c.run(ctx, stdout, stderr, "stop", name)
}

func (c *Client) Eject(ctx context.Context, name string, stdout, stderr io.Writer) error {
	return c.run(ctx, stdout, stderr, "eject", name)
}

func (c *Client) Delete(ctx context.Context, name string, keepFiles bool, stdout, stderr io.Writer) error {
	args := []string{"delete", name}
	if keepFiles {
		args = append(args, "--keep-files")
	}
	return c.run(ctx, stdout, stderr, args...)
}
