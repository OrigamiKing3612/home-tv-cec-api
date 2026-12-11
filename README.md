# Home TV CEC API

A simple Go and chi service for allowing me to remotely control a TV through Linux HDMI-CEC. It uses `cec-ctl` and `/dev/cec0`.

## Versioning

Set `VERSION` to the release version, for example `v0.1.0`. The publish workflow reads it when a change is pushed to `main` or the workflow is run manually. It embeds the version and Git commit in the binary and publishes version and commit image tags to GHCR. A push to `main` also updates `latest`. A pushed version tag must match `VERSION`.

For a local image build with version information:

```sh
docker build --build-arg VERSION="$(cat VERSION)" --build-arg COMMIT="$(git rev-parse HEAD)" -t home-tv-cec-api .
```

The service logs its version and commit at startup. Without build arguments, they default to `0.0.0` and `none`.

## Power control

Send authenticated requests to turn the TV on or put it in standby:

```sh
curl -X POST http://127.0.0.1:8088/power/on \
  -H "Authorization: Bearer $TV_API_TOKEN"

curl -X POST http://127.0.0.1:8088/power/off \
  -H "Authorization: Bearer $TV_API_TOKEN"
```

A successful response means the command was transmitted, not that the TV changed power state. Power control and wake from standby still need testing on the TV; some TVs disable CEC while off. `/status` keeps power as `unknown` because the service does not observe the TV's power state.
