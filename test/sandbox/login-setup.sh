#!/bin/bash
# For the CI job "sandbox-login" (test/sandbox/login_flow_test.go): a
# stand-in for Anthropic at Anthropic's own names. kp's profile names
# https://platform.claude.com and https://api.anthropic.com for the login,
# and nono 0.83 takes no CA of a test there (the routes of its
# credential_providers have no tls_ca) and makes its certificates for the
# sandbox for names only, not for addresses (tls_intercept/cert_cache.rs).
# So this runner sends both names to 127.0.0.1, where the test listens at
# port 443 with a certificate of a CA made here, and the system trusts
# that CA: nono outside the sandbox (rustls-native-certs) and kp login
# store (Go) read the system's CAs, and nono gives the store no
# environment that could point elsewhere. It changes the whole machine,
# so only on a runner of the CI.
set -eu
[ "${GITHUB_ACTIONS:-}" = true ] || { echo "only in the CI: this changes /etc/hosts and the system's CAs" >&2; exit 1; }
dir="$RUNNER_TEMP/kingo-login"
mkdir -p "$dir"
cd "$dir"
cat >ca.cnf <<'EOF'
[req]
distinguished_name = dn
x509_extensions = ext
prompt = no
[dn]
CN = kingo-pod login test CA
[ext]
basicConstraints = critical, CA:TRUE
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
EOF
cat >server.ext <<'EOF'
basicConstraints = critical, CA:FALSE
keyUsage = critical, digitalSignature
extendedKeyUsage = serverAuth
subjectAltName = DNS:platform.claude.com, DNS:api.anthropic.com
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid
EOF
openssl ecparam -name prime256v1 -genkey -noout -out ca.key
openssl req -x509 -new -key ca.key -sha256 -days 2 -config ca.cnf -out ca.pem
openssl ecparam -name prime256v1 -genkey -noout -out server.key
openssl req -new -key server.key -subj /CN=platform.claude.com -out server.csr
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -sha256 -days 2 -extfile server.ext -out server.pem
openssl x509 -in server.pem -noout -ext subjectAltName
sudo cp ca.pem /usr/local/share/ca-certificates/kingo-pod-login-test.crt
sudo update-ca-certificates
echo "127.0.0.1 platform.claude.com api.anthropic.com" | sudo tee -a /etc/hosts
# port 443 for the test, which runs as the runner's user
sudo sysctl -w net.ipv4.ip_unprivileged_port_start=443
getent hosts platform.claude.com api.anthropic.com
echo "KINGO_TEST_LOGIN_TLS=$dir" >>"$GITHUB_ENV"
