package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
)

var tracer trace.Tracer

type Response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

func initTracer() (*sdktrace.TracerProvider, error) {
	// Create OTLP exporter that sends to Jaeger
	exporter, err := otlptracehttp.New(
		context.Background(),
		otlptracehttp.WithEndpoint("localhost:4318"),
		otlptracehttp.WithInsecure(), // For local development
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName("microservice-2"),
			semconv.ServiceVersion("1.0.0"),
		)),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	tracer = tp.Tracer("microservice-2")
	log.Println("✅ Tracer initialized - sending traces to Jaeger at localhost:4318")
	return tp, nil
}

// Step 1: Validate Input request (70% chance it runs)
func validateInputRequest(ctx context.Context) bool {
	// 70% chance this operation runs
	if rand.Float64() > 0.7 {
		log.Println("  ⊘ Step 1: Validate Input Request SKIPPED (random)")
		return false
	}

	_, span := tracer.Start(ctx, "validate_input_request")
	defer span.End()

	duration := time.Duration(30+rand.Intn(70)) * time.Millisecond
	span.SetAttributes(
		attribute.String("step", "1_validate_input"),
		attribute.String("validation.type", "input_request"),
		attribute.Int("duration_ms", int(duration.Milliseconds())),
		attribute.Bool("executed", true),
	)
	log.Printf("  ✓ Step 1: Validate Input Request completed in %dms", duration.Milliseconds())
	time.Sleep(duration)
	return true
}

// Step 2: Process Request (80% chance it runs)
func processRequest(ctx context.Context) bool {
	// 80% chance this operation runs
	if rand.Float64() > 0.8 {
		log.Println("  ⊘ Step 2: Process Request SKIPPED (random)")
		return false
	}

	_, span := tracer.Start(ctx, "process_request")
	defer span.End()

	duration := time.Duration(100+rand.Intn(200)) * time.Millisecond
	span.SetAttributes(
		attribute.String("step", "2_process_request"),
		attribute.String("process.type", "business_logic"),
		attribute.Int("duration_ms", int(duration.Milliseconds())),
		attribute.Bool("executed", true),
	)
	log.Printf("  ✓ Step 2: Process Request completed in %dms", duration.Milliseconds())
	time.Sleep(duration)
	return true
}

// Optional Step 3: Cache Operation (50% chance it runs)
func cacheOperation(ctx context.Context) bool {
	// 50% chance this operation runs
	if rand.Float64() > 0.5 {
		log.Println("  ⊘ Step 3: Cache Operation SKIPPED (random)")
		return false
	}

	_, span := tracer.Start(ctx, "cache_operation")
	defer span.End()

	duration := time.Duration(20+rand.Intn(50)) * time.Millisecond
	span.SetAttributes(
		attribute.String("step", "3_cache_operation"),
		attribute.String("cache.type", "redis"),
		attribute.Int("duration_ms", int(duration.Milliseconds())),
		attribute.Bool("executed", true),
	)
	log.Printf("  ✓ Step 3: Cache Operation completed in %dms", duration.Milliseconds())
	time.Sleep(duration)
	return true
}

// Optional Step 4: Log Analytics (30% chance it runs)
func logAnalytics(ctx context.Context) bool {
	// 30% chance this operation runs
	if rand.Float64() > 0.3 {
		log.Println("  ⊘ Step 4: Log Analytics SKIPPED (random)")
		return false
	}

	_, span := tracer.Start(ctx, "log_analytics")
	defer span.End()

	duration := time.Duration(15+rand.Intn(35)) * time.Millisecond
	span.SetAttributes(
		attribute.String("step", "4_log_analytics"),
		attribute.String("analytics.type", "metrics"),
		attribute.Int("duration_ms", int(duration.Milliseconds())),
		attribute.Bool("executed", true),
	)
	log.Printf("  ✓ Step 4: Log Analytics completed in %dms", duration.Milliseconds())
	time.Sleep(duration)
	return true
}

