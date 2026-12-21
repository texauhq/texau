package consumer

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// CSVExportConsumer handles async CSV export jobs
type CSVExportConsumer struct {
	rabbitMQ  *clients.RabbitMQClient
	repo      data.RepositoryManager
	s3Client  clients.S3Client
	logger    *clients.Logger
	channel   *amqp.Channel
	queueName string

	// Goroutine lifecycle management
	wg     sync.WaitGroup
	ctx    context.Context
	cancel context.CancelFunc
}

// NewCSVExportConsumer creates a new CSV export consumer
func NewCSVExportConsumer(
	rabbitMQ *clients.RabbitMQClient,
	repo data.RepositoryManager,
	s3Client clients.S3Client,
	logger *clients.Logger,
) *CSVExportConsumer {
	ctx, cancel := context.WithCancel(context.Background())
	return &CSVExportConsumer{
		rabbitMQ:  rabbitMQ,
		repo:      repo,
		s3Client:  s3Client,
		logger:    logger,
		queueName: events.QueueCSVExport,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// setupConsumerChannel declares all exchanges/queues and registers the AMQP
// consumer on a fresh channel. Called once at startup and again on each
// reconnect. The caller owns the returned msgs channel.
func (c *CSVExportConsumer) setupConsumerChannel(ctx context.Context) (<-chan amqp.Delivery, error) {
	ch, err := c.rabbitMQ.OpenChannel()
	if err != nil {
		return nil, err
	}

	// Declare the main exchange
	if err := ch.ExchangeDeclare(
		events.ExchangeTexauEvents,
		"topic",
		true,  // durable
		false, // auto-deleted
		false, // internal
		false, // no-wait
		nil,   // arguments
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare exchange: %w", err)
	}

	// Declare Dead Letter Exchange (DLX) for failed messages
	dlxName := events.QueueCSVExport + ".dlx"
	if err := ch.ExchangeDeclare(
		dlxName,
		"fanout",
		true,  // durable
		false, // auto-deleted
		false, // internal
		false, // no-wait
		nil,   // arguments
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare DLX: %w", err)
	}

	// Declare Dead Letter Queue
	dlqName := events.QueueCSVExport + ".dlq"
	if _, err := ch.QueueDeclare(
		dlqName,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,   // arguments
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare DLQ: %w", err)
	}

	// Bind DLQ to DLX
	if err := ch.QueueBind(
		dlqName,
		"#",     // routing key (all messages)
		dlxName, // exchange
		false,   // no-wait
		nil,     // arguments
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to bind DLQ to DLX: %w", err)
	}

	// Declare main queue with DLX configuration.
	// Fall back to passive if the queue already exists with different params.
	if _, err := ch.QueueDeclare(
		c.queueName,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		amqp.Table{
			"x-dead-letter-exchange": dlxName,
		},
	); err != nil {
		c.logger.WithError(ctx, err).Warn("Queue declare failed, trying passive mode")
		if _, passiveErr := ch.QueueDeclarePassive(
			c.queueName,
			true,  // durable
			false, // auto-delete
			false, // exclusive
			false, // no-wait
			nil,   // arguments
		); passiveErr != nil {
			_ = ch.Close()
			return nil, fmt.Errorf("failed to declare queue: %w (passive also failed: %w)", err, passiveErr)
		}
		c.logger.Info(ctx, "Queue exists with different parameters, proceeding with passive verification")
	}

	// Bind queue to exchange with routing key
	if err := ch.QueueBind(
		c.queueName,
		events.RoutingCSVExport,
		events.ExchangeTexauEvents,
		false, // no-wait
		nil,   // arguments
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to bind queue: %w", err)
	}

	// Set QoS — process one message at a time (must be reset on every new channel)
	if err := ch.Qos(
		1,     // prefetch count
		0,     // prefetch size
		false, // global
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to set QoS: %w", err)
	}

	msgs, err := ch.Consume(
		c.queueName,
		"csv-export-consumer", // consumer tag
		false,                 // auto-ack (false = manual ack)
		false,                 // exclusive
		false,                 // no-local
		false,                 // no-wait
		nil,                   // arguments
	)
	if err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to start consuming: %w", err)
	}

	// Replace old channel with the newly set-up one
	if c.channel != nil {
		_ = c.channel.Close()
	}
	c.channel = ch
	return msgs, nil
}

// Start begins consuming export job messages from RabbitMQ.
// The goroutine automatically reconnects when the AMQP channel is closed,
// mirroring the workflow service's ConsumeWithReconnect pattern.
func (c *CSVExportConsumer) Start(ctx context.Context) error {
	c.logger.Info(ctx, "Starting CSV export consumer")

	msgs, err := c.setupConsumerChannel(ctx)
	if err != nil {
		return err
	}

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				c.logger.WithFields(context.Background(), map[string]interface{}{
					"panic": r,
				}).Error("CSV export consumer panicked")
			}
		}()

		currentMsgs := msgs
		for {
			select {
			case msg, ok := <-currentMsgs:
				if !ok {
					// Channel closed — connection dropped. Reconnect with
					// exponential backoff, same as workflow's ConsumeWithReconnect.
					c.logger.Warn(context.Background(), "Message channel closed, reconnecting CSV export consumer...")
					backoff := time.Second
					const maxBackoff = 30 * time.Second
				reconnectLoop:
					for {
						select {
						case <-c.ctx.Done():
							return
						default:
						}
						// Re-establish the underlying TCP connection first
						c.rabbitMQ.Reconnect(c.ctx)
						newMsgs, err := c.setupConsumerChannel(c.ctx)
						if err != nil {
							c.logger.WithError(c.ctx, err).WithFields(map[string]interface{}{
								"backoff": backoff.String(),
							}).Warn("CSV export consumer reconnect failed, retrying...")
							select {
							case <-c.ctx.Done():
								return
							case <-time.After(backoff):
							}
							if backoff < maxBackoff {
								backoff *= 2
							}
							continue
						}
						c.logger.Info(c.ctx, "CSV export consumer reconnected successfully")
						currentMsgs = newMsgs
						break reconnectLoop
					}
					continue
				}
				c.handleMessage(msg)
			case <-c.ctx.Done():
				c.logger.Info(context.Background(), "Context cancelled, stopping consumer")
				return
			}
		}
	}()

	c.logger.Info(ctx, "CSV export consumer started successfully")
	return nil
}

