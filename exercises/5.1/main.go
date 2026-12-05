package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"
	"sigs.k8s.io/yaml"
)

var (
	sites       = schema.GroupVersionResource{Group: "stable.dwk", Version: "v1", Resource: "dummysites"}
	configMaps  = schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}
	deployments = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	services    = schema.GroupVersionResource{Version: "v1", Resource: "services"}
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	namespace := os.Getenv("POD_NAMESPACE")
	if namespace == "" {
		return fmt.Errorf("POD_NAMESPACE is required")
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return err
	}
	client, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	factory := dynamicinformer.NewFilteredDynamicSharedInformerFactory(client, time.Minute, namespace, nil)
	informer := factory.ForResource(sites).Informer()
	queue := workqueue.NewTypedRateLimitingQueue(workqueue.DefaultTypedControllerRateLimiter[string]())
	defer queue.ShutDown()
	enqueue := func(obj any) { queue.Add(obj.(*unstructured.Unstructured).GetName()) }
	if _, err := informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    enqueue,
		UpdateFunc: func(_, current any) { enqueue(current) },
	}); err != nil {
		return err
	}

	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), informer.HasSynced) {
		return ctx.Err()
	}
	log.Printf("Watching DummySites in %s", namespace)
	go func() { <-ctx.Done(); queue.ShutDown() }()
	for {
		name, stop := queue.Get()
		if stop {
			return nil
		}
		jobCtx, finish := context.WithTimeout(ctx, 30*time.Second)
		err := reconcile(jobCtx, client, namespace, name)
		finish()
		if err == nil {
			queue.Forget(name)
		} else {
			log.Printf("DummySite %s: %v", name, err)
			queue.AddRateLimited(name)
		}
		queue.Done(name)
	}
}

func reconcile(ctx context.Context, client dynamic.Interface, ns, name string) error {
	site, err := client.Resource(sites).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if site.GetDeletionTimestamp() != nil {
		return nil
	}

	source, _, _ := unstructured.NestedString(site.Object, "spec", "website_url")
	childName := "dummy-" + string(site.GetUID())
	configClient := client.Resource(configMaps).Namespace(ns)
	current, err := configClient.Get(ctx, childName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	var html string
	if current != nil {
		if !metav1.IsControlledBy(current, site) {
			return fmt.Errorf("ConfigMap %s has a different owner", childName)
		}
		if current.GetAnnotations()["stable.dwk/source-url"] == source {
			html, _, _ = unstructured.NestedString(current.Object, "binaryData", "index.html")
		}
	}
	if html == "" {
		data, err := fetchHTML(ctx, source)
		if err != nil {
			return err
		}
		html = base64.StdEncoding.EncodeToString(data)
	}
	cm := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "ConfigMap",
		"binaryData": map[string]any{"index.html": html},
		"data":       map[string]any{"default.conf": nginxConfig},
	}}
	cm.SetAnnotations(map[string]string{"stable.dwk/source-url": source})
	if err := apply(ctx, configClient, site, childName, cm); err != nil {
		return err
	}
	for _, resource := range []struct {
		gvr      schema.GroupVersionResource
		manifest string
	}{
		{deployments, deploymentYAML}, {services, serviceYAML},
	} {
		obj := &unstructured.Unstructured{}
		if err := yaml.Unmarshal([]byte(strings.ReplaceAll(resource.manifest, "CHILD_NAME", childName)), &obj.Object); err != nil {
			return err
		}
		if err := apply(ctx, client.Resource(resource.gvr).Namespace(ns), site, childName, obj); err != nil {
			return err
		}
	}
	return nil
}

func apply(ctx context.Context, client dynamic.ResourceInterface, site *unstructured.Unstructured, name string, obj *unstructured.Unstructured) error {
	obj.SetName(name)
	obj.SetNamespace(site.GetNamespace())
	obj.SetLabels(map[string]string{"stable.dwk/dummysite-uid": string(site.GetUID())})
	owner := metav1.NewControllerRef(site, schema.GroupVersionKind{Group: sites.Group, Version: sites.Version, Kind: "DummySite"})
	owner.BlockOwnerDeletion = nil
	obj.SetOwnerReferences([]metav1.OwnerReference{*owner})
	current, err := client.Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		_, err = client.Create(ctx, obj, metav1.CreateOptions{FieldManager: "dummysite-controller"})
		return err
	}
	if err != nil {
		return err
	}
	if !metav1.IsControlledBy(current, site) {
		return fmt.Errorf("%s %s has a different owner", obj.GetKind(), name)
	}
	obj.SetResourceVersion(current.GetResourceVersion())
	data, err := json.Marshal(obj.Object)
	if err != nil {
		return err
	}
	_, err = client.Patch(ctx, name, types.ApplyPatchType, data, metav1.PatchOptions{FieldManager: "dummysite-controller"})
	return err
}

const deploymentYAML = `
apiVersion: apps/v1
kind: Deployment
spec:
  replicas: 1
  selector:
    matchLabels:
      app: CHILD_NAME
  template:
    metadata:
      labels:
        app: CHILD_NAME
    spec:
      automountServiceAccountToken: false
      containers:
      - name: nginx
        image: nginx:alpine
        ports:
        - name: http
          containerPort: 8080
        readinessProbe:
          httpGet:
            path: /
            port: http
        volumeMounts:
        - name: site
          mountPath: /site
          readOnly: true
        - name: site
          mountPath: /etc/nginx/conf.d
          readOnly: true
      volumes:
      - name: site
        configMap:
          name: CHILD_NAME
`

const serviceYAML = `
apiVersion: v1
kind: Service
spec:
  selector:
    app: CHILD_NAME
  ports:
  - name: http
    port: 80
    targetPort: http
`

const nginxConfig = `
server {
  listen 8080;
  root /site;
  location = / {
    add_header Content-Security-Policy "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:" always;
    try_files /index.html =404;
  }
  location / {
    return 404;
  }
}
`
