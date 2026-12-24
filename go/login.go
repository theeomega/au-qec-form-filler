package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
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
	displayCaptcha(captcha)

	registration := prompt("Enter your ID: ", false)
	password := prompt("Enter your password: ", true)
	code := strings.ToUpper(prompt("Enter the six-character AU security code: ", false))
	if registration == "" || password == "" || !captchaCode.MatchString(code) {
		return errors.New("registration number, password and a six-character AU security code are required")
	}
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
		return nil, fmt.Errorf("AU sign-in returned HTTP %d", resp.StatusCode)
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

func displayCaptcha(captcha image.Image) {
	bounds := captcha.Bounds()
	width := min(bounds.Dx(), 100)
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
	if err != nil {
		return err
	}
	exitLink := doc.Find("a[href]").FilterFunction(func(_ int, link *goquery.Selection) bool {
		label := strings.ToLower(strings.TrimSpace(link.Text()))
		return strings.Contains(strings.ToLower(link.AttrOr("href", "")), "logout.aspx") ||
			label == "logout" || label == "log out" || label == "sign out"
	})
	if strings.TrimSpace(doc.Find("#ctl00_user").First().Text()) != "" && exitLink.Length() > 0 {
		return nil
	}
	message := strings.ToLower(doc.Find("[id*='lblError'], [id*='lblerror']").Text())
	switch {
	case strings.Contains(message, "account locked"), strings.Contains(message, "account is locked"):
		return errors.New("AU reported an account lock. Contact AU support if it persists")
	case strings.Contains(message, "captcha"), strings.Contains(message, "security code"):
		return errors.New("AU rejected the security code. Start again for a fresh code")
	case strings.Contains(message, "password"), strings.Contains(message, "invalid user"), strings.Contains(message, "invalid registration"), strings.Contains(message, "invalid credentials"):
		return errors.New("AU rejected the login. Check your registration number and password")
	}
	return errors.New("AU did not confirm sign-in. Check the official portal before trying again")
}
