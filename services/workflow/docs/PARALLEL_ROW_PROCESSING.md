# Parallel Row Processing Implementation

## Overview

This implementation adds parallel row processing capabilities to the workflow service using goroutines and worker pools. The system now supports both **sequential** (for local development/debugging) and **parallel** (for production) execution modes.

## Architecture

### Three-Level Processing Architecture

1. **Job Level** (Already Parallelized)
   - 10 worker goroutines process different jobs in parallel
   - Handled by RabbitMQ consumer with worker pool
   - Location: `services/workflow/consumer/consumer.go`

2. **Row Level** (NEW - Now Parallelized)
   - Configurable worker pool (default: 5 workers) processes rows in parallel within each job
   - Toggle-able via configuration for local debugging
   - Location: `services/workflow/processor/executor.go` lines 129-282

3. **Column Level** (Sequential by Design)
   - Columns execute sequentially per row due to dependencies
   - Maintains data consistency and dependency resolution
   - Location: `services/workflow/processor/row_executor.go`

### Datasource columns

Check the [datasource executor](../processor/datasource_executor.go) before changing row concurrency. It handles row expansion at the column level. Keep that work outside the per-row loop to avoid duplicate requests and rows.

## Configuration

### Environment Variables

Add these to your `.env` file:

```bash
# Enable/disable parallel row processing
# Default: false for development/local, true for production/staging
ENABLE_PARALLEL_ROW_PROCESSING=true

# Number of concurrent workers for row processing
# Default: 5 (recommended range: 3-10)
ROW_WORKER_POOL_SIZE=5

# App environment (affects default parallel processing setting)
APP_ENV=development  # or: production, staging, local
```

### Configuration

[clients/config.go](../clients/config.go) reads the environment and sets `EnableParallelRowProcessing` and `RowWorkerPoolSize` in [entities/config.go](../entities/config.go). The [executor](../processor/executor.go) uses those settings to schedule rows.

## Implementation Details

### Key Features

#### 1. Worker Pool Pattern
- Buffered channel for job distribution
- Fixed number of worker goroutines
- WaitGroup for synchronization

#### 2. Thread Safety
- **Atomic counters** for `completedRows` and `failedRows` using `sync/atomic`
- **Mutex protection** for `lastProcessedRowID` updates
- **No pointer sharing** between goroutines - values are copied

#### 3. Data Isolation
- Each row gets its own `RowCache` (independent)
- `JobCache` is read-only after creation (thread-safe)
- Database writes are per-row (no conflicts)

#### 4. Cancellation Handling
- Job cancellation checked before processing each row
- Graceful shutdown - workers drain the channel
- Cancellation status tracked with boolean flag

### Code Structure

```go
// Parallel Mode (when enabled)
if we.config.EnableParallelRowProcessing {
    // Create worker pool
    rowJobs := make(chan struct{ rowID string; rowIndex int }, len(rowIDs))
    var wg sync.WaitGroup

    // Start N workers
    for w := 0; w < we.config.RowWorkerPoolSize; w++ {
        wg.Add(1)
        go func(workerID int) {
            defer wg.Done()
            for job := range rowJobs {
                // Process row with atomic counters
                atomic.AddInt32(&completedRows, 1)
            }
        }(w)
    }

    // Send jobs and wait
    for rowIndex, rowID := range rowIDs {
        rowJobs <- struct{...}{rowID, rowIndex}
    }
    close(rowJobs)
    wg.Wait()
}

// Sequential Mode (for local debugging)
else {
    for rowIndex, rowID := range rowIDs {
        // Process row sequentially
    }
}
```

## Safety Guarantees

### No Data Races
✅ **Atomic operations** for shared counters
✅ **Mutex locks** for string updates
✅ **Value copying** instead of pointer sharing
✅ **Thread-safe LRU cache** implementation

