### Try it out locally

Run these commands from `local/` with Docker and Docker Compose installed.
The Kafka and Firehose examples use the published container image. For the S3
example, first build `cs:latest` from the repository root with
`docker build -t cs:latest .`.

| Command      | Description |
| ---------------------- | ---------------------- |
| `make kafka`      | Starts Kafka (zookeeper + 1 node), an example python consumer-app, and certificate.stream (Using the google operator only). The example consumer app will print messages as it receives them from Kafka. Note there is delay baked into the consumer app for simplicity, so messages are not consumed until ~30 seconds after start up.      |
| `make firehose`   | Starts LocalStack Firehose and S3, a Python consumer, and certificate.stream using the DigiCert operator. The consumer starts after a short delay. |
| `make s3` | Starts LocalStack S3, a Python consumer, and certificate.stream using the Google operator. |
| `make down`   | Runs `docker-compose down` for clean-up.        |