// Stop gracefully stops the consumer
func (c *CSVExportConsumer) Stop(ctx context.Context) error {
	c.logger.Info(ctx, "Stopping CSV export consumer")

	// Cancel context to signal goroutines to stop
	c.cancel()

	// Close channel to stop receiving new messages
	if c.channel != nil {
		if err := c.channel.Close(); err != nil {
			c.logger.WithError(ctx, err).Error("Failed to close channel")
			// Don't return error, continue with cleanup
		}
	}

	// Wait for all goroutines to finish with timeout
	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		c.logger.Info(ctx, "All goroutines stopped gracefully")
	case <-time.After(30 * time.Second):
		c.logger.Warn(ctx, "Timeout waiting for goroutines to stop")
		return fmt.Errorf("timeout waiting for goroutines to stop")
	}

	c.logger.Info(ctx, "CSV export consumer stopped")
	return nil
}

// handleMessage processes a single export job message
func (c *CSVExportConsumer) handleMessage(msg amqp.Delivery) {
	ctx := context.Background()

	// Parse message body
	var event events.ExportJobEvent
	if err := json.Unmarshal(msg.Body, &event); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to unmarshal export job event")
		if nackErr := msg.Nack(false, false); nackErr != nil {
			c.logger.WithError(ctx, nackErr).Error("Failed to nack invalid message")
		}
		return
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"export_job_id": event.ExportJobID,
		"table_id":      event.TableID,
		"workspace_id":  event.WorkspaceID,
	}).Info("Processing export job")

	// Process the export job
	if err := c.processExportJob(ctx, event); err != nil {
		// Log detailed error for debugging
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"export_job_id": event.ExportJobID,
			"table_id":      event.TableID,
			"workspace_id":  event.WorkspaceID,
		}).Error("Failed to process export job")

		// Convert internal error to user-friendly message
		userFriendlyError := c.getUserFriendlyError(err)

		// Mark job as failed in database with user-friendly error
		if updateErr := c.repo.UpdateExportCSVJob(ctx, event.ExportJobID, event.WorkspaceID, map[string]interface{}{
			"status":       models.ExportStatusFailed,
			"errorMessage": userFriendlyError,
		}); updateErr != nil {
			c.logger.WithError(ctx, updateErr).Error("Failed to update export job as failed")
		}

		// Nack the message without requeue - sends directly to DLQ via DLX
		// Note: No retry mechanism is currently configured on this queue
		// Failed messages go immediately to the dead-letter queue for manual inspection
		if nackErr := msg.Nack(false, false); nackErr != nil {
			c.logger.WithError(ctx, nackErr).Error("Failed to nack failed message")
		}
		return
	}

	// Acknowledge successful processing
	if ackErr := msg.Ack(false); ackErr != nil {
		c.logger.WithError(ctx, ackErr).Error("Failed to ack successful message")
	}
	c.logger.WithFields(ctx, map[string]interface{}{
		"export_job_id": event.ExportJobID,
	}).Info("Export job completed successfully")
}