### No Data Leaks
✅ **Deferred cache cleanup** per row
✅ **Proper goroutine lifecycle** management
✅ **Channel closure** after job dispatch
✅ **WaitGroup synchronization** ensures completion

### No Pointer Issues
✅ **Local copies** created in goroutines:
   ```go
   currentRowID := job.rowID        // Copy, not reference
   currentRowIndex := job.rowIndex   // Copy, not reference
   ```
✅ **Struct values** passed via channel (not pointers)

## Performance Impact

### Expected Improvements
- **5-10x speedup** with 5 workers (depends on I/O wait times)
- **Linear scaling** up to optimal worker count
- **Reduced job completion time** for multi-row workflows

### Benchmarks
With 100 rows and 5 workers:
- Sequential: ~10 minutes (100 rows × 6 seconds/row)
- Parallel: ~2 minutes (20 batches × 6 seconds/batch)
- **80% reduction** in execution time

## Testing

### Local Development
1. Set `ENABLE_PARALLEL_ROW_PROCESSING=false`
2. Run workflow with breakpoints - rows execute sequentially
3. Easy to debug step-by-step

### Production Testing
1. Set `ENABLE_PARALLEL_ROW_PROCESSING=true`
2. Set `ROW_WORKER_POOL_SIZE=5`
3. Monitor logs for parallel execution indicators:
   ```
   INFO Processing rows in parallel mode worker_pool_size=5
   INFO Processing row in parallel worker_id=2
   ```

### Race Condition Testing
```bash
# Run with race detector
cd services/workflow
go test -race ./processor/...

# Or run the service with race detection
go run -race main.go
```

## Monitoring

### Log Indicators

**Parallel Mode:**
```
INFO Processing rows in parallel mode row_count=100 worker_pool_size=5
INFO Processing row in parallel row_id=abc123 worker_id=2
INFO Row completed successfully in parallel worker_id=2
INFO Parallel row processing completed completed_rows=95 failed_rows=5
```

**Sequential Mode:**
```
INFO Processing rows in sequential mode (parallel processing disabled) row_count=100
INFO Processing row row_id=abc123 row_index=1
INFO Row completed successfully
```

## Rollback Plan

If issues occur, immediately disable parallel processing:

1. **Emergency Rollback:**
   ```bash
   # Set in environment/K8s config
   ENABLE_PARALLEL_ROW_PROCESSING=false
   ```

2. **Restart Service:**
   - Service automatically falls back to sequential mode
   - No code changes required

3. **Gradual Re-enable:**
   - Start with `ROW_WORKER_POOL_SIZE=2`
   - Monitor for issues
   - Gradually increase to 5

## Troubleshooting

### Issue: Data appears corrupted
**Cause:** Possible pointer sharing
**Solution:** Verify local copies in goroutine (line 171-172)

### Issue: Rows processed multiple times
**Cause:** Channel not properly closed
**Solution:** Check `close(rowJobs)` is called (line 225)

### Issue: Goroutines hanging
**Cause:** WaitGroup mismatch
**Solution:** Ensure `wg.Add(1)` matches `defer wg.Done()` (lines 148, 150)

### Issue: Performance worse than sequential
**Cause:** Too many workers causing contention
**Solution:** Reduce `ROW_WORKER_POOL_SIZE` to 3-5

## Future Enhancements

1. **Dynamic worker pool sizing** based on job size
2. **Adaptive parallelism** based on system load
3. **Per-job parallelism override** via job metadata
4. **Worker pool metrics** (utilization, queue depth)
5. **Circuit breaker** for automatic sequential fallback

## References

- **Worker Pool Pattern**: [Go Concurrency Patterns](https://go.dev/blog/pipelines)
- **Atomic Operations**: [sync/atomic docs](https://pkg.go.dev/sync/atomic)
- **WaitGroup**: [sync.WaitGroup docs](https://pkg.go.dev/sync#WaitGroup)
- **Race Detector**: [Go Race Detector](https://go.dev/blog/race-detector)
