#!/bin/bash
# Build the release archive of FactoryAdmin from source into dist/.
#
#   ./build.sh
#
# The package is not signed. Use tools/release.sh to make a signed release.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
version=$(<VERSION)
name="FactoryAdmin-$version"
[ "${1:-}" != --help ] || { sed -n '2,6p' "$0"; exit 0; }
bash -n install
( cd src && go vet . && go test . )
rm -rf ./dist/stage
stage="dist/stage/$name"
mkdir -p "$stage"/{bin,web}
( cd src && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v2 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "../$stage/bin/factoryadmin" . )
cp -r src/web/static/. "$stage/web/"
cp -r deploy install README.md CHANGELOG.md LICENSE.md THIRD-PARTY.md VERSION "$stage/"
find "$stage" -type d -exec chmod 755 {} +
find "$stage" -type f -exec chmod 644 {} +
chmod 755 "$stage/install" "$stage/bin/factoryadmin"
( cd "$stage" && find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS && chmod 644 SHA256SUMS )
if [ -n "${FACTORYADMIN_RELEASE_KEY:-}" ]; then
    openssl pkeyutl -sign -rawin -inkey "$FACTORYADMIN_RELEASE_KEY" -in "$stage/SHA256SUMS" -out "$stage/SHA256SUMS.sig"
fi
tar -C dist/stage --owner=0 --group=0 --sort=name -czf "dist/$name.tar.gz" "$name"
( cd dist && sha256sum "$name.tar.gz" )
