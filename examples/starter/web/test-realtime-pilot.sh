#!/bin/sh
set -eu

web_dir="$(CDPATH='' cd -- "$(dirname "$0")" && pwd)"
cd "$web_dir"
npm run build
./node_modules/.bin/playwright test --config=playwright.realtime-pilot.config.js
