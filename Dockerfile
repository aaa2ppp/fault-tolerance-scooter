ARG VER=v1.35.2
FROM rancher/k3s:${VER}-k3s1
ARG VER
COPY tmp/k3s-${VER}/k3s-airgap-images-amd64.tar.zst /var/lib/rancher/k3s/agent/images/
