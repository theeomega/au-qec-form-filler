import re
import tempfile
import webbrowser
from pathlib import Path
from urllib.parse import parse_qs, urljoin, urlsplit

from bs4 import BeautifulSoup


PORTAL_WAIT = re.compile(
    r"(?:access|account)\s+(?:is\s+)?temporarily\s+locked\s+for\s+"
    r"[0-9]+\s*minute(?:\(s\)|s)?\s*(?:and\s+)?[0-9]+\s*second(?:\(s\)|s)?",
    re.IGNORECASE,
)


def _portal_url(login_url, path, target):
    url = urljoin(path, target)
    origin, destination = urlsplit(login_url), urlsplit(url)
    if (origin.scheme, origin.netloc) != (destination.scheme, destination.netloc):
        raise ValueError("AU sign-in returned an unexpected URL")
    return url


def _request(session, login_url, url, payload=None, stream=False):
    for _ in range(10):
        method = "GET" if payload is None else "POST"
        response = session.request(
            method, url, data=payload, stream=stream, allow_redirects=False,
            timeout=35, headers={"Referer": login_url},
        )
        if response.status_code not in (301, 302, 303, 307, 308):
            return response
        with response:
            if payload is not None and response.status_code in (307, 308):
                raise ValueError("AU asked to resend the login. Start again for a fresh security code")
            if not response.headers.get("Location"):
                raise ValueError("AU returned an invalid sign-in redirect")
            url = _portal_url(login_url, url, response.headers["Location"])
        payload = None
    raise ValueError("AU returned too many sign-in redirects")


def _login_page(response):
    with response:
        if response.status_code in (423, 429):
            raise ValueError("AU has paused sign-in. Wait before trying again")
        page = BeautifulSoup(response.content, "html.parser")
        wait = PORTAL_WAIT.search(" ".join(page.get_text(" ", strip=True).split()))
        if wait:
            raise ValueError("AU sign-in paused: {}. Wait before trying again".format(wait.group()))
        if response.status_code != 200:
            raise ValueError("AU sign-in returned HTTP {}".format(response.status_code))
        return page


def _captcha_url(page, login_url):
    image = page.select_one("img[id$='_imgCaptcha']")
    target = _portal_url(login_url, login_url, image.get("src", "") if image else "")
    parsed = urlsplit(target)
    if parsed.path != "/qec/CaptchaImage.ashx" or parse_qs(parsed.query).get("ctx") != ["login"]:
        raise ValueError("The AU sign-in page did not provide a security code image")
    return target


def _captcha_file(session, login_url, url, directory):
    formats = ((b"\x89PNG\r\n\x1a\n", ".png"), (b"\xff\xd8\xff", ".jpg"), (b"GIF8", ".gif"))
    with _request(session, login_url, url, stream=True) as response:
        content = response.raw.read(256 * 1024 + 1, decode_content=True)
        if response.status_code == 200 and len(content) <= 256 * 1024:
            for magic, extension in formats:
                if content.startswith(magic):
                    path = Path(directory) / ("au-security-code" + extension)
                    path.write_bytes(content)
                    return path
    raise ValueError("Could not load the AU security code image")


def _login_payload(page, registration, password, code):
    data = {
        "ctl00$ContentPlaceHolder2$ddlcampus": "Islamabad",
        "ctl00$ContentPlaceHolder2$ddlUserType": "Student/Alumni",
        "ctl00$ContentPlaceHolder2$txt_regid": registration,
        "ctl00$ContentPlaceHolder2$txt_password": password,
        "ctl00$ContentPlaceHolder2$btnAccountlogin": "Login",
        "ctl00$ContentPlaceHolder2$txtCaptcha": code,
        "ctl00$ContentPlaceHolder2$txtHpField": "",
        "__EVENTTARGET": "",
        "__EVENTARGUMENT": "",
        "__LASTFOCUS": "",
    }
    for field in page.select("input[type=hidden][name^='__']"):
        data[field["name"]] = field.get("value", "")
    if not data.get("__VIEWSTATE"):
        raise ValueError("The AU sign-in page did not provide its session fields")
    return data


def sign_in(session, login_url, prompt, password_prompt, display):
    page = _login_page(_request(session, login_url, login_url))
    with tempfile.TemporaryDirectory(prefix="au-qec-") as directory:
        image = _captcha_file(session, login_url, _captcha_url(page, login_url), directory)
        display("AU security code image: {}".format(image), markup=False)
        webbrowser.open(image.as_uri())
        registration = prompt("Enter your ID").strip()
        password = password_prompt("Enter your password: ")
        code = prompt("Enter the six-character AU security code").strip().upper()
    if not registration or not password or not re.fullmatch(r"[A-Z0-9]{6}", code):
        raise ValueError("Registration number, password and a six-character AU security code are required")

    payload = _login_payload(page, registration, password, code)
    result = _login_page(_request(session, login_url, login_url, payload))
    student = result.select_one("#ctl00_user")
    links = result.select("a[href]")
    if student and student.get_text(strip=True) and any(
        "logout.aspx" in link["href"].lower() or link.get_text(" ", strip=True).lower() in ("logout", "log out", "sign out")
        for link in links
    ):
        return
    message = " ".join(node.get_text(" ", strip=True) for node in result.select("[id*='lblError'], [id*='lblerror']")).lower()
    if "account locked" in message or "account is locked" in message:
        raise ValueError("AU reported an account lock. Contact AU support if it persists")
    if "captcha" in message or "security code" in message:
        raise ValueError("AU rejected the security code. Start again for a fresh code")
    if any(fragment in message for fragment in ("password", "invalid user", "invalid registration", "invalid credentials")):
        raise ValueError("AU rejected the login. Check your registration number and password")
    raise ValueError("AU did not confirm sign-in. Check the official portal before trying again")
