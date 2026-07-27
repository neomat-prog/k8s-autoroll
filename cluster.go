package kubreplacer

import (
	"context"
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

type Cluster interface {
	Deployments(ctx context.Context, ns string) ([]Deployment, error)
	Revisions(ctx context.Context, d Deployment) ([]Revision, error)
	Health(ctx context.Context, d Deployment, r Revision) (Health, error)
	Rollback(ctx context.Context, d Deployment, to Revision) error
}

type K8sCluster struct {
	cs kubernetes.Interface
}

func NewK8sCluster() (*K8sCluster, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		rules := clientcmd.NewDefaultClientConfigLoadingRules()
		cfg, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
			rules, &clientcmd.ConfigOverrides{},
		).ClientConfig()

		if err != nil {
			return nil, fmt.Errorf("kube config: %w", err)
		}
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("kube client: %w", err)
	}
	return &K8sCluster{cs: cs}, nil
}
