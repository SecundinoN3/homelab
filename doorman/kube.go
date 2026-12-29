package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const accountDir = "/var/run/secrets/kubernetes.io/serviceaccount/"

type kube struct {
	client    *http.Client
	tokenFile string
	scaleURL  string
	podsURL   string
}

func inCluster(namespace, deployment, selector string) (*kube, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("doorman has to run inside Kubernetes")
	}
	ca, err := os.ReadFile(accountDir + "ca.crt")
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("could not read the cluster certificate")
	}
	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}},
	}
	return newKube(client, "https://"+net.JoinHostPort(host, port), accountDir+"token", namespace, deployment, selector), nil
}

func newKube(client *http.Client, base, tokenFile, namespace, deployment, selector string) *kube {
	space := "/namespaces/" + url.PathEscape(namespace)
	return &kube{
		client:    client,
		tokenFile: tokenFile,
		scaleURL:  base + "/apis/apps/v1" + space + "/deployments/" + url.PathEscape(deployment) + "/scale",
		podsURL:   base + "/api/v1" + space + "/pods?labelSelector=" + url.QueryEscape(selector),
	}
}

func (k *kube) replicas(ctx context.Context) (int, error) {
	var scale struct {
		Spec struct {
			Replicas int `json:"replicas"`
		} `json:"spec"`
	}
	err := k.call(ctx, http.MethodGet, k.scaleURL, "", &scale)
	return scale.Spec.Replicas, err
}

func (k *kube) scale(ctx context.Context, replicas int) error {
	return k.call(ctx, http.MethodPatch, k.scaleURL, fmt.Sprintf(`{"spec":{"replicas":%d}}`, replicas), nil)
}

func (k *kube) pods(ctx context.Context) (int, error) {
	var list struct {
		Items []struct {
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := k.call(ctx, http.MethodGet, k.podsURL, "", &list); err != nil {
		return 0, err
	}
	running := 0
	for _, pod := range list.Items {
		if pod.Status.Phase != "Succeeded" && pod.Status.Phase != "Failed" {
			running++
		}
	}
	return running, nil
}

func (k *kube) call(ctx context.Context, method, target, body string, out any) error {
	token, err := os.ReadFile(k.tokenFile)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Accept", "application/json")
	if body != "" {
		req.Header.Set("Content-Type", "application/merge-patch+json")
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("kubernetes answered %s: %s", resp.Status, strings.TrimSpace(string(text)))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
