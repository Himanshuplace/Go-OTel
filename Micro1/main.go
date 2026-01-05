package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strings"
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
	TraceID string `json:"trace_id"`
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
			semconv.ServiceName("microservice-1"),
			semconv.ServiceVersion("1.0.0"),
		)),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	tracer = tp.Tracer("microservice-1")
	log.Printf("✅ Tracer initialized - sending traces to %s via gRPC", endpoint)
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

// Step 3: Call Microservice-2 (NOTE: logic is removed or changed? wait, M1 is the end of chain now?
// The original code had M1 calling M2. But the new requirement is likely M3 -> M2 -> M1.
// If M1 is the END of the chain, it should NOT call M2.
// However, the original code had M1 calling M2.
// "create another Microservice 3 ... send backe to Microservice2 ... and then send to microservice 1"
// Implementation Plan said: "Chain: M3 -> M2 -> M1".
// So M1 should probably NOT call M2 anymore, otherwise we have a loop or infinite chain if M2 calls M1.
// I will REMOVE the call to M2 from M1, and just have M1 do its local work and return.)

// Step 5: DB Operation (renamed to avoid confusion with prev numbering)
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
	// With otelgin middleware, context already has span
	ctx := c.Request.Context()
	span := trace.SpanFromContext(ctx)

	traceID := span.SpanContext().TraceID().String()
	span.SetAttributes(
		attribute.String("trace_id", traceID),
		attribute.String("http.method", c.Request.Method),
		attribute.String("http.path", c.Request.URL.Path),
	)

	log.Println("\n" + strings.Repeat("=", 60))
	log.Printf("🚀 MICROSERVICE-1 REQUEST RECEIVED - TraceID: %s", traceID)
	log.Println(strings.Repeat("=", 60))

	// Step 1: Validation
	performValidation(ctx)

	// Step 2: DB Insert
	performDBInsert(ctx)

	// Step 4: Just log (previously received response, now M1 is a sink/terminal node)
	log.Println("✓ Step 4: Logic executed locally (Termination of chain)")

	// Step 5: DB Operation
	performDBOperation(ctx)

	// Step 6: Give response
	log.Println("✓ Step 6: Sending response")
	response := Response{
		Status:  "success",
		Message: "Microservice 1 processing complete",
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
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(otelgin.Middleware("microservice-1"))

	// Define route
	r.POST("/api/request", handleRequest)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	log.Println("microservice-1 starting on :8080")
	// Start server
	if err := r.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}
