package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/term"
)

var (
	captchaCode = regexp.MustCompile(`^[A-Z0-9]{6}$`)
	portalWait  = regexp.MustCompile(`(?i)\b(?:access|account)\s+(?:is\s+)?temporarily\s+locked\s+for\s+[0-9]+\s*minute(?:\(s\)|s)?\s*(?:and\s+)?[0-9]+\s*second(?:\(s\)|s)?`)
)

func signIn() error {
	response, err := makeRequest(http.MethodGet, LoginURL, nil)
	if err != nil {
		return fmt.Errorf("could not open AU sign-in: %w", err)
	}
	page, err := readLoginPage(response)
	if err != nil {
		return err
	}
	if getHiddenFields(page).ViewState == "" {
		return errors.New("the AU sign-in page did not provide its session fields")
	}
	imageURL, err := captchaImageURL(page)
	if err != nil {
		return err
	}
	captcha, err := loadCaptcha(imageURL)
	if err != nil {
		return err
	}
	cleanup := showCaptcha(captcha)
	defer cleanup()

	registration := prompt("Enter your ID: ", false)
	password := prompt("Enter your password: ", true)
	code := strings.ToUpper(prompt("Enter the six-character AU security code: ", false))
	if registration == "" || password == "" {
		return errors.New("enter your registration number and password")
	}
	if !captchaCode.MatchString(code) {
		return errors.New("enter exactly six letters or numbers for the AU security code")
	}
	fmt.Println("Checking sign-in with AU…")
	return submitLogin(loginPayload(page, registration, password, code))
}

func readLoginPage(resp *http.Response) (*goquery.Document, error) {
	defer resp.Body.Close()
	doc, err := goquery.NewDocumentFromReader(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, errors.New("could not read the AU sign-in response")
	}
	if wait := portalWait.FindString(strings.Join(strings.Fields(doc.Find("body").Text()), " ")); wait != "" {
		return nil, fmt.Errorf("AU sign-in paused: %s. Wait before trying again", wait)
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusLocked {
		return nil, errors.New("AU has paused sign-in. Wait before trying again")
	}
	if resp.StatusCode != http.StatusOK {
		return doc, fmt.Errorf("AU sign-in returned HTTP %d", resp.StatusCode)
	}
	return doc, nil
}

func captchaImageURL(doc *goquery.Document) (string, error) {
	src, _ := doc.Find("img[id$='_imgCaptcha']").First().Attr("src")
	base, _ := url.Parse(LoginURL)
	target, err := base.Parse(src)
	if err != nil || target.Scheme != base.Scheme || target.Host != base.Host || target.User != nil ||
		target.Path != "/qec/CaptchaImage.ashx" || target.Query().Get("ctx") != "login" {
		return "", errors.New("the AU sign-in page did not provide a security code image")
	}
	return target.String(), nil
}

func loadCaptcha(imageURL string) (image.Image, error) {
	resp, err := makeRequest(http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("could not load the AU security code: %w", err)
	}
	defer resp.Body.Close()
	const maxBytes = 256 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || resp.StatusCode != http.StatusOK || len(data) > maxBytes {
		return nil, errors.New("could not load the AU security code image")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 1024 || config.Height > 1024 {
		return nil, errors.New("AU returned an invalid security code image")
	}
	captcha, _, err := image.Decode(bytes.NewReader(data))
	return captcha, err
}

func showCaptcha(captcha image.Image) func() {
	directory, err := os.MkdirTemp("", "au-qec-captcha-")
	if err == nil {
		preview := filepath.Join(directory, "au-security-code.html")
		if err := writeCaptchaPreview(preview, captcha); err == nil {
			fmt.Printf("AU security code preview: %s\n", preview)
			if command := captchaViewer(preview); command != nil && command.Start() == nil {
				go func() { _ = command.Wait() }()
				fmt.Println("Read the image in your browser, then return here to enter it.")
				return func() { _ = os.RemoveAll(directory) }
			}
			fmt.Println("Open the preview file to see the security code at its original size.")
			if runtime.GOOS != "windows" {
				displayCaptchaInTerminal(captcha)
			}
			return func() { _ = os.RemoveAll(directory) }
		}
		_ = os.RemoveAll(directory)
	}
	displayCaptchaInTerminal(captcha)
	return func() {}
}

func writeCaptchaPreview(path string, captcha image.Image) error {
	var pngImage bytes.Buffer
	if err := png.Encode(&pngImage, captcha); err != nil {
		return err
	}
	bounds := captcha.Bounds()
	page := fmt.Sprintf(`<!doctype html><html lang="en"><meta charset="utf-8"><title>AU security code</title>
<h1>AU security code</h1>
<img alt="AU security code image" width="%d" height="%d" src="data:image/png;base64,%s">
<p>Enter the six characters in the terminal where you started QEC.</p></html>`,
		bounds.Dx(), bounds.Dy(), base64.StdEncoding.EncodeToString(pngImage.Bytes()))
	return os.WriteFile(path, []byte(page), 0600)
}

func captchaViewer(path string) *exec.Cmd {
	switch runtime.GOOS {
	case "windows":
		fileURL := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(path)}
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", fileURL.String())
	case "darwin":
		return exec.Command("open", path)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return nil
		}
		return exec.Command("xdg-open", path)
	}
}

