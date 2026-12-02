# certificate.stream
[![CI](https://github.com/pogzyb/certificate-transparency/actions/workflows/ci.yml/badge.svg)](https://github.com/pogzyb/certificate-transparency/actions/workflows/ci.yml)
[![Container release](https://github.com/pogzyb/certificate-transparency/actions/workflows/docker-image.yml/badge.svg)](https://github.com/pogzyb/certificate-transparency/actions/workflows/docker-image.yml)
![tag](https://ghcr-badge.egpl.dev/pogzyb/certificate-transparency/latest_tag?trim=major&label=latest)


<b>TLS certificate transparency monitoring for everybody.</b>

Set up a Log Sink (Firehose, Kafka, ...), Run the certificate.stream container(s), and Start consuming certificates.

![overview](./docs/certificatedotstream_v011.png)

## Premise

certificate.stream's mission is to provide an easy-to-use, open-source certificate transparency log monitoring tool to help you and your organization combat phishing and typosquatting.

> "In 2021, the total number of phishing and counterfeit pages detected increased 1.5x over 2020 to a total of more than 10.5 million — and it continues to grow..." — [Security Boulevard](https://securityboulevard.com/2022/03/what-is-domain-monitoring-and-why-you-need-it/)

With the ever-increasing number of phishing websites, brand protection is becoming a top priority for cybersecurity departments everywhere. In order to stay ahead of these threats, many organizations implement domain monitoring solutions that go above and beyond monitoring their own digital assets.

> "Domain monitoring entails much more than keeping an eye on registration expiry dates for the domains in your possession. Domain protection requires a domain monitoring solution that looks outside to ensure the parts you don’t use aren’t being used against you." — [Security Boulevard](https://securityboulevard.com/2022/03/what-is-domain-monitoring-and-why-you-need-it/)

By monitoring the certificate-transparency logs, cybersecurity teams can rapidly detect a bad actor's intent to <i>[typosquat](https://en.wikipedia.org/wiki/Typosquatting)</i> their organization's name and potentially damage the organization's reputation or mislead its customers.

## Quickstart

### Run from source

Install Go 1.22 or later, then clone the repository and stream to a local directory:

```sh
git clone https://github.com/pogzyb/certificate-transparency.git
cd certificate-transparency
mkdir -p data
SINK_FILE_DIRECTORY="$PWD/data" go run . stream -s file -o google
```

By default, streaming starts at each log's current head, so new entries can take
time to appear. Use `--startFromRoot` to read from index zero instead; this may
process a very large history. Press Ctrl-C to stop. The file sink writes JSON
arrays under `data/year=.../month=.../day=.../`.

Run `go run . stream --help` for options, or `go run . loglist` to inspect the
current log list.

### Containers and local examples

The published container uses `ctlog` as its entrypoint. For example:

```sh
docker run --rm ghcr.io/pogzyb/certificate-transparency:latest loglist
```

The renamed image will be published on the next GitHub release. Published
images can lag behind the default branch. See [local/LOCAL.md](local/LOCAL.md)
for Kafka and LocalStack examples. The S3 example uses a locally built image:

```sh
docker build -t certificate-transparency:latest .
cd local
make s3
```

### Log Operators

Log operators maintain an open list of certificates that can be retrieved over HTTPS. By default, "all" usable logs are polled, but if you want more granularity, you can specify which operators certificate.stream should poll using the `-o` flag. This is useful for splitting logs across multiple services/nodes in an orchestrated environment.

Container/Service A:
`ctlog stream -s kafka -o google,digicert,trustasia`

Container/Service B:
`ctlog stream -s kafka -o cloudflare,sectigo,letsencrypt`

Find the current list of <b>usable</b> logs: https://certificate.transparency.dev/logs/

### Concurrency and shutdown

`--workersPerStream` controls concurrent fetches per log, and `--workersForSink`
controls concurrent sink writes. Bounded queues apply backpressure when a sink is
slow. Batches can arrive out of order. On SIGINT or SIGTERM, fetching stops and
already queued batches are drained before exit; in-flight fetches may be discarded.
Each sink write has a 30-second timeout, and failures are logged rather than retried
by the pipeline. There is no persistent checkpoint or delivery guarantee.
Signed tree heads from configured log-list entries are checked against their log
public keys. Standalone callers of `InitLogStream` do not supply a key and thus
do not verify signatures.

### JSON Log Schema

Each certificate pulled from the CT Logs is converted into the following schema.
File and S3 sinks write batches as JSON arrays; Kafka sends individual JSON
messages, while Firehose appends a comma to each JSON record:

See [docs/example.json](docs/example.json) for a complete certificate record.

### Sink Options

Configure the selected sink using environment variables:

| Sink | Required configuration | Optional configuration |
| --- | --- | --- |
| `file` | `SINK_FILE_DIRECTORY` (an existing writable directory) | |
| `kafka` | `SINK_KAFKA_TOPIC_NAME`, `SINK_KAFKA_ENDPOINT_URL` (comma-separated brokers), `SINK_KAFKA_PARTITION` (integer) | |
| `firehose` | `SINK_FIREHOSE_DELIVERY_STREAM_NAME`, AWS region and credentials | `AWS_ENDPOINT_URL` |
| `s3` | `SINK_S3_BUCKET_NAME`, `SINK_S3_BUCKET_PREFIX`, AWS region and credentials | `SINK_S3_USE_DATE_PARTITIONING`, `AWS_ENDPOINT_URL` |

AWS credentials and region are resolved by the AWS SDK's default configuration
chain. The Kafka partition variable is required by initialization, but the
writer currently distributes messages using round-robin rather than selecting
that partition. See the Compose examples in `local/` for configurations.

If you'd like to see more Sink options, open an issue requesting the new option.

## Credits

#### [google/certificate-transparency-go](https://github.com/google/certificate-transparency-go)
Much of the core design of certificate.stream is pulled from [google/certificate-transparency-go](https://github.com/google/certificate-transparency-go).
The major difference being that `google/certificate-transparency-go` is a more complete toolkit for everything certificate-transparency, whereas this repo is more focused on containerizing the certificate monitoring piece and not the other actions (DNS querys, Scanning tools, Verifying certificates, etc.) directly against the CT Logs.

#### [calidog/certstream-python](https://github.com/CaliDog/certstream-python)
The `certstream` library is a great resource for certificate monitoring with many active maintainers. The `certstream` project is what inspired this project! You can set up robust monitoring consumer applications using `certstream` with different programming languages.

## Contributions

Pull requests, issues, enhancements, suggestions, and questions are welcome.
Before submitting changes, run:

```sh
go vet ./...
go test -race ./...
```

CI checks formatting, runs these Go checks, and builds the container on pull
requests and pushes to `main`. Publishing to GHCR occurs only on a published
GitHub release.
