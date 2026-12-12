package queue

import (
	"context"
	"hash/maphash"
	"strconv"
	"testing"
	"time"
)

func TestPartitionedPreservesOrderWithoutBlockingOtherPartitions(t *testing.T) {
	type job struct {
		key  string
		body string
	}
	q := NewPartitioned(2, 2, func(j job) string { return j.key })
	defer q.Close()

	partitionFor := func(key string) int {
		return int(maphash.String(q.seed, key) % 2)
	}
	const customer = "customer"
	customerPartition := partitionFor(customer)
	var otherCustomer string
	for i := 0; ; i++ {
		otherCustomer = strconv.Itoa(i)
		if partitionFor(otherCustomer) != customerPartition {
			break
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for _, message := range []job{{customer, "first"}, {customer, "follow-up"}, {otherCustomer, "unrelated"}} {
		if err := q.Publish(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	q.Close()

	for _, want := range []string{"first", "follow-up"} {
		if got := <-q.Messages(customerPartition); got.body != want {
			t.Fatalf("got %+v, want message %q", got, want)
		}
	}
	if got := <-q.Messages(partitionFor(otherCustomer)); got.body != "unrelated" {
		t.Fatalf("other partition did not receive its message: %+v", got)
	}
}
