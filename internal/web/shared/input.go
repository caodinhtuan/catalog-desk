package shared

import (
	"net/http"
	"strconv"
)

func IntForm(r *http.Request, key string) int64 {
	n, err := strconv.ParseInt(r.PostForm.Get(key), 10, 64)
	if err != nil {
		return -1 << 63
	}
	return n
}
