import io
import unittest
from unittest.mock import Mock, patch

import requests

from qec_login import sign_in


LOGIN_URL = "https://portals.au.edu.pk/qec/login.aspx"
LOGIN_PAGE = (
    '<input type="hidden" name="__VIEWSTATE" value="page">'
    '<input type="hidden" name="__VIEWSTATE1" value="chunk">'
    '<img id="ctl00_imgCaptcha" src="CaptchaImage.ashx?ctx=login&amp;t=123">'
)


def response(status, body, **headers):
    result = requests.Response()
    result.status_code = status
    result.headers.update(headers)
    result._content = body.encode()
    result._content_consumed = True
    result.encoding = "utf-8"
    return result


class LoginTests(unittest.TestCase):
    @patch("qec_login.webbrowser.open")
    def test_single_post_with_normalized_captcha_and_hidden_fields(self, browser):
        image = response(200, "")
        image.raw = Mock(wraps=io.BytesIO())
        image.raw.read.return_value = b"\x89PNG\r\n\x1a\n"
        session = Mock()
        session.request.side_effect = [
            response(200, LOGIN_PAGE), image,
            response(307, "", Location="/qec/login.aspx"),
        ]
        prompt = Mock(side_effect=["123", " ab123c "])
        with self.assertRaisesRegex(ValueError, "asked to resend"):
            sign_in(session, LOGIN_URL, prompt, Mock(return_value="password"), Mock())
        self.assertEqual([call[0][0] for call in session.request.call_args_list], ["GET", "GET", "POST"])
        payload = session.request.call_args[1]["data"]
        self.assertEqual(payload["ctl00$ContentPlaceHolder2$txtCaptcha"], "AB123C")
        self.assertEqual(payload["__VIEWSTATE1"], "chunk")
        for name in ("ctl00$ContentPlaceHolder2$txtHpField", "__EVENTTARGET", "__EVENTARGUMENT", "__LASTFOCUS"):
            self.assertEqual(payload[name], "")
        browser.assert_called_once()

    def test_portal_pause_stops_before_prompt(self):
        session, prompt = Mock(), Mock()
        session.request.return_value = response(200, "Access is temporarily locked for 2 minute(s) and 5 second(s).")
        with self.assertRaisesRegex(ValueError, "2 minute"):
            sign_in(session, LOGIN_URL, prompt, Mock(), Mock())
        session.request.assert_called_once()
        prompt.assert_not_called()
