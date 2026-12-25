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

A successful response means the command was transmitted, not that the TV changed power state. Power control and wake from standby still need testing on the TV; some TVs disable CEC while off.

The service asks the TV for its power state every 5 seconds. `/status` reports it as `power`: `on`, `off`, `turning_on`, `turning_off`, or `unknown` when the TV does not answer. Some TVs do not answer while off, so `unknown` can also mean off.

## Active input

`/status` reports the TV's current HDMI input as `activeInput`. The service follows CEC announcements, so it also sees changes made with the TV remote:

```sh
curl http://127.0.0.1:8088/status \
  -H "Authorization: Bearer $TV_API_TOKEN"
```

`activeInput` is `null` when the input is unknown or the TV is showing a built-in app or tuner. It stays `null` after a restart until an input is selected or the TV announces a change. Some TVs do not announce switches to devices without CEC, which leaves the previous value in place.

Monitoring requires `CAP_NET_ADMIN`. `compose.yaml` and the systemd unit grant it; with `docker run`, add `--cap-add NET_ADMIN`. Without it, commands still work, but `monitorReady` is `false` and `activeInput` stays `null`.

### Bitfocus Companion

1. Add a Generic HTTP connection and a custom variable named `tv_status`.
2. Add a trigger that sends `GET /status` every 2 seconds with the header `{"Authorization":"Bearer <token>"}` and stores the JSON response in `tv_status`.
3. On each input button, add the internal feedback that checks a boolean expression, using that button's input number:

```
jsonpath($(custom:tv_status), '$.activeInput') == 1
```

For a power button, use:

```
jsonpath($(custom:tv_status), '$.power') == 'on'
```
