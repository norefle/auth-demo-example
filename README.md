# Example and PoC of auth flow architecture

> Note: this is a PoC and an explanation material given as a training on auth flow architecture
> on October 2024.

![How it works](web/static/img/how-does-it-work.svg)

More details here: [A few ways to do auth in k8s](doc/training.md)

## Build

Requirements:

- docker
- k3d
- mkcert or any other tool to generate and register local CA certificate
- kubectl
- helm
- skaffold
- dnsmasq

Prerequisites:

- Install and configure dnsmaqs to resolve `.test` or `auth-demo.test` to `127.0.0.1`
- Create local CA and generate `k8s/ca-certificate.yaml` file (read comments in `k8s/ca-certificate.sample` file for details)

Run:

```sh
$ k3d cluster create --config=k3d.yaml
$ kubectl config current-context
k3d-auth-demo
$ skaffold run --default-repo=registry.test:5432
```

## Test

Open https://auth-demo.test to see the cluster up and running and showing you the page.
The rest, you can see in the main article linked above.

## Clean up

```sh
$ k3d cluster delete auth-demo
$ docker volume rm volume
```
