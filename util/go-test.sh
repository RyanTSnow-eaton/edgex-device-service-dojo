#!/bin/bash

OUTPUT_TYPE=${1:-text}
PACKAGE=${2:-./...}

case $OUTPUT_TYPE in
    text)
        go test -race -coverprofile=coverage.out -covermode=atomic $PACKAGE
        go tool cover -func=coverage.out
        ;;
    html)
        go test -race -coverprofile=coverage.out -covermode=atomic $PACKAGE
        go tool cover -html=coverage.out -o coverage.html
        echo "Coverage report generated: coverage.html"
        ;;
    *)
        echo "Usage: $0 {text|html} [package]"
        echo "Example: $0 text"
        echo "Example: $0 html ./pkg/driver"
        exit 1
        ;;
esac
