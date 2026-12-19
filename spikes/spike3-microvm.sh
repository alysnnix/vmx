#!/usr/bin/env bash
set -euo pipefail

# Spike 3: Rootless Ubuntu 24.04 microVM on Cloud Hypervisor with
# pasta + nftables network isolation and Docker run/build verification.
#
# Required tools in PATH (or override via env vars):
#   cloud-hypervisor, pasta, nft, xorriso, qemu-img, curl

CH_BIN="${CH_BIN:-$(command -v cloud-hypervisor)}"
PASTA_BIN="${PASTA_BIN:-$(command -v pasta)}"
NFT_BIN="${NFT_BIN:-$(command -v nft)}"
XORRISO_BIN="${XORRISO_BIN:-$(command -v xorriso)}"

WORKDIR="${VMX_SPIKE3_DIR:-/tmp/vmx-spike3}"
FW_URL="https://github.com/cloud-hypervisor/rust-hypervisor-firmware/releases/download/0.5.0/hypervisor-fw"
IMG_URL="https://cloud-images.ubuntu.com/minimal/releases/noble/release/ubuntu-24.04-minimal-cloudimg-amd64.img"

mkdir -p "${WORKDIR}/cidata-dir"
cd "${WORKDIR}"

if [[ ! -f hypervisor-fw ]]; then
  echo "[spike3] downloading hypervisor-fw..."
  curl -fsSL -o hypervisor-fw "${FW_URL}"
fi

if [[ ! -f ubuntu-24.04-base.raw ]]; then
  echo "[spike3] downloading Ubuntu 24.04 minimal cloud image..."
  curl -fsSL -o ubuntu-24.04.qcow2 "${IMG_URL}"
  qemu-img convert -f qcow2 -O raw ubuntu-24.04.qcow2 ubuntu-24.04-base.raw
  rm -f ubuntu-24.04.qcow2
fi

HOST_GW="$(ip route show default | awk '{print $3; exit}')"
HOST_IP="$(ip route get 1.1.1.1 | awk '{for(i=1;i<=NF;i++) if($i=="src") {print $(i+1); exit}}')"

cat > cidata-dir/meta-data <<'EOF'
instance-id: vmx-spike3
local-hostname: vmx-guest
EOF

cat > cidata-dir/network-config <<'EOF'
version: 2
ethernets:
  vmnet:
    match:
      macaddress: "52:54:00:12:34:56"
    addresses:
      - 10.200.0.2/30
    routes:
      - to: default
        via: 10.200.0.1
    nameservers:
      addresses: [1.1.1.1, 8.8.8.8]
EOF

cat > cidata-dir/user-data <<EOF
#cloud-config
runcmd:
  - |
    set -u
    echo "=== VMX_BOOT_READY uptime=\$(cut -d' ' -f1 /proc/uptime)s ==="
    echo "KERNEL=\$(uname -r)"
    echo "IP=\$(ip -4 -o addr show scope global | awk '{print \$4}')"

    GH_CODE=\$(curl -s -o /dev/null -w '%{http_code}' --max-time 8 https://api.github.com || echo "FAIL")
    echo "TEST_INTERNET_GITHUB=\${GH_CODE}"

    LAN_GW=\$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "http://${HOST_GW:-192.168.1.1}" || echo "BLOCKED")
    HOST_TEST=\$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "http://${HOST_IP:-192.168.1.2}" || echo "BLOCKED")
    TS_IP=\$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 http://100.64.0.1 || echo "BLOCKED")
    NS_GW=\$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 http://10.200.0.1 || echo "BLOCKED")
    echo "TEST_BLOCK_LAN_GW=\${LAN_GW}"
    echo "TEST_BLOCK_HOST_IP=\${HOST_TEST}"
    echo "TEST_BLOCK_TAILSCALE=\${TS_IP}"
    echo "TEST_BLOCK_NS_GW=\${NS_GW}"

    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq && apt-get install -y -qq docker.io >/dev/null 2>&1
    systemctl start docker
    echo "DOCKER_VERSION=\$(docker --version)"

    echo "TEST_DOCKER_RUN=\$(docker run --rm alpine:3.20 echo DOCKER_RUN_OK 2>&1 | tail -n 1)"

    mkdir -p /tmp/b && printf 'FROM alpine:3.20\nRUN echo BUILT_OK > /ok\nCMD ["cat", "/ok"]\n' > /tmp/b/Dockerfile
    docker build -q -t vmx-test /tmp/b >/dev/null 2>&1
    echo "TEST_DOCKER_BUILD=\$(docker run --rm vmx-test 2>&1 | tail -n 1)"

    echo "=== VMX_SPIKE3_DONE uptime=\$(cut -d' ' -f1 /proc/uptime)s ==="
    poweroff -f
EOF

rm -f cidata.img vm-ephemeral.raw serial.log ch.log
"${XORRISO_BIN}" -as mkisofs -o cidata.img -V cidata -J -R cidata-dir >/dev/null 2>&1
cp --sparse=always ubuntu-24.04-base.raw vm-ephemeral.raw
truncate -s 8G vm-ephemeral.raw

cat > inner.sh <<INNER_EOF
#!/usr/bin/env bash
set -euo pipefail
UPLINK=\$(ip route show default | awk '{print \$5; exit}')
ip tuntap add dev vm0 mode tap
ip addr add 10.200.0.1/30 dev vm0
ip link set vm0 up
echo 1 > /proc/sys/net/ipv4/ip_forward

"${NFT_BIN}" -f - <<NFT_EOF
table inet vmx_filter {
  chain input {
    type filter hook input priority 0; policy accept;
    iifname "vm0" drop
  }
  chain forward {
    type filter hook forward priority 0; policy drop;
    ct state established,related accept
    iifname "vm0" ip daddr { 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 169.254.0.0/16, 100.64.0.0/10, 127.0.0.0/8 } drop
    iifname "vm0" ip6 daddr { fc00::/7, fe80::/10, fd7a:115c:a1e0::/48, ::1/128 } drop
    iifname "vm0" oifname "\$UPLINK" accept
  }
}
table ip vmx_nat {
  chain postrouting {
    type nat hook postrouting priority 100;
    ip saddr 10.200.0.2/32 oifname "\$UPLINK" masquerade
  }
}
NFT_EOF

timeout 180 "${CH_BIN}" \
  --kernel "${WORKDIR}/hypervisor-fw" \
  --disk "path=${WORKDIR}/vm-ephemeral.raw,image_type=raw" "path=${WORKDIR}/cidata.img,image_type=raw,readonly=on" \
  --net tap=vm0,mac=52:54:00:12:34:56 \
  --cpus boot=4 \
  --memory size=2048M \
  --serial "file=${WORKDIR}/serial.log" \
  --console off > "${WORKDIR}/ch.log" 2>&1 || true
INNER_EOF
chmod +x inner.sh

"${PASTA_BIN}" --config-net --no-map-gw -- "${WORKDIR}/inner.sh"
grep -a -E "VMX_BOOT_READY|KERNEL=|IP=|TEST_|DOCKER_|VMX_SPIKE3_DONE" "${WORKDIR}/serial.log" || tail -n 30 "${WORKDIR}/serial.log"
rm -f vm-ephemeral.raw cidata.img inner.sh
