#!/bin/bash
set -euo pipefail
if [ "$#" -ne 1 ]; then
  echo "Usage: $0 <version>" >&2
  exit 2
fi

version="$1"
export CLOUDREVEX_FRONTEND_COMMIT="$(git rev-parse HEAD)"
export NODE_OPTIONS="--max-old-space-size=8192"

# This script is used to build the assets for the application.
cd assets
if git apply --check ../.build/frontend.patch; then
  git apply ../.build/frontend.patch
elif git apply --reverse --check ../.build/frontend.patch; then
  :
else
  echo "Frontend patch does not match the checked-out source" >&2
  exit 1
fi

cp -R ../.build/overlay/. .
rm -rf build
yarn install --frozen-lockfile --non-interactive --network-timeout 1000000
CLOUDREVEX_FRONTEND_VERSION="$version" yarn run build

# Copy the build files to the application directory
cd ../
zip -r - assets/build >assets.zip
mv assets.zip application/statics
