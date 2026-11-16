package dockerx

import (
	"context"
	"errors"
	"io"

	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"

	"github.com/kagebit/kage/internal/model"
)

// Starts streams the IDs of containers as they start. It listens to Docker's event
// stream (no polling) and closes both channels when ctx ends or the stream breaks;
// the caller reconnects.
func (c *Client) Starts(ctx context.Context) (<-chan string, <-chan error) {
	res := c.api.Events(ctx, client.EventsListOptions{
		Filters: make(client.Filters).Add("type", string(events.ContainerEventType)).Add("event", string(events.ActionStart)),
	})
	ids := make(chan string)
	errs := make(chan error, 1)
	go func() {
		defer close(ids)
		defer close(errs)
		for {
			select {
			case <-ctx.Done():
				return
			case err, ok := <-res.Err:
				if ok && err != nil && !errors.Is(err, io.EOF) && ctx.Err() == nil {
					errs <- err
				}
				return
			case m, ok := <-res.Messages:
				if !ok {
					return
				}
				if m.Action != events.ActionStart || m.Actor.ID == "" {
					continue
				}
				select {
				case ids <- m.Actor.ID:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ids, errs
}

// Inspect returns one container as the rules see it.
func (c *Client) Inspect(ctx context.Context, id string) (model.Service, error) {
	res, err := c.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return model.Service{}, err
	}
	svc := toService(res.Container)
	c.distrustImageLabels(ctx, res.Container.Image, &svc)
	return svc, nil
}

// Stop is the only call in kage that changes a container; only internal/actions uses it.
func (c *Client) Stop(ctx context.Context, id string) error {
	_, err := c.api.ContainerStop(ctx, id, client.ContainerStopOptions{})
	return err
}
