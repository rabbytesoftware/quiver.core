package ws

import (
	"context"
	"encoding/json"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	outputdto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	apiws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func output(
	svc usecases.OutputUsecase,
) gin.HandlerFunc {
	return func(
		c *gin.Context,
	) {
		followOutput(c, svc)
	}
}

func followOutput(
	c *gin.Context,
	svc usecases.OutputUsecase,
) {
	ctx, leave := context.WithCancel(c.Request.Context())
	defer leave()

	ns := domain.Namespace(c.Param("ns"))
	asked := outputdto.RequestFrom(c.Query("method"), c.Query("tail"))
	feed, err := svc.Follow(ctx, ns, asked.Method, asked.Lines)
	if err != nil {
		libs.WriteFailure(c, err, string(ns))
		return
	}

	apiws.Stream(c, leave, func(
		send func(
			data []byte,
		) bool,
	) bool {
		return writeOutput(feed, send)
	})
}

func writeOutput(
	feed models.OutputFeed,
	send func(
		data []byte,
	) bool,
) bool {
	for text := range feed.Text {
		if !sendEvent(send, outputdto.TextEventFrom(feed, text)) {
			return false
		}
	}
	if feed.Err() != nil {
		return false
	}
	return sendEvent(send, outputdto.EndedEventFrom(feed))
}

func sendEvent(
	send func(
		data []byte,
	) bool,
	event outputdto.EventDTO,
) bool {
	data, err := json.Marshal(event)
	return err == nil && send(data)
}