// Maximum rows allowed per export (prevents OOM)
const maxExportRows = 50000

// Batch size for fetching cells (memory optimization)
// Process 2000 rows at a time to keep memory usage low
const batchSize = 2000

// getUserFriendlyError converts internal errors to user-friendly messages
// Logs contain detailed errors, but UI shows simplified messages
func (c *CSVExportConsumer) getUserFriendlyError(err error) string {
	errStr := err.Error()

	// Check for known error patterns and return user-friendly messages
	switch {
	case strings.Contains(errStr, "maximum export size"):
		// Already user-friendly, pass through
		return errStr

	case strings.Contains(errStr, "failed to fetch export job"):
		return "Export job not found. Please try again."

	case strings.Contains(errStr, "failed to fetch cells"):
		return "Failed to retrieve table data. Please try again."

	case strings.Contains(errStr, "failed to upload") || strings.Contains(errStr, "S3"):
		return "Failed to save export file. Please try again or contact support."

	case strings.Contains(errStr, "timeout"):
		return "Export is taking longer than expected. Please try with fewer rows or contact support."

	case strings.Contains(errStr, "context canceled") || strings.Contains(errStr, "context deadline exceeded"):
		return "Export was cancelled or timed out. Please try again."

	case strings.Contains(errStr, "out of memory") || strings.Contains(errStr, "OOM"):
		return "Export size is too large. Please filter your data or export in smaller batches."

	case strings.Contains(errStr, "failed to write CSV"):
		return "Failed to generate CSV file. Please try again."

	default:
		// Generic error for unknown cases
		return "Export failed due to an unexpected error. Please try again or contact support."
	}
}

