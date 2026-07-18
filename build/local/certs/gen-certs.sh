#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

SERVICES=("${@:-api quoter}")
[[ $# -eq 0 ]] && SERVICES=(api quoter)

DAYS_CA=3650
DAYS_CERT=825

if [[ ! -f ca.key ]]; then
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:4096 -out ca.key
  openssl req -x509 -new -key ca.key -sha256 -days "$DAYS_CA" \
    -subj "/O=crypto-exchanger/CN=crypto-exchanger-local-ca" \
    -out ca.crt
fi

for svc in "${SERVICES[@]}"; do
  echo "g cert for ${svc}"
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "${svc}.key"
  openssl req -new -key "${svc}.key" \
    -subj "/O=crypto-exchanger/CN=${svc}" \
    -out "${svc}.csr"
  openssl x509 -req -in "${svc}.csr" -CA ca.crt -CAkey ca.key -CAcreateserial \
    -days "$DAYS_CERT" -sha256 \
    -extfile <(cat <<EOF
basicConstraints = CA:FALSE
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth, clientAuth
subjectAltName = DNS:${svc}, DNS:localhost, IP:127.0.0.1
EOF
) \
    -out "${svc}.crt"
  rm -f "${svc}.csr"
done

rm -f ca.srl
chmod 600 ./*.key

echo
echo "done:"
ls -l ./*.crt ./*.key