// Gin Handler for Microservice-2
func handleProcess(c *gin.Context) {
	// IMPORTANT: Extract trace context from incoming HTTP headers
	ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
	ctx, span := tracer.Start(ctx, "handle_process_ms2")
	defer span.End()

	traceID := span.SpanContext().TraceID().String()
	spanID := span.SpanContext().SpanID().String()

	span.SetAttributes(
		attribute.String("trace_id", traceID),
		attribute.String("span_id", spanID),
		attribute.String("http.method", c.Request.Method),
		attribute.String("http.path", c.Request.URL.Path),
		attribute.String("service", "microservice-2"),
	)

	log.Println("\n" + strings.Repeat("-", 60))
	log.Printf("📨 MICROSERVICE-2 RECEIVED CALL")
	log.Printf("   TraceID: %s (inherited from MS-1)", traceID)
	log.Printf("   SpanID: %s", spanID)
	log.Printf("🔍 View in Jaeger: http://localhost:16686/trace/%s", traceID)
	log.Println(strings.Repeat("-", 60))

	// Track which operations executed
	executedOps := []string{}
	skippedOps := []string{}

	// Step 1: Validate Input request (70% probability)
	if validateInputRequest(ctx) {
		executedOps = append(executedOps, "validate_input")
	} else {
		skippedOps = append(skippedOps, "validate_input")
	}

	// Step 2: Process Request (80% probability)
	if processRequest(ctx) {
		executedOps = append(executedOps, "process_request")
	} else {
		skippedOps = append(skippedOps, "process_request")
	}

	// Step 3: Cache Operation (50% probability)
	if cacheOperation(ctx) {
		executedOps = append(executedOps, "cache_operation")
	} else {
		skippedOps = append(skippedOps, "cache_operation")
	}

	// Step 4: Log Analytics (30% probability)
	if logAnalytics(ctx) {
		executedOps = append(executedOps, "log_analytics")
	} else {
		skippedOps = append(skippedOps, "log_analytics")
	}

	// Add summary attributes to main span
	span.SetAttributes(
		attribute.StringSlice("operations.executed", executedOps),
		attribute.StringSlice("operations.skipped", skippedOps),
		attribute.Int("operations.executed_count", len(executedOps)),
		attribute.Int("operations.skipped_count", len(skippedOps)),
	)

	// Final step: Give response to calling microservice
	log.Println("  ✓ Final: Sending response back to Microservice-1")
	log.Printf("  📊 Summary: %d operations executed, %d skipped", len(executedOps), len(skippedOps))

	response := Response{
		Status:  "success",
		Message: fmt.Sprintf("Processed by MS-2 (%d ops executed, %d skipped)", len(executedOps), len(skippedOps)),
	}

	c.JSON(http.StatusOK, response)

	log.Println(strings.Repeat("-", 60))
	log.Printf("✅ MICROSERVICE-2 COMPLETED - TraceID: %s", traceID)
	log.Println(strings.Repeat("-", 60) + "\n")
}

// Health check endpoint
func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "healthy",
		"service": "microservice-2",
	})
}

func main() {
	rand.Seed(time.Now().UnixNano())

	// Initialize OpenTelemetry tracer
	tp, err := initTracer()
	if err != nil {
		log.Fatalf("Failed to initialize tracer: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}()

	// Create Gin router
	router := gin.Default()

	// Define routes
	router.POST("/process", handleProcess)
	router.GET("/health", healthCheck)

	log.Println("╔════════════════════════════════════════════════════╗")
	log.Println("║    MICROSERVICE-2 STARTED (WITH JAEGER)           ║")
	log.Println("║    Port: 8081                                      ║")
	log.Println("║    Endpoint: POST /process                         ║")
	log.Println("║    Health: GET /health                             ║")
	log.Println("║    Jaeger UI: http://localhost:16686               ║")
	log.Println("║    🎲 Random Operations: ENABLED                   ║")
	log.Println("╚════════════════════════════════════════════════════╝")

	// Start server
	if err := router.Run(":8081"); err != nil {
		log.Fatal(err)
	}
}
