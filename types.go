package kubreplacer

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
)

type Deployment struct {
	Namespace string
	Name      string
	UID       types.UID
}

type Revision struct {
	Number int
	Image  string

	template *corev1.PodTemplateSpec
}

type Health struct {
	Broken bool
	Reason string // "ImagePullBackOff", "CrashLoopBackOff"
}
