package api

import "net/http"

// JSON, Fail and Decode are the helpers a route added with Mount uses, so it answers the way the rest of the web API does.
func JSON(w http.ResponseWriter, v any)               { writeJSON(w, v) }
func Fail(w http.ResponseWriter, code int, err error) { fail(w, code, err) }
func Decode(r *http.Request, v any) error             { return decodeBody(r, v) }
