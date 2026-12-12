package queue

import (
	"context"
	"hash/maphash"
)

// Partitioned sends messages with the same key to the same FIFO queue.
// Use a single consumer per partition to process those messages in order.
type Partitioned[T any] struct {
	partitions []*Queue[T]
	key        func(T) string
	seed       maphash.Seed
}

func NewPartitioned[T any](count, capacityPerPartition int, key func(T) string) *Partitioned[T] {
	if count < 1 {
		panic("partitioned queue requires at least one partition")
	}
	partitions := make([]*Queue[T], count)
	for i := range partitions {
		partitions[i] = New[T](capacityPerPartition)
	}
	return &Partitioned[T]{partitions: partitions, key: key, seed: maphash.MakeSeed()}
}

func (q *Partitioned[T]) Publish(ctx context.Context, message T) error {
	index := maphash.String(q.seed, q.key(message)) % uint64(len(q.partitions))
	return q.partitions[index].Publish(ctx, message)
}

func (q *Partitioned[T]) Messages(partition int) <-chan T {
	return q.partitions[partition].Messages()
}

func (q *Partitioned[T]) Close() {
	for _, partition := range q.partitions {
		partition.Close()
	}
}
