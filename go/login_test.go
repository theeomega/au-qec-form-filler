package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

type loginTransport func(*http.Request) (*http.Response, error)

func (transport loginTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestLoginUsesSameSessionForCaptchaAndSinglePost(t *testing.T) {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	oldTransport := client.Transport
	defer func() { client.Transport = oldTransport }()
	requests := 0
	client.Transport = loginTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Request: req}
		switch requests {
		case 1:
			if req.Method != http.MethodGet || req.URL.String() != LoginURL {
				t.Fatalf("unexpected login page request: %s %s", req.Method, req.URL)
			}
			resp.Header.Set("Set-Cookie", "captcha-test=session; Path=/qec; Secure")
			resp.Body = io.NopCloser(strings.NewReader(`<input type="hidden" name="__VIEWSTATE" value="page"><input type="hidden" name="__VIEWSTATE1" value="chunk"><img id="ctl00_imgCaptcha" src="CaptchaImage.ashx?ctx=login&amp;t=123">`))
		case 2, 3:
			cookie, err := req.Cookie("captcha-test")
			if err != nil || cookie.Value != "session" {
				t.Fatal("login page cookie was missing")
			}
			if requests == 2 {
				if req.Method != http.MethodGet || req.URL.Path != "/qec/CaptchaImage.ashx" {
					t.Fatalf("unexpected CAPTCHA request: %s %s", req.Method, req.URL)
				}
				resp.Body = io.NopCloser(bytes.NewReader(pngData.Bytes()))
			} else {
				if req.Method != http.MethodPost || req.URL.String() != LoginURL {
					t.Fatal("expected a login submission")
				}
				if err := req.ParseForm(); err != nil {
					t.Fatal(err)
				}
				for key, value := range map[string]string{
					"ctl00$ContentPlaceHolder2$txtCaptcha": "AB123C",
					"ctl00$ContentPlaceHolder2$txtHpField": "",
					"__EVENTTARGET":                        "", "__EVENTARGUMENT": "", "__LASTFOCUS": "",
					"__VIEWSTATE": "page", "__VIEWSTATE1": "chunk",
				} {
					if !req.PostForm.Has(key) || req.PostForm.Get(key) != value {
						t.Errorf("unexpected value for %q", key)
					}
				}
				resp.StatusCode = http.StatusServiceUnavailable
				resp.Body = io.NopCloser(strings.NewReader("temporarily unavailable"))
			}
		default:
			t.Fatal("unexpected retry")
		}
		return resp, nil
	})
	pageResp, err := makeRequest(http.MethodGet, LoginURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	page, err := readLoginPage(pageResp)
	if err != nil {
		t.Fatal(err)
	}
	target, err := captchaImageURL(page)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadCaptcha(target); err != nil {
		t.Fatal(err)
	}
	if err := submitLogin(loginPayload(page, "123", "test-password", "AB123C")); err == nil {
		t.Fatal("503 was treated as a successful login")
	}
	if requests != 3 {
		t.Fatalf("got %d requests, want exactly 3", requests)
	}
}

func TestLoginPageStopsOnAUPause(t *testing.T) {
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("<html><body>Access is temporarily locked for 2 minute(s) and 5 second(s).</body></html>")),
	}
	if _, err := readLoginPage(resp); err == nil || !strings.Contains(err.Error(), "2 minute(s) and 5 second(s)") {
		t.Fatalf("expected AU's countdown, got %v", err)
	}
}

func TestCaptchaPreviewUsesOriginalDimensions(t *testing.T) {
	const width, height = 180, 60
	preview := filepath.Join(t.TempDir(), "security code.html")
	if err := writeCaptchaPreview(preview, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	page, err := goquery.NewDocumentFromReader(file)
	if err != nil {
		t.Fatal(err)
	}
	img := page.Find("img")
	if img.AttrOr("width", "") != "180" || img.AttrOr("height", "") != "60" {
		t.Fatal("preview scales the CAPTCHA")
	}
	encoded, ok := strings.CutPrefix(img.AttrOr("src", ""), "data:image/png;base64,")
	if !ok {
		t.Fatal("the preview should embed the CAPTCHA without a second portal request")
	}
	config, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)))
	if err != nil || config.Width != width || config.Height != height {
		t.Fatalf("expected the original CAPTCHA dimensions, got %+v, %v", config, err)
	}
}

func TestLoginReportsPortalRejection(t *testing.T) {
	for _, check := range []struct {
		name, page, want string
		status           int
	}{
		{"wrong CAPTCHA", `<span id="ctl00_lblError">Invalid security code</span>`, "AU rejected the security code", 400},
		{"wrong password", `<span id="ctl00_lblError">Invalid credentials</span>`, "Check your registration number and password", 401},
		{"success", `<span id="ctl00_user">Test student</span><a href="Logout.aspx">Sign out</a>`, "", 200},
	} {
		t.Run(check.name, func(t *testing.T) {
			oldTransport := client.Transport
			t.Cleanup(func() { client.Transport = oldTransport })
			client.Transport = loginTransport(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: check.status,
					Header:     make(http.Header),
					Request:    req,
					Body:       io.NopCloser(strings.NewReader(check.page)),
				}, nil
			})
			err := submitLogin(nil)
			if (check.want == "" && err != nil) || (check.want != "" && (err == nil || !strings.Contains(err.Error(), check.want))) {
				t.Fatalf("wanted %q, got %v", check.want, err)
			}
		})
	}
}
