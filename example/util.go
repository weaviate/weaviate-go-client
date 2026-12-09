package example

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/weaviate/weaviate-go-client/v6"
	"github.com/weaviate/weaviate-go-client/v6/cluster"
	"github.com/weaviate/weaviate-go-client/v6/collections"
)

// Number of nodes in a default WCD cluster.
const defaultNodeCount = 3

// ID of this CI run.
var ciID = time.Now().UnixNano()

// Creates a new collection with ciID appended to its name. Defer drop before
// checking the error; it's always not nil and ensures we clear up after ever run.
func CreateCollection(ctx context.Context, c *weaviate.Client, cc collections.Collection) (h *collections.Handle, drop func(), err error) {
	// Delete collection without CI ID in case an earlier run left it there.
	c.Collections.Delete(ctx, cc.Name)

	cc.Name = fmt.Sprintf("%s_%d", cc.Name, ciID)
	h, err = c.Collections.Create(ctx, cc)
	if err != nil {
		return nil, func() {}, err
	}
	drop = func() { c.Collections.Delete(ctx, cc.Name) }

	// Wait for collection to be created on all of the cluster's nodes.
	evctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err = Eventually(evctx, func(ctx context.Context) bool {
		nodes, err := c.Cluster.ListNodes(ctx, cluster.ListNodesOptions{
			Collection: cc.Name,
		})
		if err != nil {
			log.Printf("Await collection %s: %v", cc.Name, err)
		}
		return len(nodes) == defaultNodeCount
	}, 100*time.Millisecond)
	return
}

// Catch panics for a non-nil error.
func Catch(err error) { Assert(err == nil, err) }

// Assert panics with message if check is false.
func Assert(check bool, a ...any) {
	if !check {
		panic(fmt.Sprint(a...))
	}
}

const (
	EnvHost   = "WEAVIATE_HOST"
	EnvAPIKey = "WEAVIATE_API_KEY"
)

// ConnectionParams reads host address and WCD API key from environment.
// Panics if either of these variables is not defined.
func ConnectionParams() (host string, apiKey string) {
	host = os.Getenv(EnvHost)
	apiKey = os.Getenv(EnvAPIKey)
	if host == "" || apiKey == "" {
		panic(fmt.Sprintf("%q and %q must be provided", EnvHost, EnvAPIKey))
	}
	return
}

// Eventually calls check at interval until it returns true or context expires.
func Eventually(ctx context.Context, check func(ctx context.Context) bool, interval time.Duration) error {
	for c := time.Tick(interval); ; {
		if check(ctx) {
			return nil
		}
		select {
		case <-c:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
