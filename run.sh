#!/usr/bin/env bash
set -e

GO=/tmp/go/bin/go
PROJECT=~/audfix

case "${1:-run}" in
  run)
    echo "AudFix"
    sudo env "PATH=$PATH" "$GO" run -ldflags="-s -w" "$PROJECT/cmd/audfix"
    ;;
  build)
    echo "Building (stripped)..."
    "$GO" build -ldflags="-s -w" -o "$PROJECT/audfix" "$PROJECT/cmd/audfix"
    du -h "$PROJECT/audfix"
    echo "Run: sudo $PROJECT/audfix"
    ;;
  dev)
    echo "Building (debug)..."
    "$GO" build -o "$PROJECT/audfix" "$PROJECT/cmd/audfix"
    du -h "$PROJECT/audfix"
    echo "Run: sudo $PROJECT/audfix"
    ;;
  *)
    echo "Usage: $0 {run|build|dev}"
    exit 1
    ;;
esac
