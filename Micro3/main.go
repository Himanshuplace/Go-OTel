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
		otlptracegrpc.WithDialOption(grpc.WithBlock()), // Wait for connection
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName("microservice-3"),
			semconv.ServiceVersion("1.0.0"),
		)),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	tracer = tp.Tracer("microservice-3")
	log.Printf("✅ Tracer initialized - sending traces to %s via gRPC", endpoint)
	return tp, nil
}

func callMicroservice2(ctx context.Context) (string, error) {
	ctx, span := tracer.Start(ctx, "call_microservice_2")
	defer span.End()

	url := os.Getenv("MICROSERVICE_2_URL")
	if url == "" {
		url = "http://localhost:8081/process"
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		span.RecordError(err)
		return "", err
	}

	// Manual injection is not strictly needed if we use otp http client,
	// but manual is good for clarity here as we don't have instrumentation wrapper on client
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

func handleStart(c *gin.Context) {
	// Root span for this service
	// Using otelgin middleware but let's be explicit with child spans
	ctx := c.Request.Context()
	ctx, span := tracer.Start(ctx, "handle_start_m3")
	defer span.End()

	span.SetAttributes(attribute.String("desc", "Microservice 3 Entry"))

	// Simulate some work
	func(ctx context.Context) {
		_, span := tracer.Start(ctx, "local_processing_m3")
		defer span.End()
		time.Sleep(time.Duration(rand.Intn(100)) * time.Millisecond)
		log.Println("Internal processing in M3 done")
	}(ctx)

	// Call M2
	respFromM2, err := callMicroservice2(ctx)
	if err != nil {
		log.Printf("Error calling M2: %v", err)
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{
		"status": "success",
		"from_m3": "processed",
		"chain_response": respFromM2,
	})
}

func main() {
	// Init Tracer
	tp, err := initTracer()
	if err != nil {
		log.Fatalf("Failed to init tracer: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("Error shutting down tracer: %v", err)
		}
	}()

	r := gin.New()
	r.Use(gin.Recovery())
	// Use otelgin middleware to automatically start spans from headers
	r.Use(otelgin.Middleware("microservice-3"))

	// Metrics endpoint
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	r.POST("/api/start", handleStart)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}
	
	log.Printf("Microservice 3 starting on port %s...", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
