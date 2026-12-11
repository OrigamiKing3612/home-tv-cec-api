# Home TV CEC API

A simple Go and chi service for allowing me to remotely control a TV through Linux HDMI-CEC. It uses `cec-ctl` and `/dev/cec0`.

## Versioning

Set `VERSION` to the release version, for example `v0.1.0`. The publish workflow reads it when a change is pushed to `main` or the workflow is run manually. It embeds the version and Git commit in the binary and publishes version and commit image tags to GHCR. A push to `main` also updates `latest`. A pushed version tag must match `VERSION`.

For a local image build with version information:

```sh
docker build --build-arg VERSION="$(cat VERSION)" --build-arg COMMIT="$(git rev-parse HEAD)" -t home-tv-cec-api .
```

The service logs its version and commit at startup. Without build arguments, they default to `0.0.0` and `none`.