// processExportJob handles the actual CSV generation and upload
func (c *CSVExportConsumer) processExportJob(ctx context.Context, event events.ExportJobEvent) error {
	// 1. Fetch export job with workspace validation
	job, err := c.repo.GetExportCSVJobByID(ctx, event.ExportJobID, event.WorkspaceID)
	if err != nil {
		return fmt.Errorf("failed to fetch export job: %w", err)
	}

	// 2. Determine which columns to export
	var columnsToExport []models.TableColumn

	if len(event.ColumnIDs) > 0 {
		// Use specific columns provided in the request
		columns, err := c.repo.GetColumnsByIDs(ctx, event.ColumnIDs, event.TableID)
		if err != nil {
			return fmt.Errorf("failed to fetch specified columns: %w", err)
		}

		// Preserve the order specified in event.ColumnIDs
		// Create a map for O(1) lookup
		columnMap := make(map[string]models.TableColumn)
		for _, col := range columns {
			columnMap[col.ID] = col
		}

		// Build ordered list matching event.ColumnIDs
		columnsToExport = make([]models.TableColumn, 0, len(event.ColumnIDs))
		for _, colID := range event.ColumnIDs {
			if col, exists := columnMap[colID]; exists {
				columnsToExport = append(columnsToExport, col)
			}
		}
	} else {
		// Default: fetch all visible columns (sorted by columnOrder)
		allColumns, err := c.repo.GetAllTableColumns(ctx, event.TableID, event.WorkspaceID, nil)
		if err != nil {
			return fmt.Errorf("failed to fetch table columns: %w", err)
		}

		// Filter only visible columns
		visibleColumns := make([]models.TableColumn, 0)
		for _, col := range allColumns {
			if col.IsVisible {
				visibleColumns = append(visibleColumns, col)
			}
		}
		columnsToExport = visibleColumns
	}

	if len(columnsToExport) == 0 {
		return fmt.Errorf("no columns found for export")
	}

	// 3. Determine which rows to export based on filter
	var rowIDsToExport []string
	var totalCount int

	if len(event.Filter) > 0 {
		// Extract advancedFilter from the filter map
		advancedFilter, ok := event.Filter["advancedFilter"]
		if ok && advancedFilter != nil {
			// Parse and evaluate filter
			parsedFilter, err := utils.ParseAdvancedFilter(advancedFilter)
			if err != nil {
				return fmt.Errorf("failed to parse filter: %w", err)
			}

			if parsedFilter != nil && (len(parsedFilter.Conditions) > 0 || len(parsedFilter.Groups) > 0) {
				// Evaluate filter to get matching row IDs
				filteredRowIDs, err := utils.EvaluateFilter(ctx, event.TableID, event.WorkspaceID, parsedFilter, c.repo, c.logger)
				if err != nil {
					return fmt.Errorf("failed to evaluate filter: %w", err)
				}

				// Check if filtered rows exceed maximum allowed
				if len(filteredRowIDs) > maxExportRows {
					return fmt.Errorf("filter matches %d rows, maximum export size is %d rows. Please refine your filter", len(filteredRowIDs), maxExportRows)
				}

				rowIDsToExport = filteredRowIDs
				totalCount = len(filteredRowIDs)
			}
		}
	}

	// If no filter or empty filter, get all row IDs
	if rowIDsToExport == nil {
		// Use optimized method to fetch only row IDs without cell data
		var err error
		rowIDsToExport, totalCount, err = c.repo.GetTableRowIDs(ctx, event.TableID, event.WorkspaceID, maxExportRows)
		if err != nil {
			return fmt.Errorf("failed to get row IDs: %w", err)
		}

		if totalCount > maxExportRows {
			return fmt.Errorf("Table has %d rows, maximum export size is %d rows. Please filter your data before exporting", totalCount, maxExportRows) //nolint:staticcheck // user-facing message
		}
	}

	// Log memory stats before export
	var memStatsBefore runtime.MemStats
	runtime.ReadMemStats(&memStatsBefore)

	c.logger.WithFields(ctx, map[string]interface{}{
		"export_job_id": event.ExportJobID,
		"total_rows":    totalCount,
		"columns_count": len(columnsToExport),
		"heap_alloc_mb": memStatsBefore.Alloc / 1024 / 1024,
		"heap_sys_mb":   memStatsBefore.HeapSys / 1024 / 1024,
	}).Info("Starting export with memory tracking")

	// 4. Generate and upload CSV using streaming approach
	s3Path := job.ObjectKey()

	// Use pipe for streaming: writer writes CSV, reader uploads to S3
	pipeReader, pipeWriter := io.Pipe()

	// Track errors from goroutine
	errChan := make(chan error, 1)

	// Create timeout context for S3 upload (prevent indefinite blocking)
	uploadCtx, uploadCancel := context.WithTimeout(ctx, 10*time.Minute)
	defer uploadCancel()

	// Upload to S3 in goroutine (reads from pipe)
	go func() {
		defer func() { _ = pipeReader.Close() }()
		if err := c.s3Client.UploadStream(uploadCtx, s3Path, pipeReader, "text/csv"); err != nil {
			errChan <- fmt.Errorf("failed to upload CSV to S3: %w", err)
			return
		}
		errChan <- nil
	}()

	// Generate CSV in batches and write to pipe (main goroutine)
	columnIDs := make([]string, len(columnsToExport))
	for i, col := range columnsToExport {
		columnIDs[i] = col.ID
	}

	if err := c.generateCSVStreaming(ctx, pipeWriter, columnsToExport, columnIDs, rowIDsToExport, event.TableID, event.WorkspaceID, event.ExportJobID); err != nil {
		pipeWriter.CloseWithError(err)
		return fmt.Errorf("failed to generate CSV: %w", err)
	}

	// Close writer to signal EOF to reader
	_ = pipeWriter.Close()

	// Wait for upload to complete with timeout protection
	select {
	case err := <-errChan:
		if err != nil {
			return err
		}
	case <-time.After(15 * time.Minute):
		return fmt.Errorf("timeout waiting for S3 upload to complete")
	}

	// Log memory stats after export
	var memStatsAfter runtime.MemStats
	runtime.ReadMemStats(&memStatsAfter)

	// Calculate memory delta using signed math to avoid underflow
	heapAllocDeltaMB := int64(memStatsAfter.Alloc)/1024/1024 - int64(memStatsBefore.Alloc)/1024/1024

	c.logger.WithFields(ctx, map[string]interface{}{
		"export_job_id":       event.ExportJobID,
		"s3_path":             s3Path,
		"total_rows":          totalCount,
		"heap_alloc_mb":       memStatsAfter.Alloc / 1024 / 1024,
		"heap_alloc_delta_mb": heapAllocDeltaMB,
		"optimization":        "streaming batch processing",
	}).Info("CSV uploaded to S3")

	// 7. Mark job as completed
	expiresAt := time.Now().Add(24 * time.Hour)
	if err := c.repo.UpdateExportCSVJob(ctx, job.ID, job.WorkspaceID, map[string]interface{}{
		"status":               models.ExportStatusCompleted,
		"uploadedFilePath":     s3Path,
		"expiresAt":            expiresAt,
		"totalRecordsCount":    totalCount,
		"recordsExportedCount": totalCount,
	}); err != nil {
		return fmt.Errorf("failed to update export job as completed: %w", err)
	}

	// 8. Create audit log (async, non-blocking with timeout)
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		// Use context with timeout instead of Background()
		auditCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		c.createExportAuditLog(auditCtx, job, event.TableID, s3Path, totalCount)
	}()

	return nil
}

