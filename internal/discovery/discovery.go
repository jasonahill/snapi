package discovery

import (
	"context"
	"fmt"
	"time"

	"github.com/authenticity-labs/snapi/internal/cache"
	"github.com/authenticity-labs/snapi/internal/implementations"
	"github.com/authenticity-labs/snapi/internal/model"
	"github.com/authenticity-labs/snapi/internal/namespaces"
	"github.com/authenticity-labs/snapi/internal/provider/amazon"
	"github.com/authenticity-labs/snapi/internal/provider/cloudflare"
	"github.com/authenticity-labs/snapi/internal/providers"
)

func All(ctx context.Context, force bool) (model.ObjectGraph, error) {
	if err := cache.SaveNamespaceGraph(namespaces.Graph()); err != nil {
		return model.ObjectGraph{}, err
	}
	if err := cache.SaveProviderGraph(providers.Graph()); err != nil {
		return model.ObjectGraph{}, err
	}
	if err := cache.SaveImplementationGraph(implementations.Graph()); err != nil {
		return model.ObjectGraph{}, err
	}

	if !force {
		if graph, err := cache.LoadObjectGraph(); err == nil && cache.ObjectGraphFresh(graph) {
			return graph, nil
		}
	}

	objects := []model.Object{}
	var failures []string
	successes := 0

	for _, discover := range []func(context.Context) ([]model.Object, error){
		amazon.Discover,
		cloudflare.Discover,
	} {
		discovered, err := discover(ctx)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		successes++
		objects = append(objects, discovered...)
	}

	if successes == 0 && len(failures) > 0 {
		return model.ObjectGraph{}, fmt.Errorf("discovery failed: %s", failures[0])
	}

	graph := model.ObjectGraph{GeneratedAt: time.Now().UTC(), Objects: objects}
	if err := cache.SaveObjectGraph(graph); err != nil {
		return model.ObjectGraph{}, err
	}

	return graph, nil
}

func Find(ctx context.Context, namespace, resource string) (model.Object, error) {
	if graph, err := cache.LoadObjectGraph(); err == nil {
		for _, object := range graph.Objects {
			if object.Namespace == namespace && object.ID == resource {
				return object, nil
			}
		}
	}

	if graph, err := All(ctx, false); err == nil {
		for _, object := range graph.Objects {
			if object.Namespace == namespace && object.ID == resource {
				return object, nil
			}
		}
	}

	switch namespace {
	case "amazon":
		object, err := amazon.DiscoverOne(ctx, resource)
		if err != nil {
			return model.Object{}, err
		}
		_, _ = All(ctx, true)
		return object, nil
	case "cloudflare":
		object, err := cloudflare.DiscoverOne(ctx, resource)
		if err != nil {
			return model.Object{}, err
		}
		_, _ = All(ctx, true)
		return object, nil
	default:
		return model.Object{}, fmt.Errorf("namespace %q discovery is not implemented", namespace)
	}
}
