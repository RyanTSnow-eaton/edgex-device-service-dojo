#!/bin/bash

PROFILE_TYPE=${1:-cpu}
HOST=${2:-localhost:6060}

case $PROFILE_TYPE in
    cpu)
        go tool pprof -http=:8080 http://$HOST/debug/pprof/profile
        ;;
    heap)
        go tool pprof -http=:8080 http://$HOST/debug/pprof/heap
        ;;
    goroutine)
        go tool pprof -http=:8080 http://$HOST/debug/pprof/goroutine
        ;;
    allocs)
        go tool pprof -http=:8080 http://$HOST/debug/pprof/allocs
        ;;
    threadcreate)
        go tool pprof -http=:8080 http://$HOST/debug/pprof/threadcreate
        ;;
    trace)
        curl http://$HOST/debug/pprof/trace?seconds=5 -o trace.out
        go tool trace -http=:8080 trace.out
        ;;
    *)
        echo "Usage: $0 {cpu|heap|goroutine|allocs|threadcreate|trace} [host:port]"
        echo "Example: $0 cpu"
        echo "Example: $0 heap localhost:6060"
        exit 1
        ;;
esac
