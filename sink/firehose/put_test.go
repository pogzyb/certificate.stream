package firehose

import (
	"context"
	"testing"

	"certificate.stream/service/certificate/v1"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/firehose"
)

type fakeFirehose struct {
	calls  int
	failed int32
}

func (f *fakeFirehose) DescribeDeliveryStream(context.Context, *firehose.DescribeDeliveryStreamInput, ...func(*firehose.Options)) (*firehose.DescribeDeliveryStreamOutput, error) {
	return &firehose.DescribeDeliveryStreamOutput{}, nil
}

func (f *fakeFirehose) PutRecordBatch(context.Context, *firehose.PutRecordBatchInput, ...func(*firehose.Options)) (*firehose.PutRecordBatchOutput, error) {
	f.calls++
	return &firehose.PutRecordBatchOutput{FailedPutCount: aws.Int32(f.failed)}, nil
}

func TestPutReportsPartialFailureAndSkipsEmptyBatch(t *testing.T) {
	client := &fakeFirehose{failed: 1}
	s := &SinkFirehose{clientFirehose: client}
	if err := s.Put(context.Background(), &certificate.Batch{}); err != nil || client.calls != 0 {
		t.Fatalf("empty batch: error %v, calls %d", err, client.calls)
	}
	if err := s.Put(context.Background(), &certificate.Batch{Logs: []certificate.Log{{}}}); err == nil {
		t.Fatal("expected an error for failed records")
	}
	client.failed = 0
	if err := s.Put(context.Background(), &certificate.Batch{Logs: []certificate.Log{{}}}); err != nil {
		t.Fatal(err)
	}
}
