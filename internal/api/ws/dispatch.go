package ws

import (
	"strings"

	"github.com/gin-gonic/gin"
)

func Dispatch(
	rest gin.HandlerFunc,
	live gin.HandlerFunc,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		chosen(c, rest, live)(c)
	}
}

func chosen(
	c *gin.Context,
	rest gin.HandlerFunc,
	live gin.HandlerFunc,
) gin.HandlerFunc {
	if strings.EqualFold(c.GetHeader("Upgrade"), "websocket") {
		return live
	}
	return rest
}
