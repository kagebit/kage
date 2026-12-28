// Package dockerx is the only package that imports the Docker SDK.
package dockerx

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/kagebit/kage/internal/model"
)

type Client struct{ api *client.Client }

// New connects using the standard DOCKER_HOST environment, like the docker CLI.
func New() (*Client, error) {
	api, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}
	return &Client{api: api}, nil
}

func (c *Client) Close() { _ = c.api.Close() }

func (c *Client) Ping(ctx context.Context) error {
	_, err := c.api.Ping(ctx, client.PingOptions{})
	return err
}

// ListServices inspects every running container.
func (c *Client) ListServices(ctx context.Context) ([]model.Service, error) {
	list, err := c.api.ContainerList(ctx, client.ContainerListOptions{})
	if err != nil {
		return nil, err
	}
	out := make([]model.Service, 0, len(list.Items))
	for _, item := range list.Items {
		res, err := c.api.ContainerInspect(ctx, item.ID, client.ContainerInspectOptions{})
		if errdefs.IsNotFound(err) {
			continue // the container stopped between the list and the inspect
		}
		if err != nil {
			return nil, err // never report "all clear" for containers kage could not look at
		}
		svc := toService(res.Container)
		c.distrustImageLabels(ctx, res.Container.Image, &svc)
		out = append(out, svc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// toService maps an inspect result to the model. It deliberately ignores Config.Env:
// kage never reads the environment of a running container (THREAT_MODEL T-I3).
func toService(in container.InspectResponse) model.Service {
	name := strings.TrimPrefix(in.Name, "/")
	svc := model.Service{
		Name:        name,
		Container:   name,
		Source:      model.SourceRuntime,
		ContainerID: in.ID,
	}
	for _, m := range in.Mounts {
		svc.Mounts = append(svc.Mounts, model.Mount{Source: m.Source, Target: m.Destination, ReadOnly: !m.RW})
	}
	if cfg := in.Config; cfg != nil {
		svc.Image = cfg.Image
		if name := cfg.Labels["com.docker.compose.service"]; name != "" {
			svc.Name = name
		}
		svc.ComposeFile, _, _ = strings.Cut(cfg.Labels["com.docker.compose.project.config_files"], ",")
		if svc.ComposeFile != "" {
			svc.ComposeFiles = strings.Split(cfg.Labels["com.docker.compose.project.config_files"], ",")
			svc.ComposeProject = cfg.Labels["com.docker.compose.project"]
			svc.ComposeWorkDir = cfg.Labels["com.docker.compose.project.working_dir"]
		}
		hc := cfg.Healthcheck
		svc.HasHealthcheck = hc != nil && len(hc.Test) > 0 && hc.Test[0] != "NONE"
	}
	if hc := in.HostConfig; hc != nil {
		svc.Privileged = hc.Privileged
		svc.NetworkMode = string(hc.NetworkMode)
		svc.MemoryLimit = hc.Memory
		svc.RestartPolicy = string(hc.RestartPolicy.Name)
	}
	// What the daemon actually bound is the truth (`docker run -P` leaves PortBindings empty).
	// PortBindings is the fallback for containers without network settings.
	var bound network.PortMap
	if in.NetworkSettings != nil && len(in.NetworkSettings.Ports) > 0 {
		bound = in.NetworkSettings.Ports
	} else if in.HostConfig != nil {
		bound = in.HostConfig.PortBindings
	}
	for port, bindings := range bound {
		for _, b := range bindings {
			p := model.Port{ContainerPort: port.Num(), Proto: string(port.Proto()), Exposure: model.ExposureAll}
			if n, err := strconv.ParseUint(b.HostPort, 10, 16); err == nil {
				p.HostPort = uint16(n)
			}
			if b.HostIP.IsValid() && !b.HostIP.IsUnspecified() {
				p.HostIP = b.HostIP.String()
				p.Exposure = model.ExposureSpecific
				if b.HostIP.IsLoopback() {
					p.Exposure = model.ExposureLoopback
				}
			}
			if !slices.Contains(svc.Ports, p) { // 0.0.0.0 and :: are one binding
				svc.Ports = append(svc.Ports, p)
			}
		}
	}
	sort.Slice(svc.Ports, func(i, j int) bool { return svc.Ports[i].ContainerPort < svc.Ports[j].ContainerPort })
	return svc
}

// distrustImageLabels drops the compose file of a container whose compose labels came
// from its image: Docker copies image labels to the container, so an image could claim
// to be a service of someone else's compose file and inherit its allowlist entries.
func (c *Client) distrustImageLabels(ctx context.Context, imageID string, svc *model.Service) {
	if svc.ComposeFile == "" {
		return
	}
	res, err := c.api.ImageInspect(ctx, imageID)
	if err != nil || res.Config == nil {
		forgetCompose(svc) // cannot tell: treat it as a plain docker run
		return
	}
	for k := range res.Config.Labels {
		if strings.HasPrefix(k, "com.docker.compose.") {
			forgetCompose(svc)
			return
		}
	}
}

func forgetCompose(svc *model.Service) {
	svc.ComposeFile, svc.ComposeProject, svc.ComposeWorkDir, svc.ComposeFiles = "", "", "", nil
}

// FirewallBackend is the firewall driver Docker reports ("iptables" or "nftables"), or ""
// when the daemon is older than 28.1 or cannot be asked.
func (c *Client) FirewallBackend(ctx context.Context) string {
	res, err := c.api.Info(ctx, client.InfoOptions{})
	if err != nil || res.Info.FirewallBackend == nil {
		return ""
	}
	return res.Info.FirewallBackend.Driver
}
