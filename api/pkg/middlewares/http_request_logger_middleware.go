package middlewares

import (
	"fmt"
	"slices"

	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/gofiber/fiber/v3"
)

const (
	clientVersionHeader = "X-Client-Version"
)

// HTTPRequestLogger adds a trace for an HTTP request
func HTTPRequestLogger(tracer telemetry.Tracer, logger telemetry.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		_, span, ctxLogger := tracer.StartFromFiberCtxWithLogger(c, logger)
		defer span.End()

		response := c.Next()

		statusCode := c.Response().StatusCode()
		span.AddEvent(fmt.Sprintf("finished handling request with traceID: [%s], statusCode: [%d]", span.SpanContext().TraceID().String(), statusCode))
		if statusCode >= 300 && !slices.Contains([]int{401, 402}, statusCode) {
			// Request bodies can contain SMS content, phone numbers, attachments, or credentials.
			// Keep operational context without copying potentially sensitive payloads into logs.
			ctxLogger.WithString("client.version", c.Get(clientVersionHeader)).Warn(
				stacktrace.NewErrorf("http.status [%d], method [%s], path [%s]", statusCode, c.Method(), c.Path()),
			)
		}

		return response
	}
}
