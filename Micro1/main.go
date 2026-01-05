package main

import (
	"context"
	"fmt"
	"io"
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
	TraceID string `json:"trace_id"`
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
			semconv.ServiceName("microservice-1"), // or microservice-2
			semconv.ServiceVersion("1.0.0"),
		)),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	tracer = tp.Tracer("microservice-1") // or microservice-2
	log.Println("✅ Tracer initialized - sending traces to Jaeger at localhost:4318")
	return tp, nil
}

// Step 1: Validation
func performValidation(ctx context.Context) {
	_, span := tracer.Start(ctx, "validation")
	defer span.End()

	duration := time.Duration(50+rand.Intn(100)) * time.Millisecond
	span.SetAttributes(
		attribute.String("step", "1_validation"),
		attribute.Int("duration_ms", int(duration.Milliseconds())),
	)
	log.Printf("✓ Step 1: Validation completed in %dms", duration.Milliseconds())
	time.Sleep(duration)
}

// Step 2: DB Insert
func performDBInsert(ctx context.Context) {
	_, span := tracer.Start(ctx, "db_insert")
	defer span.End()

	duration := time.Duration(100+rand.Intn(150)) * time.Millisecond
	span.SetAttributes(
		attribute.String("step", "2_db_insert"),
		attribute.String("db.operation", "insert"),
		attribute.String("db.table", "orders"),
		attribute.Int("duration_ms", int(duration.Milliseconds())),
	)
	log.Printf("✓ Step 2: DB Insert completed in %dms", duration.Milliseconds())
	time.Sleep(duration)
}

// Step 3: Call Microservice-2 (Pass context)
func callMicroservice2(ctx context.Context) (string, error) {
	ctx, span := tracer.Start(ctx, "call_microservice_2")
	defer span.End()

	span.SetAttributes(attribute.String("step", "3_call_microservice_2"))
	log.Println("→ Step 3: Calling Microservice-2 (Passing context via headers)...")

	req, err := http.NewRequestWithContext(ctx, "POST", "http://localhost:8081/process", nil)
	if err != nil {
		span.RecordError(err)
		return "", err
	}

	// IMPORTANT: Inject trace context into HTTP headers
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
	req.Header.Set("Content-Type", "application/json")

	span.SetAttributes(
		attribute.String("http.method", "POST"),
		attribute.String("http.url", "http://localhost:8081/process"),
	)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		log.Printf("✗ Error calling Microservice-2: %v", err)
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		span.RecordError(err)
		return "", err
	}

	span.SetAttributes(
		attribute.Int("http.status_code", resp.StatusCode),
	)

	log.Printf("✓ Step 3: Received response from Microservice-2")
	return string(body), nil
}

// Step 5: DB Operation
func performDBOperation(ctx context.Context) {
	_, span := tracer.Start(ctx, "db_operation")
	defer span.End()

	duration := time.Duration(80+rand.Intn(120)) * time.Millisecond
	span.SetAttributes(
		attribute.String("step", "5_db_operation"),
		attribute.String("db.operation", "update"),
		attribute.String("db.table", "orders"),
		attribute.Int("duration_ms", int(duration.Milliseconds())),
	)
	log.Printf("✓ Step 5: DB Operation completed in %dms", duration.Milliseconds())
	time.Sleep(duration)
}

// Gin Handler - orchestrates all steps
func handleRequest(c *gin.Context) {
	// Extract trace context from Gin request headers
	ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
	ctx, span := tracer.Start(ctx, "handle_request")
	defer span.End()

	traceID := span.SpanContext().TraceID().String()
	span.SetAttributes(
		attribute.String("trace_id", traceID),
		attribute.String("http.method", c.Request.Method),
		attribute.String("http.path", c.Request.URL.Path),
	)

	log.Println("\n" + strings.Repeat("=", 60))
	log.Printf("🚀 NEW REQUEST RECEIVED - TraceID: %s", traceID)
	log.Println(strings.Repeat("=", 60))

	// Step 1: Validation
	performValidation(ctx)

	// Step 2: DB Insert
	performDBInsert(ctx)

	// Step 3: Call Microservice-2 (Pass context via headers)
	ms2Response, err := callMicroservice2(ctx)
	if err != nil {
		span.RecordError(err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to call microservice-2",
		})
		return
	}

	// Step 4: Receive Response (implicit - already received)
	log.Println("✓ Step 4: Response received from Microservice-2")

	// Step 5: DB Operation
	performDBOperation(ctx)

	// Step 6: Give response to FE
	log.Println("✓ Step 6: Sending response to Frontend")
	response := Response{
		Status:  "success",
		Message: fmt.Sprintf("All steps completed. MS2 says: %s", ms2Response),
		TraceID: traceID,
	}

	c.JSON(http.StatusOK, response)

	log.Println(strings.Repeat("=", 60))
	log.Printf("✅ REQUEST COMPLETED - TraceID: %s", traceID)
	log.Println(strings.Repeat("=", 60) + "\n")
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

	// Define route
	router.POST("/api/request", handleRequest)

	log.Println("╔════════════════════════════════════════════════════╗")
	log.Println("║         MICROSERVICE-1 STARTED (GIN)              ║")
	log.Println("║         Port: 8080                                 ║")
	log.Println("║         Endpoint: POST /api/request                ║")
	log.Println("╚════════════════════════════════════════════════════╝")

	// Start server
	if err := router.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}