// generateCSVStreaming creates a CSV file using streaming batch processing
// This method fetches data in batches to minimize memory usage
func (c *CSVExportConsumer) generateCSVStreaming(
	ctx context.Context,
	writer io.Writer,
	columns []models.TableColumn,
	columnIDs []string,
	rowIDs []string,
	tableID string,
	workspaceID string,
	exportJobID string,
) error {
	csvWriter := csv.NewWriter(writer)

	// Write CSV header using display names
	header := make([]string, len(columns))
	for i, col := range columns {
		header[i] = col.DisplayName
	}
	if err := writeCSVRecord(csvWriter, header); err != nil {
		return fmt.Errorf("failed to write CSV header: %w", err)
	}
	csvWriter.Flush()

	// Process rows in batches to minimize memory usage
	totalRows := len(rowIDs)
	processedRows := 0

	for offset := 0; offset < totalRows; offset += batchSize {
		end := offset + batchSize
		if end > totalRows {
			end = totalRows
		}

		batchRowIDs := rowIDs[offset:end]

		// Fetch cells for this batch only
		cells, err := c.repo.GetCellsByColumnIDsAndRowIDs(ctx, tableID, workspaceID, columnIDs, batchRowIDs)
		if err != nil {
			return fmt.Errorf("failed to fetch cells for batch %d-%d: %w", offset, end, err)
		}

		// Build row data map for this batch
		rowDataMap := make(map[string][]models.CellData, len(batchRowIDs))
		for i := range cells {
			cell := &cells[i]
			rowDataMap[cell.RowID] = append(rowDataMap[cell.RowID], *cell)
		}

		// Write rows for this batch
		for _, rowID := range batchRowIDs {
			record := make([]string, len(columns))

			// Build cell map for O(1) lookup
			cellDatas := rowDataMap[rowID]
			cellMap := make(map[string]*models.CellData, len(cellDatas))
			for j := range cellDatas {
				cellMap[cellDatas[j].ColumnID] = &cellDatas[j]
			}

			// Format each column value
			for i, col := range columns {
				cellData := cellMap[col.ID]
				if cellData != nil {
					record[i] = c.formatCellValue(cellData, col.DataType, col.ColumnType, col.ProcessorConfig, col.WaterfallGroupID)
				} else {
					record[i] = ""
				}
			}

			if err := writeCSVRecord(csvWriter, record); err != nil {
				return fmt.Errorf("failed to write CSV row: %w", err)
			}
		}

		csvWriter.Flush()
		processedRows += len(batchRowIDs)
		progressPct := (processedRows * 100) / totalRows

		// Log progress
		c.logger.WithFields(ctx, map[string]interface{}{
			"processed_rows": processedRows,
			"total_rows":     totalRows,
			"batch_size":     len(batchRowIDs),
			"progress_pct":   progressPct,
		}).Debug("CSV export batch processed")

		// Update progress in database (for API polling)
		// Non-blocking: if update fails, just log and continue
		// Uses monotonic update to prevent out-of-order concurrent updates
		go func(processed int) {
			updateCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()

			if err := c.repo.UpdateExportCSVJobProgress(updateCtx, exportJobID, workspaceID, processed); err != nil {
				c.logger.WithError(updateCtx, err).WithFields(map[string]interface{}{
					"export_job_id":  exportJobID,
					"processed_rows": processed,
				}).Warn("Failed to update export progress")
			}
		}(processedRows)

		// Clear batch data to allow GC
		runtime.GC()
	}

	if err := csvWriter.Error(); err != nil {
		return fmt.Errorf("CSV writer error: %w", err)
	}

	return nil
}

