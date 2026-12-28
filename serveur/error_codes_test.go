package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
)

// errorCodes is the contract of the API: every error code it may answer, with its
// status. The site and the PC program choose their text from it. Same list in
// memoire/correspondances.md.
var errorCodes = map[string]string{
	"account_blocked":       "StatusForbidden",
	"account_not_verified":  "StatusForbidden",
	"account_queue_full":    "StatusTooManyRequests",
	"already_verified":      "StatusConflict",
	"bad_request":           "StatusBadRequest",
	"database_unavailable":  "StatusServiceUnavailable",
	"details_unavailable":   "StatusNotFound",
	"device_not_found":      "StatusNotFound",
	"device_limit_reached":  "StatusConflict",
	"different_account":     "StatusConflict",
	"email_disabled":        "StatusServiceUnavailable",
	"email_taken":           "StatusConflict",
	"fight_not_found":       "StatusNotFound",
	"gw2_unavailable":       "StatusBadGateway",
	"insufficient_scope":    "StatusForbidden",
	"internal_error":        "StatusInternalServerError",
	"invalid_challenge":     "StatusForbidden",
	"invalid_code":          "StatusForbidden",
	"invalid_credentials":   "StatusForbidden",
	"invalid_device_name":   "StatusBadRequest",
	"invalid_email":         "StatusBadRequest",
	"invalid_link":          "StatusForbidden",
	"invalid_log":           "StatusUnprocessableEntity",
	"invalid_parameter":     "StatusBadRequest",
	"invalid_subtoken":      "StatusForbidden",
	"invalid_token":         "StatusUnauthorized",
	"log_not_found":         "StatusNotFound",
	"log_too_large":         "StatusRequestEntityTooLarge",
	"membership_expired":    "StatusForbidden",
	"not_assignable":        "StatusConflict",
	"queue_full":            "StatusServiceUnavailable",
	"rate_limited":          "StatusTooManyRequests",
	"storage_full":          "StatusServiceUnavailable",
	"upload_interrupted":    "StatusBadRequest",
	"upload_quota_exceeded": "StatusTooManyRequests",
	"vault_empty":           "StatusNotFound",
}

// checkError verifies an answer of the API; every test request goes through it.
func (b *banc) checkError(what string, status int, v map[string]any) {
	b.Helper()
	if status < 400 {
		return
	}
	code, _ := v["code"].(string)
	message, _ := v["message"].(string)
	if errorCodes[code] == "" || message == "" || len(v) != 2 {
		b.Errorf("%s: error %d outside the contract: %v", what, status, v)
	}
}

// Reads the source, so that an error no other test triggers is checked too.
func TestEveryErrorHasAListedCode(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	set := token.NewFileSet()
	var name func(ast.Expr) string
	name = func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.Ident:
			return e.Name
		case *ast.SelectorExpr:
			return name(e.X) + "." + e.Sel.Name
		}
		return "?"
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(set, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			function := ""
			if fd, ok := d.(*ast.FuncDecl); ok {
				function = fd.Name.Name
			}
			ast.Inspect(d, func(n ast.Node) bool {
				var status, code ast.Expr
				switch n := n.(type) {
				case *ast.CompositeLit:
					if name(n.Type) != "refusal" {
						return true
					}
					if len(n.Elts) != 3 {
						t.Errorf("%s: status, code and message expected", set.Position(n.Pos()))
						return true
					}
					status, code = n.Elts[0], n.Elts[1]
				case *ast.CallExpr:
					called := name(n.Fun)
					switch {
					case called == "writeErrorCode" && function != "fail": // fail forwards a refusal, checked above
						status, code = n.Args[1], n.Args[2]
					case called == "writeJSON" && function != "writeErrorCode":
						if s := name(n.Args[1]); s != "http.StatusOK" && s != "http.StatusCreated" && s != "http.StatusAccepted" {
							t.Errorf("%s: %s answered without writeErrorCode", set.Position(n.Pos()), s)
						}
						return true
					case called == "http.Error" || called == "http.NotFound":
						t.Errorf("%s: %s answers without a code", set.Position(n.Pos()), called)
						return true
					case strings.HasSuffix(called, ".WriteHeader") && function != "writeJSON" && function != "WriteHeader":
						if s := name(n.Args[0]); s != "http.StatusNoContent" {
							t.Errorf("%s: %s answered without a code", set.Position(n.Pos()), s)
						}
						return true
					default:
						return true
					}
				default:
					return true
				}
				text := ""
				if l, ok := code.(*ast.BasicLit); ok {
					text, _ = strconv.Unquote(l.Value)
				}
				if wanted := errorCodes[text]; wanted == "" || name(status) != "http."+wanted {
					t.Errorf("%s: code %q with %s, outside the contract", set.Position(n.Pos()), text, name(status))
				}
				used[text] = true
				return true
			})
		}
	}
	for code := range errorCodes {
		if !used[code] {
			t.Errorf("code %s is never answered", code)
		}
	}
}

func TestTechnicalErrorCodes(t *testing.T) {
	b := monter(t, nil)
	get := func(path string) string {
		status, v := b.appel("GET", path, b.jeton, nil)
		return fmt.Sprint(status, " ", v["code"])
	}
	b.attendu("unknown log", get("/api/logs/999"), "404 log_not_found")
	for _, q := range []string{"page=x", "page=0", "boss=x", "result=x", "from=x", "boss=1" + strings.Repeat("&boss=1", 20)} {
		b.attendu(q, get("/api/fights?"+q), "400 invalid_parameter")
	}
	for body, wanted := range map[string]string{"text": "422 invalid_log", strings.Repeat("x", 1<<20+1): "413 log_too_large"} {
		status, v := b.appel("POST", "/api/logs", b.jeton, []byte(body))
		b.attendu("refused log", fmt.Sprint(status, " ", v["code"]), wanted)
	}
	r := httptest.NewRequest("POST", "/api/logs", iotest.ErrReader(errors.New("cut")))
	r.Header.Set("Authorization", "Bearer "+b.jeton)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	b.attendu("interrupted upload", w.Code, http.StatusBadRequest)
	b.attendu("its code", strings.Contains(w.Body.String(), `"code":"upload_interrupted"`), true)
	b.base.Close()
	b.attendu("health without database", get("/api/health"), "503 database_unavailable")
	b.attendu("request without database", get("/api/fights"), "500 internal_error")
}
