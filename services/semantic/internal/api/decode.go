package api

import (
	"encoding/json"

	"github.com/gin-gonic/gin"
)

func decodeStrict(c *gin.Context, dst any) error {
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