// writeCSVRecord writes one CSV record. Every exported row, header included, goes through here,
// so this is where spreadsheet formula injection is neutralised.
func writeCSVRecord(w *csv.Writer, record []string) error {
	for i, v := range record {
		record[i] = csvSafeCell(v)
	}
	return w.Write(record)
}

// csvSafeCell delegates to the shared services.SanitizeCSVCell helper.
func csvSafeCell(v string) string {
	return services.SanitizeCSVCell(v)
}

// GORM can wrap SQL NULL in a non-nil *interface{}.
func csvStoredValue(value any) any {
	v := reflect.ValueOf(value)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	if !v.IsValid() || ((v.Kind() == reflect.Slice || v.Kind() == reflect.Map) && v.IsNil()) {
		return nil
	}
	return v.Interface()
}

func formatJSONValue(value interface{}) string {
	value = csvStoredValue(value)
	if value == nil {
		return ""
	}
	// Strategy 1: Handle []byte from GORM JSONB (most common case)
	// The []byte already contains valid JSON, just convert to string
	if b, ok := value.([]byte); ok {
		// Check if it's JSON null and return empty string
		str := string(b)
		if str == "null" {
			return ""
		}
		// Simply convert bytes to string - they're already JSON
		return str
	}

	// Strategy 2: Handle string values
	if str, ok := value.(string); ok {
		// Check if it's JSON null literal and return empty string
		if str == "null" {
			return ""
		}

		// JSON scalars such as true and 12-digit phone numbers also match base64.
		if json.Valid([]byte(str)) {
			return str
		}
		if decoded, err := base64.StdEncoding.DecodeString(str); err == nil {
			// Successfully decoded base64, now check if it's valid JSON
			var jsonValue interface{}
			if jsonErr := json.Unmarshal(decoded, &jsonValue); jsonErr == nil {
				// It's valid JSON after base64 decode - marshal it properly
				if jsonBytes, err := json.Marshal(jsonValue); err == nil {
					return string(jsonBytes)
				}
			}
			// Decoded from base64 but not JSON - return decoded string
			return string(decoded)
		}
		return str
	}

	// Strategy 3: Handle already-decoded JSON objects/arrays (map, slice, etc.)
	if jsonBytes, err := json.Marshal(value); err == nil {
		return string(jsonBytes)
	}

	// Fallback: return empty string if all strategies fail
	return ""
}

// plainJSONText returns the text the grid shows for a JSON string, number, boolean, or list of those.
// It returns false for objects, lists containing objects/lists, and anything that isn't valid JSON.
func plainJSONText(raw string) (string, bool) {
	var v interface{}
	if raw == "" || json.Unmarshal([]byte(raw), &v) != nil {
		return "", false
	}
	list, isList := v.([]interface{})
	if !isList {
		return scalarText(v)
	}
	if len(list) == 0 {
		return "", false
	}
	parts := make([]string, len(list))
	for i, item := range list {
		text, ok := scalarText(item)
		if !ok {
			return "", false
		}
		parts[i] = text
	}
	return strings.Join(parts, ", "), true
}