func displayCaptchaInTerminal(captcha image.Image) {
	bounds := captcha.Bounds()
	width := min(bounds.Dx(), 64)
	if columns, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && columns > 1 {
		width = min(width, columns-1)
	}
	height := max(1, bounds.Dy()*width/bounds.Dx())
	var display strings.Builder
	for y := 0; y < height; y += 2 {
		for x := 0; x < width; x++ {
			sourceX := bounds.Min.X + x*bounds.Dx()/width
			top := bounds.Min.Y + y*bounds.Dy()/height
			bottom := bounds.Min.Y + min(y+1, height-1)*bounds.Dy()/height
			r1, g1, b1, _ := captcha.At(sourceX, top).RGBA()
			r2, g2, b2, _ := captcha.At(sourceX, bottom).RGBA()
			fmt.Fprintf(&display, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", r1>>8, g1>>8, b1>>8, r2>>8, g2>>8, b2>>8)
		}
		display.WriteString("\x1b[0m\n")
	}
	fmt.Print(display.String())
}

func loginPayload(page *goquery.Document, registration, password, code string) url.Values {
	data := url.Values{
		"ctl00$ContentPlaceHolder2$ddlcampus":       {"Islamabad"},
		"ctl00$ContentPlaceHolder2$ddlUserType":     {"Student/Alumni"},
		"ctl00$ContentPlaceHolder2$txt_regid":       {registration},
		"ctl00$ContentPlaceHolder2$txt_password":    {password},
		"ctl00$ContentPlaceHolder2$btnAccountlogin": {"Login"},
		"ctl00$ContentPlaceHolder2$txtCaptcha":      {code},
		"ctl00$ContentPlaceHolder2$txtHpField":      {""},
		"__EVENTTARGET":                             {""},
		"__EVENTARGUMENT":                           {""},
		"__LASTFOCUS":                               {""},
	}
	page.Find("input[type=hidden][name]").Each(func(_ int, field *goquery.Selection) {
		name, _ := field.Attr("name")
		if strings.HasPrefix(name, "__") {
			data.Set(name, field.AttrOr("value", ""))
		}
	})
	return data
}

func submitLogin(data url.Values) error {
	resp, err := makeRequest(http.MethodPost, LoginURL, data)
	if err != nil {
		return errors.New("AU did not confirm sign-in. Start again for a fresh security code")
	}
	doc, err := readLoginPage(resp)
	if doc == nil {
		return err
	}
	exitLink := doc.Find("a[href]").FilterFunction(func(_ int, link *goquery.Selection) bool {
		label := strings.ToLower(strings.TrimSpace(link.Text()))
		return strings.Contains(strings.ToLower(link.AttrOr("href", "")), "logout.aspx") ||
			label == "logout" || label == "log out" || label == "sign out"
	})
	if err == nil && strings.TrimSpace(doc.Find("#ctl00_user").First().Text()) != "" && exitLink.Length() > 0 {
		return nil
	}
	message := strings.ToLower(doc.Find("[id*='lblError'], [id*='lblerror'], [id*='lbl_error']").Text())
	switch {
	case strings.Contains(message, "account locked"), strings.Contains(message, "account is locked"):
		return errors.New("AU reported an account lock. Contact AU support if it persists")
	case strings.Contains(message, "captcha"), strings.Contains(message, "security code"):
		return errors.New("AU rejected the security code. It may be incorrect or expired. Start again for a fresh code")
	case strings.Contains(message, "invalid password"), strings.Contains(message, "incorrect password"), strings.Contains(message, "wrong password"),
		strings.Contains(message, "invalid user"), strings.Contains(message, "invalid registration"), strings.Contains(message, "invalid credentials"):
		return errors.New("AU rejected the login. Check your registration number and password")
	}
	if err != nil {
		return err
	}
	return errors.New("AU did not confirm sign-in. Check the official portal before trying again")
}
