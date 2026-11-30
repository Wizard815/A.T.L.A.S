# brain/truckd

The Go service on the Pi. See [docs/architecture.md](../../docs/architecture.md).

| Package | What | Status |
| --- | --- | --- |
| `internal/attitude` | pitch, roll and slip ball from the IMU; warnings; `att` frame ([docs/tilt.md](../../docs/tilt.md)) | written, tested |

```sh
cd brain/truckd && go test ./...
```