func scalarText(v interface{}) (string, bool) {
	switch val := v.(type) {
	case string:
		return val, true
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(val), true
	}
	return "", false
}

// isAIColumn checks if a column is an AI column by looking for promptId or promptConfig in ProcessorConfig
func isAIColumn(processorConfig interface{}) bool {
	if processorConfig == nil {
		return false
	}

	// ProcessorConfig is stored as interface{}, could be []byte, string, or map
	var configMap map[string]interface{}

	switch v := processorConfig.(type) {
	case []byte:
		if err := json.Unmarshal(v, &configMap); err != nil {
			return false
		}
	case string:
		if err := json.Unmarshal([]byte(v), &configMap); err != nil {
			return false
		}
	case map[string]interface{}:
		configMap = v
	default:
		return false
	}

	// Check if promptId or promptConfig exists
	if _, hasPromptID := configMap["promptId"]; hasPromptID {
		return true
	}
	if _, hasPromptConfig := configMap["promptConfig"]; hasPromptConfig {
		return true
	}

	return false
}

// formatCellValue formats a cell value as a string based on its data type
func (c *CSVExportConsumer) formatCellValue(cell *models.CellData, dataType string, columnType string, processorConfig interface{}, waterfallGroupID *string) string {
	if cell == nil {
		return ""
	}

	// Priority 1: Check for error/failure statuses - show the status
	if cell.ProcessingStatus == "failed" ||
		cell.ProcessingStatus == "condition_not_met" ||
		cell.ProcessingStatus == "validation_failed" ||
		cell.ProcessingStatus == "not_found" {
		return cell.ProcessingStatus
	}

	// Match extractCellValue in the grid API, including when a stale JSON result remains.
	if cell.ValueText != nil {
		text := *cell.ValueText
		if text == "nil" || text == "null" {
			return ""
		}
		return text
	}
	if cell.ValueBoolean != nil {
		return strconv.FormatBool(*cell.ValueBoolean)
	}
	if cell.ValueDate != nil {
		return cell.ValueDate.Format(time.RFC3339)
	}
	if number := csvStoredValue(cell.ValueNumber); number != nil {
		switch v := number.(type) {
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case []byte:
			return csvNumberText(string(v))
		case string:
			return csvNumberText(v)
		default:
			return fmt.Sprint(v)
		}
	}

	raw := formatJSONValue(cell.ValueJson)
	if raw == "" {
		return ""
	}
	if text, ok := plainJSONText(raw); ok {
		return text
	}

	// Only structured results use the grid's response badge. AI output stays readable.
	switch columnType {
	case "processor":
		if !isAIColumn(processorConfig) {
			return "Success"
		}
	case "derived":
		if waterfallGroupID != nil && *waterfallGroupID != "" {
			return "Success"
		}
	case "datasource":
		if dataType == "json" || dataType == "object" || dataType == "array" {
			return "Success"
		}
	}
	return raw
}

func csvNumberText(value string) string {
	if value == "nil" || value == "null" {
		return ""
	}
	if n, err := strconv.ParseFloat(value, 64); err == nil {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return value
}

// createExportAuditLog creates an audit log entry for the export (async, best-effort)
func (c *CSVExportConsumer) createExportAuditLog(ctx context.Context, job *models.ExportCSVJob, tableID, s3Path string, totalRecords int) {
	workspaceID := job.WorkspaceID
	userID := job.UserID
	message := fmt.Sprintf("Exported %d records to CSV", totalRecords)

	source := models.AuditSourceUser
	auditLog := models.AuditLog{
		WorkspaceID:       &workspaceID,
		InitiatedByUserID: &userID,
		EventType:         models.EventTypeTableExported,
		Message:           &message,
		Status:            "success",
		Details: map[string]interface{}{
			"export_job_id": job.ID,
			"table_id":      tableID,
			"s3_path":       s3Path,
			"file_name":     job.FileName,
			"total_records": totalRecords,
		},
		Source: &source,
	}

	if err := c.repo.CreateAuditLog(ctx, auditLog); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to create export audit log")
	}
}
