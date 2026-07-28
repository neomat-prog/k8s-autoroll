package kubreplacer

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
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

func (c *K8sCluster) Revisions(ctx context.Context, d Deployment) ([]Revision, error) {
	all, err := c.cs.AppsV1().ReplicaSets(d.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list replicasets: %w", err)
	}
	var out []Revision
	for i := range all.Items {
		rs := &all.Items[i]
		if !ownedBy(rs.OwnerReferences, d.UID) {
			continue
		}
		n, err := strconv.Atoi(rs.Annotations["deployment.kubernetes.io/revision"])
		if err != nil {
			continue
		}
		out = append(out, Revision{
			Number:   n,
			Image:    firstImage(rs.Spec.Template),
			template: rs.Spec.Template.DeepCopy(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out, nil
}

// Rollback = kubectl rollout undo
func (c *K8sCluster) Rollback(ctx context.Context, d Deployment, to Revision) error {
	api := c.cs.AppsV1().Deployments(d.Namespace)
	dep, err := api.Get(ctx, d.Name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	tmpl := *to.template.DeepCopy()
	delete(tmpl.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
	dep.Spec.Template = tmpl
	_, err = api.Update(ctx, dep, metav1.UpdateOptions{})
	return err
}

func ownedBy(refs []metav1.OwnerReference, uid types.UID) bool {
	for _, r := range refs {
		if r.UID == uid {
			return true
		}
	}
	return false
}

func firstImage(t corev1.PodTemplateSpec) string {
	if len(t.Spec.Containers) == 0 {
		return ""
	}
	return t.Spec.Containers[0].Image
}
