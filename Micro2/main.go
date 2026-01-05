package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var tracer trace.Tracer

type Response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

func initTracer() (*sdktrace.TracerProvider, error) {
	ctx := context.Background()
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		endpoint = "localhost:4317"
	}

	// Create OTLP exporter that sends to Collector via gRPC
	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(endpoint),
		otlptracegrpc.WithTransportCredentials(insecure.NewCredentials()),
		otlptracegrpc.WithDialOption(grpc.WithBlock()),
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
	log.Printf("✅ Tracer initialized - sending traces to %s via gRPC", endpoint)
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

// Call Microservice 1
func callMicroservice1(ctx context.Context) (string, error) {
	ctx, span := tracer.Start(ctx, "call_microservice_1")
	defer span.End()

	url := os.Getenv("MICROSERVICE_1_URL")
	if url == "" {
		url = "http://localhost:8080/api/request"
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		span.RecordError(err)
		return "", err
	}
	
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		span.RecordError(err)
		return "", err
	}

	span.SetAttributes(attribute.Int("http.status_code", resp.StatusCode))
	return string(body), nil
}

// Gin Handler for Microservice-2
func handleProcess(c *gin.Context) {
	// Otelgin middleware puts span in context
	ctx := c.Request.Context()
	span := trace.SpanFromContext(ctx)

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
	log.Printf("   TraceID: %s (inherited if available)", traceID)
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

	// CALL MICROSERVICE 1
	log.Println("  → Calling Microservice 1...")
	respM1, err := callMicroservice1(ctx)
	if err != nil {
		log.Printf("Error calling M1: %v", err)
		c.JSON(500, gin.H{"error": "Failed to call Microservice 1"})
		return
	}
	log.Println("  ✓ Response received from Microservice 1")

	// Add summary attributes to main span
	span.SetAttributes(
		attribute.StringSlice("operations.executed", executedOps),
		attribute.StringSlice("operations.skipped", skippedOps),
		attribute.Int("operations.executed_count", len(executedOps)),
		attribute.Int("operations.skipped_count", len(skippedOps)),
	)

	// Final step: Give response
	log.Println("  ✓ Final: Sending response")
	
	response := Response{
		Status:  "success",
		Message: fmt.Sprintf("Processed by MS-2 (%d ops) -> M1: %s", len(executedOps), respM1),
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
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(otelgin.Middleware("microservice-2"))

	// Define routes
	r.POST("/process", handleProcess)
	r.GET("/health", healthCheck)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	log.Println("microservice-2 starting on :8081")

	// Start server
	if err := r.Run(":8081"); err != nil {
		log.Fatal(err)
	}
}
